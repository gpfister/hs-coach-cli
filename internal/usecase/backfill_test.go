// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

package usecase_test

import (
	"context"
	"testing"
	"time"

	"github.com/gpfister/hs-coach-cli/internal/adapter/storage/ladybug"
	"github.com/gpfister/hs-coach-cli/internal/adapter/storage/sqlite"
	"github.com/gpfister/hs-coach-cli/internal/domain"
	"github.com/gpfister/hs-coach-cli/internal/usecase"
)

type toggleEmbeddingClient struct {
	offline bool
}

func (c *toggleEmbeddingClient) Embed(_ context.Context, texts []string) ([][]float32, error) {
	if c.offline {
		return nil, domain.ErrEmbeddingUnavailable
	}
	out := make([][]float32, len(texts))
	for i := range texts {
		vec := make([]float32, domain.EmbeddingDimensions)
		vec[0] = float32(i + 1)
		out[i] = vec
	}
	return out, nil
}

func TestBackfillUseCase_OfflineThenRecovered(t *testing.T) {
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

	ctx := context.Background()
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)

	if err := sqlRepo.SaveGame(ctx, domain.GameRecord{
		GameID:    "game-bf-1",
		Format:    domain.FormatWild,
		StartedAt: now,
		Result:    "WIN",
	}, nil, nil, []domain.GameTurn{
		{GameID: "game-bf-1", TurnNumber: 1, Player: "Alice", ManaAvailable: 1, ManaSpent: 1},
	}, nil); err != nil {
		t.Fatalf("SaveGame error: %v", err)
	}
	if err := sqlRepo.UpsertCards(ctx, []domain.Card{{ID: "CS2_029", Name: "Fireball", Collectible: true}}, now); err != nil {
		t.Fatalf("UpsertCards error: %v", err)
	}

	embedClient := &toggleEmbeddingClient{offline: true}
	bf := usecase.NewBackfillUseCase(sqlRepo, graphRepo, embedClient, func() time.Time { return now })

	// 1. Offline: non-fatal warning, nothing marked indexed.
	rep, err := bf.Run(ctx)
	if err != nil {
		t.Fatalf("expected nil error when offline, got %v", err)
	}
	if rep.GamesIndexed != 0 || rep.Warning == "" {
		t.Fatalf("expected 0 indexed and warning when offline, got %+v", rep)
	}

	// 2. Online: backfills game and card, marks graph_indexed_at in SQLite.
	embedClient.offline = false
	rep, err = bf.Run(ctx)
	if err != nil {
		t.Fatalf("Run error when online: %v", err)
	}
	if rep.GamesIndexed != 1 || rep.CardsIndexed != 1 || rep.Warning != "" {
		t.Fatalf("unexpected backfill report: %+v", rep)
	}

	unindexedGames, _ := sqlRepo.ListUnindexedGames(ctx, 10)
	unindexedCards, _ := sqlRepo.ListUnindexedCards(ctx, 10)
	if len(unindexedGames) != 0 || len(unindexedCards) != 0 {
		t.Fatalf("expected 0 unindexed items after backfill, got games=%d cards=%d", len(unindexedGames), len(unindexedCards))
	}
}
