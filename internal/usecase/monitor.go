// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

package usecase

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/gpfister/hs-coach-cli/internal/domain"
)

// MonitorConfig configures Hearthstone log monitoring and local dual-engine persistence.
type MonitorConfig struct {
	LogDir          string
	LocalDB         bool
	Verbose         bool
	LatestPackCode  string
	CompatiblePatch string
}

// MonitorOption configures optional dual-engine dependencies on MonitorUseCase.
type MonitorOption func(*MonitorUseCase)

// WithGameStore configures the relational SQLite GameStore for dual-engine persistence.
func WithGameStore(gs domain.GameStore) MonitorOption {
	return func(uc *MonitorUseCase) {
		uc.gameStore = gs
	}
}

// WithBackfill configures deferred LadyBugDB graph/vector backfill.
func WithBackfill(bf *BackfillUseCase) MonitorOption {
	return func(uc *MonitorUseCase) {
		uc.backfill = bf
	}
}

// MonitorUseCase consumes all-format Hearthstone log events, builds replays/telemetry, and persists them.
type MonitorUseCase struct {
	watcher    domain.LogWatcher
	replayRepo domain.ReplayRepository
	gameStore  domain.GameStore
	backfill   *BackfillUseCase
}

// NewMonitorUseCase constructs a MonitorUseCase.
func NewMonitorUseCase(watcher domain.LogWatcher, replayRepo domain.ReplayRepository, opts ...MonitorOption) *MonitorUseCase {
	uc := &MonitorUseCase{
		watcher:    watcher,
		replayRepo: replayRepo,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(uc)
		}
	}
	return uc
}

type activeMatch struct {
	replay         domain.GameReplay
	playerName     string
	opponentName   string
	result         string
	opponentCards  []domain.ObservedCard
	turnDamages    map[int][]int
	turns          map[int]*domain.GameTurn
	destroysHero   bool
	infiniteDamage bool
}

// Run consumes Hearthstone log events across all formats until ctx is cancelled or the stream closes.
func (uc *MonitorUseCase) Run(ctx context.Context, cfg MonitorConfig, eventsOut chan<- domain.GameEvent) error {
	if uc.watcher == nil {
		return fmt.Errorf("log watcher is required")
	}
	if cfg.LocalDB && uc.replayRepo == nil && uc.gameStore == nil {
		return fmt.Errorf("storage repository is required when local-db is enabled")
	}

	if cfg.LocalDB && uc.backfill != nil {
		if rep, err := uc.backfill.Run(ctx); err != nil {
			emitStatus(ctx, eventsOut, fmt.Sprintf("Warning: deferred graph backfill error: %v", err))
		} else if rep.Warning != "" {
			emitStatus(ctx, eventsOut, fmt.Sprintf("Warning: %s", rep.Warning))
		}
	}

	eventsCh, errCh := uc.watcher.Watch(ctx, cfg.LogDir)
	matches := make(map[string]*activeMatch)
	var anonMatchID string
	patchWarned := false

	for {
		select {
		case <-ctx.Done():
			return uc.flushActiveMatches(context.Background(), cfg.LocalDB, matches, eventsOut)
		case err, ok := <-errCh:
			if ok && err != nil {
				return err
			}
			errCh = nil
		case ev, ok := <-eventsCh:
			if !ok {
				return uc.flushActiveMatches(ctx, cfg.LocalDB, matches, eventsOut)
			}

			if ev.Type == domain.EventStatus {
				emitEvent(ctx, eventsOut, ev)
				continue
			}

			if !patchWarned && ev.PatchVersion != "" && cfg.CompatiblePatch != "" && !patchMatches(ev.PatchVersion, cfg.CompatiblePatch) {
				patchWarned = true
				emitStatus(ctx, eventsOut, fmt.Sprintf(
					"Warning: Hearthstone patch %s differs from compatible patch %s",
					ev.PatchVersion, cfg.CompatiblePatch,
				))
			}

			uc.recordEvent(ctx, cfg.LocalDB, matches, &anonMatchID, ev, eventsOut)
			emitEvent(ctx, eventsOut, ev)
		}
	}
}

