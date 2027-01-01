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
