// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

package usecase

import (
	"context"
	"fmt"
	"time"

	"github.com/gpfister/hs-coach-cli/internal/domain"
)

// DefaultCardMaxAge defines how long synchronized card metadata is considered fresh.
const DefaultCardMaxAge = 24 * time.Hour

// UpdateCardsUseCase checks local card DB freshness and syncs metadata from HearthstoneJSON.
type UpdateCardsUseCase struct {
	syncClient domain.CardSyncClient
	cardRepo   domain.CardRepository
	now        func() time.Time
}

// NewUpdateCardsUseCase constructs an UpdateCardsUseCase.
func NewUpdateCardsUseCase(
	syncClient domain.CardSyncClient,
	cardRepo domain.CardRepository,
	now func() time.Time,
) *UpdateCardsUseCase {
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}
	return &UpdateCardsUseCase{
		syncClient: syncClient,
		cardRepo:   cardRepo,
		now:        now,
	}
}

// CheckFreshness returns true if the local card database has cards and was updated within maxAge.
func (uc *UpdateCardsUseCase) CheckFreshness(ctx context.Context, maxAge time.Duration) (bool, time.Time, error) {
	if maxAge <= 0 {
		maxAge = DefaultCardMaxAge
	}

	count, err := uc.cardRepo.CountCards(ctx)
	if err != nil {
		return false, time.Time{}, fmt.Errorf("count local cards: %w", err)
	}
	if count == 0 {
		return false, time.Time{}, nil
	}

	lastUpdated, err := uc.cardRepo.LastUpdated(ctx)
	if err != nil {
		return false, time.Time{}, fmt.Errorf("check card db last updated: %w", err)
	}
	if lastUpdated.IsZero() {
		return false, time.Time{}, nil
	}

	fresh := uc.now().Sub(lastUpdated) <= maxAge
	return fresh, lastUpdated, nil
}

// Sync fetches collectible card metadata from the sync client and stores it in the card repository.
func (uc *UpdateCardsUseCase) Sync(ctx context.Context) (int, error) {
	if uc.syncClient == nil {
		return 0, fmt.Errorf("card sync client is required")
	}
	if uc.cardRepo == nil {
		return 0, fmt.Errorf("card repository is required")
	}

	cards, err := uc.syncClient.FetchCards(ctx)
	if err != nil {
		return 0, fmt.Errorf("fetch cards: %w", err)
	}

	updatedAt := uc.now()
	for i := range cards {
		if cards[i].UpdatedAt.IsZero() {
			cards[i].UpdatedAt = updatedAt
		}
	}

	if err := uc.cardRepo.UpsertCards(ctx, cards, updatedAt); err != nil {
		return 0, fmt.Errorf("persist cards: %w", err)
	}
	return len(cards), nil
}
