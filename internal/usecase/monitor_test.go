// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

package usecase_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gpfister/hs-coach-cli/internal/adapter/storage/ladybug"
	"github.com/gpfister/hs-coach-cli/internal/adapter/storage/sqlite"
	"github.com/gpfister/hs-coach-cli/internal/domain"
	"github.com/gpfister/hs-coach-cli/internal/usecase"
)

type fakeWatcher struct {
	events []domain.GameEvent
}

func (f *fakeWatcher) Watch(ctx context.Context, _ string) (<-chan domain.GameEvent, <-chan error) {
	evCh := make(chan domain.GameEvent, len(f.events))
	errCh := make(chan error, 1)
	go func() {
		defer close(evCh)
		defer close(errCh)
		for _, ev := range f.events {
			select {
			case evCh <- ev:
			case <-ctx.Done():
				return
			}
		}
	}()
	return evCh, errCh
}

type fakeReplayRepo struct {
	mu      sync.Mutex
	replays map[string]domain.GameReplay
}

func newFakeReplayRepo() *fakeReplayRepo {
	return &fakeReplayRepo{replays: make(map[string]domain.GameReplay)}
}

func (r *fakeReplayRepo) SaveReplay(_ context.Context, replay domain.GameReplay) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.replays[replay.ID] = replay
	return nil
}

func (r *fakeReplayRepo) GetReplay(_ context.Context, id string) (domain.GameReplay, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	rep, ok := r.replays[id]
	if !ok {
		return domain.GameReplay{}, domain.ErrNotFound
	}
	return rep, nil
}

func (r *fakeReplayRepo) ListReplays(_ context.Context) ([]domain.GameReplay, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]domain.GameReplay, 0, len(r.replays))
	for _, rep := range r.replays {
		out = append(out, rep)
	}
	return out, nil
}

func TestMonitorUseCase_RecordsAllFormatsAndDualEngineOrdering(t *testing.T) {
	now := time.Now().UTC()
	watcher := &fakeWatcher{
		events: []domain.GameEvent{
			{ID: "1", ReplayID: "wild-1", Type: domain.EventGameStart, Format: domain.FormatWild, Timestamp: now, PatchVersion: "99.0"},
			{ID: "2", ReplayID: "wild-1", Type: domain.EventCardPlayed, Format: domain.FormatWild, Turn: 1, Player: "Alice", ManaAvailable: 3, ManaSpent: 2, DamageDealt: 22, Timestamp: now},
			{ID: "3", ReplayID: "wild-1", Type: domain.EventGameEnd, Format: domain.FormatWild, Turn: 1, Result: "WIN", Timestamp: now},
			{ID: "4", ReplayID: "twist-1", Type: domain.EventGameStart, Format: domain.FormatTwist, Timestamp: now},
			{ID: "5", ReplayID: "twist-1", Type: domain.EventGameEnd, Format: domain.FormatTwist, Timestamp: now},
			{ID: "6", ReplayID: "arena-1", Type: domain.EventGameStart, Format: domain.FormatArena, Timestamp: now},
			{ID: "7", ReplayID: "arena-1", Type: domain.EventGameEnd, Format: domain.FormatArena, Timestamp: now},
		},
	}

	sqlRepo, err := sqlite.Open("")
	if err != nil {
		t.Fatalf("sqlite.Open error: %v", err)
	}
	defer func() { _ = sqlRepo.Close() }()

	graphRepo, err := ladybug.Open("")
	if err != nil {
		t.Fatalf("ladybug.Open error: %v", err)
	}
	defer func() { _ = graphRepo.Close() }()

	embedClient := &toggleEmbeddingClient{offline: true}
	bf := usecase.NewBackfillUseCase(sqlRepo, graphRepo, embedClient, func() time.Time { return now })

	uc := usecase.NewMonitorUseCase(watcher, newFakeReplayRepo(),
		usecase.WithGameStore(sqlRepo),
		usecase.WithBackfill(bf),
	)

	out := make(chan domain.GameEvent, 20)
	err = uc.Run(context.Background(), usecase.MonitorConfig{
		LocalDB:         true,
		Verbose:         true,
		CompatiblePatch: "31.4",
	}, out)
	close(out)

	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}

	var patchWarningSeen, deferredWarningSeen bool
	for ev := range out {
		if ev.Type == domain.EventStatus {
			if strings.Contains(ev.Message, "Hearthstone patch 99.0") {
				patchWarningSeen = true
			}
			if strings.Contains(ev.Message, "deferred") {
				deferredWarningSeen = true
			}
		}
	}
	if !patchWarningSeen {
		t.Error("expected non-fatal patch mismatch warning")
	}
	if !deferredWarningSeen {
		t.Error("expected non-fatal deferred graph indexing warning when LM Studio is offline")
	}

	// All 3 games (Wild, Twist, Arena) must be committed to SQLite with graph_indexed_at == nil.
	for _, gid := range []string{"wild-1", "twist-1", "arena-1"} {
		rec, err := sqlRepo.GetGame(context.Background(), gid)
		if err != nil {
			t.Fatalf("GetGame(%s) error: %v", gid, err)
		}
		if rec.GraphIndexedAt != nil {
			t.Errorf("expected game %s graph_indexed_at to be nil when offline", gid)
		}
	}
	wildRec, _ := sqlRepo.GetGame(context.Background(), "wild-1")
	if wildRec.OTKType != domain.OTKTypeSingleSrcGt20 {
		t.Errorf("expected wild-1 OTKType=SINGLE_SRC_GT_20, got %q", wildRec.OTKType)
	}
}

func TestMonitorUseCase_DeterministicDeduplicationWithoutReplayID(t *testing.T) {
	ts := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	events := []domain.GameEvent{
		{ID: "ev-1", Type: domain.EventGameStart, Format: domain.FormatStandard, PackCode: "LATEST", Player: "Alice#1", Opponent: "Bob#2", Timestamp: ts},
		{ID: "ev-2", Type: domain.EventCardPlayed, Format: domain.FormatStandard, PackCode: "LATEST", Turn: 1, Player: "Alice#1", ManaAvailable: 1, ManaSpent: 1, DamageDealt: 3, Timestamp: ts.Add(1 * time.Second)},
		{ID: "ev-3", Type: domain.EventGameEnd, Format: domain.FormatStandard, PackCode: "LATEST", Turn: 1, Result: "WIN", Timestamp: ts.Add(2 * time.Second)},
	}

	sqlRepo, err := sqlite.Open("")
	if err != nil {
		t.Fatalf("sqlite.Open error: %v", err)
	}
	defer func() { _ = sqlRepo.Close() }()

	// Run twice with identical events lacking ReplayID.
	for i := 0; i < 2; i++ {
		uc := usecase.NewMonitorUseCase(&fakeWatcher{events: events}, newFakeReplayRepo(), usecase.WithGameStore(sqlRepo))
		if err := uc.Run(context.Background(), usecase.MonitorConfig{LocalDB: true}, nil); err != nil {
			t.Fatalf("Run #%d returned error: %v", i+1, err)
		}
	}

	var count int
	if err := sqlRepo.DB().QueryRow(`SELECT COUNT(*) FROM games`).Scan(&count); err != nil {
		t.Fatalf("count games error: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected exactly 1 deduplicated game row, got %d", count)
	}

	expectedID := usecase.DeterministicGameID(ts.UTC(), "Alice#1", "Bob#2", "STANDARD|LATEST|ev-1")
	if _, err := sqlRepo.GetGame(context.Background(), expectedID); err != nil {
		t.Fatalf("expected deterministic game_id %s in games.db: %v", expectedID, err)
	}
}