func patchMatches(detected, compatible string) bool {
	d := strings.TrimSpace(detected)
	c := strings.TrimSpace(compatible)
	if d == "" || c == "" {
		return true
	}
	return d == c || strings.HasPrefix(d, c+".")
}

func (uc *MonitorUseCase) recordEvent(
	ctx context.Context,
	localDB bool,
	matches map[string]*activeMatch,
	anonMatchID *string,
	ev domain.GameEvent,
	eventsOut chan<- domain.GameEvent,
) {
	replayID := ev.ReplayID
	if replayID == "" {
		if ev.Type == domain.EventGameStart || *anonMatchID == "" {
			*anonMatchID = DeterministicGameID(
				ev.Timestamp.UTC(),
				ev.Player,
				ev.Opponent,
				fmt.Sprintf("%s|%s|%s", ev.Format, ev.PackCode, ev.ID),
			)
		}
		replayID = *anonMatchID
	}

	m, exists := matches[replayID]
	if !exists {
		started := ev.Timestamp
		if started.IsZero() {
			started = time.Now().UTC()
		}
		m = &activeMatch{
			replay: domain.GameReplay{
				ID:        replayID,
				Format:    ev.Format,
				PackCode:  ev.PackCode,
				StartedAt: started,
			},
			turnDamages: make(map[int][]int),
			turns:       make(map[int]*domain.GameTurn),
		}
		matches[replayID] = m
	}

	if ev.Format != "" && ev.Format != domain.FormatUnknown {
		m.replay.Format = ev.Format
	}
	if ev.Player != "" && m.playerName == "" {
		m.playerName = ev.Player
	}
	if ev.Opponent != "" && m.opponentName == "" {
		m.opponentName = ev.Opponent
	}
	if ev.Result != "" {
		m.result = ev.Result
	}
	if ev.DestroysHero {
		m.destroysHero = true
	}
	if ev.InfiniteDamage {
		m.infiniteDamage = true
	}
	if ev.CardID != "" && ev.Zone != "" {
		m.opponentCards = append(m.opponentCards, domain.ObservedCard{
			CardID:      ev.CardID,
			Zone:        ev.Zone,
			Creator:     ev.Creator,
			CreatorDBID: ev.CreatorDBID,
			Player:      ev.Player,
		})
	}
	if ev.Turn > 0 && (ev.ManaAvailable > 0 || ev.ManaSpent > 0 || ev.DamageDealt > 0) {
		t, ok := m.turns[ev.Turn]
		if !ok {
			t = &domain.GameTurn{
				GameID:     replayID,
				TurnNumber: ev.Turn,
				Player:     ev.Player,
			}
			m.turns[ev.Turn] = t
		}
		if ev.ManaAvailable > t.ManaAvailable {
			t.ManaAvailable = ev.ManaAvailable
		}
		t.ManaSpent += ev.ManaSpent
		if t.ManaAvailable > t.ManaSpent {
			t.ManaWasted = t.ManaAvailable - t.ManaSpent
		} else {
			t.ManaWasted = 0
		}
		t.DamageDealt += ev.DamageDealt
		if ev.DamageDealt > 0 {
			m.turnDamages[ev.Turn] = append(m.turnDamages[ev.Turn], ev.DamageDealt)
		}
	}

	m.replay.Events = append(m.replay.Events, ev)

	if ev.Type == domain.EventGameEnd {
		ended := ev.Timestamp
		if ended.IsZero() {
			ended = time.Now().UTC()
		}
		m.replay.EndedAt = &ended
		if localDB {
			_ = uc.persistMatch(ctx, m, eventsOut)
		}
		delete(matches, replayID)
		if ev.ReplayID == "" {
			*anonMatchID = ""
		}
	}
}

