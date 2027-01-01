// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

package ladybug_test

import (
	"context"
	"testing"
	"time"

	"github.com/gpfister/hs-coach-cli/internal/adapter/storage/ladybug"
	"github.com/gpfister/hs-coach-cli/internal/domain"
)

func TestRepository_ReplaysAndCardsPersistence(t *testing.T) {
	dbDir := t.TempDir()
	repo, err := ladybug.Open(dbDir)
	if err != nil {
		t.Fatalf("Open error: %v", err)
	}
	defer func() { _ = repo.Close() }()

	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)

	replay := domain.GameReplay{
		ID:        "rep-1",
		Format:    domain.FormatStandard,
		PackCode:  domain.DefaultLatestPackCode,
		StartedAt: now,
		Events: []domain.GameEvent{
			{ID: "ev-1", ReplayID: "rep-1", Type: domain.EventGameStart, Format: domain.FormatStandard, Timestamp: now},
		},
	}
	if err := repo.SaveReplay(ctx, replay); err != nil {
		t.Fatalf("SaveReplay error: %v", err)
	}

	gotReplay, err := repo.GetReplay(ctx, "rep-1")
	if err != nil {
		t.Fatalf("GetReplay error: %v", err)
	}
	if gotReplay.ID != "rep-1" || len(gotReplay.Events) != 1 {
		t.Fatalf("unexpected replay: %+v", gotReplay)
	}

	cards := []domain.Card{
		{ID: "CS2_029", Name: "Fireball", Collectible: true, UpdatedAt: now},
	}
	if err := repo.UpsertCards(ctx, cards, now); err != nil {
		t.Fatalf("UpsertCards error: %v", err)
	}
	count, err := repo.CountCards(ctx)
	if err != nil || count != 1 {
		t.Fatalf("expected count=1, got count=%d err=%v", count, err)
	}
	lastUp, err := repo.LastUpdated(ctx)
	if err != nil || !lastUp.Equal(now) {
		t.Fatalf("expected lastUpdated=%v, got %v err=%v", now, lastUp, err)
	}
}

func TestRepository_GraphStore_IndexAndFindSimilarActions(t *testing.T) {
	repo, err := ladybug.Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open error: %v", err)
	}
	defer func() { _ = repo.Close() }()

	ctx := context.Background()
	embA := make([]float32, domain.EmbeddingDimensions)
	embA[0] = 1.0
	embB := make([]float32, domain.EmbeddingDimensions)
	embB[1] = 1.0

	err = repo.IndexGame(ctx, domain.GraphGameInput{
		Game: domain.GameRecord{
			GameID: "g1",
			Format: domain.FormatStandard,
		},
		PlayerArchetype:   "Control Mage",
		OpponentArchetype: "Aggro Hunter",
		States: []domain.StateNode{
			{StateID: "s1", GameID: "g1", TurnNumber: 1, ActionName: "PLAY_FIREBALL", Embedding: embA},
			{StateID: "s2", GameID: "g1", TurnNumber: 2, ActionName: "HERO_POWER", Embedding: embB},
		},
	})
	if err != nil {
		t.Fatalf("IndexGame error: %v", err)
	}

	similar, err := repo.FindSimilarActions(ctx, embA, 1)
	if err != nil {
		t.Fatalf("FindSimilarActions error: %v", err)
	}
	if len(similar) != 1 || similar[0].StateID != "s1" || similar[0].ActionName != "PLAY_FIREBALL" {
		t.Fatalf("unexpected similar actions: %+v", similar)
	}

	if err := repo.IndexCards(ctx, []domain.CardEmbedding{
		{Card: domain.Card{ID: "CS2_029", Name: "Fireball"}, Embedding: embA},
	}); err != nil {
		t.Fatalf("IndexCards error: %v", err)
	}

	badEmb := []float32{1.0, 2.0}
	if _, err := repo.FindSimilarActions(ctx, badEmb, 1); err != domain.ErrInvalidEmbeddingDimension {
		t.Fatalf("expected ErrInvalidEmbeddingDimension, got %v", err)
	}
}
