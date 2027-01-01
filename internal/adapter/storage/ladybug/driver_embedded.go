// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

//go:build !ladybug_native

package ladybug

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/gpfister/hs-coach-cli/internal/domain"
)

type embeddedSnapshot struct {
	Replays         map[string]domain.GameReplay `json:"replays"`
	Cards           map[string]domain.Card       `json:"cards"`
	CardsUpdatedAt  time.Time                    `json:"cardsUpdatedAt"`
}

type embeddedBackend struct {
	mu       sync.RWMutex
	dbPath   string
	snapshot embeddedSnapshot
}

func openBackend(dbPath string) (store, error) {
	b := &embeddedBackend{
		dbPath: dbPath,
		snapshot: embeddedSnapshot{
			Replays: make(map[string]domain.GameReplay),
			Cards:   make(map[string]domain.Card),
		},
	}
	if dbPath == "" {
		return b, nil
	}

	if err := os.MkdirAll(dbPath, 0o750); err != nil {
		return nil, fmt.Errorf("create ladybugdb directory: %w", err)
	}

	stateFile := filepath.Join(dbPath, "store.json")
	data, err := os.ReadFile(stateFile)
	if err != nil {
		if os.IsNotExist(err) {
			return b, nil
		}
		return nil, fmt.Errorf("read ladybugdb state: %w", err)
	}

	if len(data) > 0 {
		if err := json.Unmarshal(data, &b.snapshot); err != nil {
			return nil, fmt.Errorf("decode ladybugdb state: %w", err)
		}
	}
	if b.snapshot.Replays == nil {
		b.snapshot.Replays = make(map[string]domain.GameReplay)
	}
	if b.snapshot.Cards == nil {
		b.snapshot.Cards = make(map[string]domain.Card)
	}
	return b, nil
}

func (b *embeddedBackend) persistLocked() error {
	if b.dbPath == "" {
		return nil
	}
	data, err := json.MarshalIndent(b.snapshot, "", "  ")
	if err != nil {
		return fmt.Errorf("encode ladybugdb state: %w", err)
	}
	stateFile := filepath.Join(b.dbPath, "store.json")
	tmpFile := stateFile + ".tmp"
	if err := os.WriteFile(tmpFile, data, 0o600); err != nil {
		return fmt.Errorf("write ladybugdb state: %w", err)
	}
	if err := os.Rename(tmpFile, stateFile); err != nil {
		return fmt.Errorf("commit ladybugdb state: %w", err)
	}
	return nil
}

func (b *embeddedBackend) SaveReplay(ctx context.Context, replay domain.GameReplay) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()

	b.snapshot.Replays[replay.ID] = replay
	return b.persistLocked()
}

func (b *embeddedBackend) GetReplay(ctx context.Context, id string) (domain.GameReplay, error) {
	if err := ctx.Err(); err != nil {
		return domain.GameReplay{}, err
	}
	b.mu.RLock()
	defer b.mu.RUnlock()

	r, ok := b.snapshot.Replays[id]
	if !ok {
		return domain.GameReplay{}, domain.ErrNotFound
	}
	return r, nil
}

func (b *embeddedBackend) ListReplays(ctx context.Context) ([]domain.GameReplay, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	b.mu.RLock()
	defer b.mu.RUnlock()

	out := make([]domain.GameReplay, 0, len(b.snapshot.Replays))
	for _, r := range b.snapshot.Replays {
		out = append(out, r)
	}
	return out, nil
}

func (b *embeddedBackend) UpsertCards(ctx context.Context, cards []domain.Card, updatedAt time.Time) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()

	for _, c := range cards {
		b.snapshot.Cards[c.ID] = c
	}
	b.snapshot.CardsUpdatedAt = updatedAt
	return b.persistLocked()
}

func (b *embeddedBackend) GetCard(ctx context.Context, id string) (domain.Card, error) {
	if err := ctx.Err(); err != nil {
		return domain.Card{}, err
	}
	b.mu.RLock()
	defer b.mu.RUnlock()

	c, ok := b.snapshot.Cards[id]
	if !ok {
		return domain.Card{}, domain.ErrNotFound
	}
	return c, nil
}

func (b *embeddedBackend) CountCards(ctx context.Context) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	b.mu.RLock()
	defer b.mu.RUnlock()

	return len(b.snapshot.Cards), nil
}

func (b *embeddedBackend) LastUpdated(ctx context.Context) (time.Time, error) {
	if err := ctx.Err(); err != nil {
		return time.Time{}, err
	}
	b.mu.RLock()
	defer b.mu.RUnlock()

	return b.snapshot.CardsUpdatedAt, nil
}

func (b *embeddedBackend) Close() error {
	return nil
}