func (uc *MonitorUseCase) flushActiveMatches(
	ctx context.Context,
	localDB bool,
	matches map[string]*activeMatch,
	eventsOut chan<- domain.GameEvent,
) error {
	if !localDB {
		return nil
	}
	for id, m := range matches {
		if len(m.replay.Events) == 0 {
			continue
		}
		if err := uc.persistMatch(ctx, m, eventsOut); err != nil {
			return fmt.Errorf("persist match %s: %w", id, err)
		}
	}
	return nil
}

func (uc *MonitorUseCase) persistMatch(ctx context.Context, m *activeMatch, eventsOut chan<- domain.GameEvent) error {
	if uc.gameStore != nil {
		// Step 1: Commit to SQLite (games.db) first.
		var otk domain.OTKType
		for _, dmgs := range m.turnDamages {
			if c := ClassifyOTK(m.destroysHero, m.infiniteDamage, dmgs); c != domain.OTKTypeNone {
				otk = c
				break
			}
		}
		if otk == domain.OTKTypeNone && (m.destroysHero || m.infiniteDamage) {
			otk = ClassifyOTK(m.destroysHero, m.infiniteDamage, nil)
		}

		var oppDeck *domain.Deck
		oppCards := FilterNaturalOpponentDeck(m.opponentCards)
		if len(oppCards) > 0 {
			oppID := CanonicalDeckID(oppCards, "")
			oppDeck = &domain.Deck{
				ID:        oppID,
				Name:      m.opponentName,
				Format:    m.replay.Format,
				Cards:     oppCards,
				CreatedAt: m.replay.StartedAt,
				UpdatedAt: m.replay.StartedAt,
			}
		}

		turns := make([]domain.GameTurn, 0, len(m.turns))
		for _, t := range m.turns {
			turns = append(turns, *t)
		}

		var raw *domain.RawReplay
		if payload, err := json.Marshal(m.replay); err == nil {
			var buf bytes.Buffer
			gw := gzip.NewWriter(&buf)
			if _, wErr := gw.Write(payload); wErr == nil && gw.Close() == nil {
				raw = &domain.RawReplay{
					GameID:      m.replay.ID,
					Payload:     buf.Bytes(),
					Compression: domain.CompressionGzip,
					CreatedAt:   time.Now().UTC(),
				}
			}
		}

		record := domain.GameRecord{
			GameID:       m.replay.ID,
			Format:       m.replay.Format,
			PlayerName:   m.playerName,
			OpponentName: m.opponentName,
			Result:       m.result,
			StartedAt:    m.replay.StartedAt,
			EndedAt:      m.replay.EndedAt,
			OTKType:      otk,
		}
		if oppDeck != nil {
			record.OpponentDeckID = oppDeck.ID
		}

		if err := uc.gameStore.SaveGame(ctx, record, nil, oppDeck, turns, raw); err != nil {
			return err
		}

		// Step 2: Attempt LadyBugDB graph/vector indexing; non-fatal if LM Studio is offline.
		if uc.backfill != nil {
			if err := uc.backfill.IndexSingleGame(ctx, record, turns); err != nil {
				emitStatus(ctx, eventsOut, fmt.Sprintf("Warning: graph indexing deferred for %s: %v", record.GameID, err))
			}
		}
		return nil
	}

	if uc.replayRepo != nil {
		return uc.replayRepo.SaveReplay(ctx, m.replay)
	}
	return nil
}

func emitStatus(ctx context.Context, out chan<- domain.GameEvent, msg string) {
	emitEvent(ctx, out, domain.GameEvent{
		Type:      domain.EventStatus,
		Message:   msg,
		Timestamp: time.Now().UTC(),
	})
}

func emitEvent(ctx context.Context, out chan<- domain.GameEvent, ev domain.GameEvent) {
	if out == nil {
		return
	}
	select {
	case out <- ev:
	case <-ctx.Done():
	}
}
