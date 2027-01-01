// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

package usecase

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/gpfister/hs-coach-cli/internal/domain"
)

// MonitorConfig configures Hearthstone log monitoring and local replay persistence.
type MonitorConfig struct {
	LogDir         string
	LocalDB        bool
	Verbose        bool
	LatestPackCode string
}

// MonitorUseCase filters Standard + latest pack events, builds GameReplays, and persists them.
type MonitorUseCase struct {
	watcher    domain.LogWatcher
	replayRepo domain.ReplayRepository
}

// NewMonitorUseCase constructs a MonitorUseCase.
func NewMonitorUseCase(watcher domain.LogWatcher, replayRepo domain.ReplayRepository) *MonitorUseCase {
	return &MonitorUseCase{
		watcher:    watcher,
		replayRepo: replayRepo,
	}
}

// Run consumes Hearthstone log events until ctx is cancelled or the stream closes.
func (uc *MonitorUseCase) Run(ctx context.Context, cfg MonitorConfig, eventsOut chan<- domain.GameEvent) error {
	if uc.watcher == nil {
		return fmt.Errorf("log watcher is required")
	}
	if cfg.LocalDB && uc.replayRepo == nil {
		return fmt.Errorf("replay repository is required when local-db is enabled")
	}

	targetPack := cfg.LatestPackCode
	if targetPack == "" {
		targetPack = domain.DefaultLatestPackCode
	}

	eventsCh, errCh := uc.watcher.Watch(ctx, cfg.LogDir)
	replays := make(map[string]*domain.GameReplay)

	for {
		select {
		case <-ctx.Done():
			return uc.flushActiveReplays(context.Background(), cfg.LocalDB, replays)
		case err, ok := <-errCh:
			if ok && err != nil {
				return err
			}
			errCh = nil
		case ev, ok := <-eventsCh:
			if !ok {
				return uc.flushActiveReplays(ctx, cfg.LocalDB, replays)
			}

			if ev.Type == domain.EventStatus {
				emitEvent(ctx, eventsOut, ev)
				continue
			}

			if !isEligibleEvent(ev, targetPack) {
				continue
			}

			uc.recordEvent(ctx, cfg.LocalDB, replays, ev)
			emitEvent(ctx, eventsOut, ev)
		}
	}
}

func isEligibleEvent(ev domain.GameEvent, targetPack string) bool {
	if !ev.Format.IsStandard() {
		return false
	}
	if ev.PackCode != "" && !strings.EqualFold(ev.PackCode, targetPack) {
		return false
	}
	return true
}

func (uc *MonitorUseCase) recordEvent(
	ctx context.Context,
	localDB bool,
	replays map[string]*domain.GameReplay,
	ev domain.GameEvent,
) {
	replayID := ev.ReplayID
	if replayID == "" {
		replayID = fmt.Sprintf("standard-%d", ev.Timestamp.UnixNano())
	}

	replay, exists := replays[replayID]
	if !exists {
		started := ev.Timestamp
		if started.IsZero() {
			started = time.Now().UTC()
		}
		replay = &domain.GameReplay{
			ID:        replayID,
			Format:    ev.Format,
			PackCode:  ev.PackCode,
			StartedAt: started,
		}
		replays[replayID] = replay
	}

	replay.Events = append(replay.Events, ev)

	if ev.Type == domain.EventGameEnd {
		ended := ev.Timestamp
		if ended.IsZero() {
			ended = time.Now().UTC()
		}
		replay.EndedAt = &ended
		if localDB && uc.replayRepo != nil {
			_ = uc.replayRepo.SaveReplay(ctx, *replay)
		}
		delete(replays, replayID)
	}
}

func (uc *MonitorUseCase) flushActiveReplays(
	ctx context.Context,
	localDB bool,
	replays map[string]*domain.GameReplay,
) error {
	if !localDB || uc.replayRepo == nil {
		return nil
	}
	for id, replay := range replays {
		if len(replay.Events) == 0 {
			continue
		}
		if err := uc.replayRepo.SaveReplay(ctx, *replay); err != nil {
			return fmt.Errorf("persist replay %s: %w", id, err)
		}
	}
	return nil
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
