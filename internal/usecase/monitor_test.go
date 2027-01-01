// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

package usecase_test

import (
	"context"
	"sync"
	"testing"
	"time"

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

func TestMonitorUseCase_FiltersStandardAndLatestPackAndPersists(t *testing.T) {
	now := time.Now().UTC()
	watcher := &fakeWatcher{
		events: []domain.GameEvent{
			{ID: "1", ReplayID: "wild-1", Type: domain.EventCardPlayed, Format: domain.FormatWild, PackCode: "LATEST", Timestamp: now},
			{ID: "2", ReplayID: "casual-1", Type: domain.EventCardPlayed, Format: domain.FormatCasual, PackCode: "LATEST", Timestamp: now},
			{ID: "3", ReplayID: "old-pack", Type: domain.EventCardPlayed, Format: domain.FormatStandard, PackCode: "OLD_EXP", Timestamp: now},
			{ID: "4", ReplayID: "std-1", Type: domain.EventGameStart, Format: domain.FormatStandard, PackCode: "LATEST", Turn: 1, Timestamp: now},
			{ID: "5", ReplayID: "std-1", Type: domain.EventCardPlayed, Format: domain.FormatStandard, PackCode: "LATEST", Turn: 1, CardName: "Fireball", Timestamp: now},
			{ID: "6", ReplayID: "std-1", Type: domain.EventGameEnd, Format: domain.FormatStandard, PackCode: "LATEST", Turn: 1, Timestamp: now},
		},
	}

	repo := newFakeReplayRepo()
	uc := usecase.NewMonitorUseCase(watcher, repo)

	out := make(chan domain.GameEvent, 10)
	err := uc.Run(context.Background(), usecase.MonitorConfig{
		LocalDB:        true,
		Verbose:        true,
		LatestPackCode: "LATEST",
	}, out)
	close(out)

	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}

	var received []domain.GameEvent
	for ev := range out {
		received = append(received, ev)
	}
	if len(received) != 3 {
		t.Fatalf("expected 3 Standard+Latest events, got %d", len(received))
	}

	replays, err := repo.ListReplays(context.Background())
	if err != nil {
		t.Fatalf("ListReplays returned error: %v", err)
	}
	if len(replays) != 1 {
		t.Fatalf("expected 1 persisted replay, got %d", len(replays))
	}
	if replays[0].ID != "std-1" || len(replays[0].Events) != 3 {
		t.Errorf("unexpected persisted replay: %+v", replays[0])
	}
}
