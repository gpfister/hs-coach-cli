// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

package usecase_test

import (
	"context"
	"testing"
	"time"

	"github.com/gpfister/hs-coach-cli/internal/domain"
	"github.com/gpfister/hs-coach-cli/internal/usecase"
)

type fakeCardSyncClient struct {
	cards []domain.Card
}

func (f *fakeCardSyncClient) FetchCards(_ context.Context) ([]domain.Card, error) {
	return f.cards, nil
}

type fakeCardRepo struct {
	cards       map[string]domain.Card
	lastUpdated time.Time
}

func newFakeCardRepo() *fakeCardRepo {
	return &fakeCardRepo{cards: make(map[string]domain.Card)}
}

func (r *fakeCardRepo) UpsertCards(_ context.Context, cards []domain.Card, updatedAt time.Time) error {
	for _, c := range cards {
		r.cards[c.ID] = c
	}
	r.lastUpdated = updatedAt
	return nil
}

func (r *fakeCardRepo) GetCard(_ context.Context, id string) (domain.Card, error) {
	c, ok := r.cards[id]
	if !ok {
		return domain.Card{}, domain.ErrNotFound
	}
	return c, nil
}

func (r *fakeCardRepo) CountCards(_ context.Context) (int, error) {
	return len(r.cards), nil
}

func (r *fakeCardRepo) LastUpdated(_ context.Context) (time.Time, error) {
	return r.lastUpdated, nil
}

func TestUpdateCardsUseCase_CheckFreshnessAndSync(t *testing.T) {
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	repo := newFakeCardRepo()
	client := &fakeCardSyncClient{
		cards: []domain.Card{
			{ID: "CS2_029", Name: "Fireball", Collectible: true},
		},
	}

	uc := usecase.NewUpdateCardsUseCase(client, repo, func() time.Time { return now })

	fresh, _, err := uc.CheckFreshness(context.Background(), 24*time.Hour)
	if err != nil {
		t.Fatalf("CheckFreshness error: %v", err)
	}
	if fresh {
		t.Fatal("expected empty card DB to be stale")
	}

	count, err := uc.Sync(context.Background())
	if err != nil {
		t.Fatalf("Sync error: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected 1 synced card, got %d", count)
	}

	fresh, lastUp, err := uc.CheckFreshness(context.Background(), 24*time.Hour)
	if err != nil {
		t.Fatalf("CheckFreshness after sync error: %v", err)
	}
	if !fresh || !lastUp.Equal(now) {
		t.Fatalf("expected fresh=true at %v, got fresh=%v at %v", now, fresh, lastUp)
	}
}

func TestUpdateCardsUseCase_OfflineBackfillWarning(t *testing.T) {
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	sqlRepo := newFakeCardRepo()
	client := &fakeCardSyncClient{
		cards: []domain.Card{{ID: "CS2_029", Name: "Fireball", Collectible: true}},
	}

	// Wire a real BackfillUseCase with offline LM Studio to verify non-fatal warning.
	bf := usecase.NewBackfillUseCase(nil, nil, &toggleEmbeddingClient{offline: true}, func() time.Time { return now })
	uc := usecase.NewUpdateCardsUseCase(client, sqlRepo, func() time.Time { return now }, usecase.WithCardBackfill(bf))

	count, warning, err := uc.SyncWithBackfill(context.Background())
	if err != nil {
		t.Fatalf("expected non-fatal sync when LM Studio is offline, got err=%v", err)
	}
	if count != 1 || warning == "" {
		t.Fatalf("expected count=1 and non-empty warning, got count=%d warning=%q", count, warning)
	}
}
