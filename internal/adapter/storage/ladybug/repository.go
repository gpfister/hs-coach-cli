// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

// Package ladybug provides an embedded LadyBugDB storage adapter implementing ReplayRepository and CardRepository.
package ladybug

import (
	"context"
	"time"

	"github.com/gpfister/hs-coach-cli/internal/domain"
)

type store interface {
	SaveReplay(ctx context.Context, replay domain.GameReplay) error
	GetReplay(ctx context.Context, id string) (domain.GameReplay, error)
	ListReplays(ctx context.Context) ([]domain.GameReplay, error)
	UpsertCards(ctx context.Context, cards []domain.Card, updatedAt time.Time) error
	GetCard(ctx context.Context, id string) (domain.Card, error)
	CountCards(ctx context.Context) (int, error)
	LastUpdated(ctx context.Context) (time.Time, error)
	Close() error
}

// Repository implements domain.ReplayRepository and domain.CardRepository backed by embedded LadyBugDB.
type Repository struct {
	backend store
}

// Open opens or initializes the embedded LadyBugDB store at dbPath (or in-memory if empty).
func Open(dbPath string) (*Repository, error) {
	b, err := openBackend(dbPath)
	if err != nil {
		return nil, err
	}
	return &Repository{backend: b}, nil
}

// Close releases underlying LadyBugDB resources.
func (r *Repository) Close() error {
	if r == nil || r.backend == nil {
		return nil
	}
	return r.backend.Close()
}

// SaveReplay persists a GameReplay and its events.
func (r *Repository) SaveReplay(ctx context.Context, replay domain.GameReplay) error {
	return r.backend.SaveReplay(ctx, replay)
}

// GetReplay retrieves a GameReplay by ID.
func (r *Repository) GetReplay(ctx context.Context, id string) (domain.GameReplay, error) {
	return r.backend.GetReplay(ctx, id)
}

// ListReplays returns all stored GameReplays.
func (r *Repository) ListReplays(ctx context.Context) ([]domain.GameReplay, error) {
	return r.backend.ListReplays(ctx)
}

// UpsertCards persists synchronized Hearthstone cards and records the update timestamp.
func (r *Repository) UpsertCards(ctx context.Context, cards []domain.Card, updatedAt time.Time) error {
	return r.backend.UpsertCards(ctx, cards, updatedAt)
}

// GetCard retrieves a Card by ID.
func (r *Repository) GetCard(ctx context.Context, id string) (domain.Card, error) {
	return r.backend.GetCard(ctx, id)
}

// CountCards returns the number of stored cards.
func (r *Repository) CountCards(ctx context.Context) (int, error) {
	return r.backend.CountCards(ctx)
}

// LastUpdated returns the timestamp of the most recent card sync.
func (r *Repository) LastUpdated(ctx context.Context) (time.Time, error) {
	return r.backend.LastUpdated(ctx)
}
