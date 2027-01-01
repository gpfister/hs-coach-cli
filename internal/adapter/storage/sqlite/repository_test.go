// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

package sqlite_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/gpfister/hs-coach-cli/internal/adapter/storage/sqlite"
	"github.com/gpfister/hs-coach-cli/internal/domain"
)

func TestSQLiteRepository_WALAndSchemaAndTransactions(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "games.db")
	repo, err := sqlite.Open(dbPath)
	if err != nil {
		t.Fatalf("Open error: %v", err)
	}
	defer func() { _ = repo.Close() }()

	var journalMode string
	if err := repo.DB().QueryRow("PRAGMA journal_mode;").Scan(&journalMode); err != nil {
		t.Fatalf("query journal_mode: %v", err)
	}
	if journalMode != "wal" {
		t.Fatalf("expected WAL journal_mode, got %q", journalMode)
	}

	var fk int
	if err := repo.DB().QueryRow("PRAGMA foreign_keys;").Scan(&fk); err != nil {
		t.Fatalf("query foreign_keys: %v", err)
	}
	if fk != 1 {
		t.Fatalf("expected foreign_keys=1, got %d", fk)
	}

	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)

	playerDeck := &domain.Deck{
		ID:         "deck-sha-1",
		Name:       "Control Mage",
		Format:     domain.FormatWild,
		HeroClass:  "MAGE",
		Deckstring: "AAECAf0EAQ==",
		Cards:      map[string]int{"CS2_029": 2},
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	oppDeck := &domain.Deck{
		ID:        "deck-sha-2",
		Name:      "Aggro Hunter",
		Format:    domain.FormatWild,
		HeroClass: "HUNTER",
		Cards:     map[string]int{"EX1_539": 2},
		CreatedAt: now,
		UpdatedAt: now,
	}
	record := domain.GameRecord{
		GameID:         "game-1",
		Format:         domain.FormatWild,
		PlayerName:     "Alice",
		OpponentName:   "Bob",
		PlayerDeckID:   playerDeck.ID,
		OpponentDeckID: oppDeck.ID,
		Result:         "WIN",
		StartedAt:      now,
		EndedAt:        &now,
		OTKType:        domain.OTKTypeSingleSrcGt20,
	}
	turns := []domain.GameTurn{
		{GameID: "game-1", TurnNumber: 1, Player: "Alice", ManaAvailable: 3, ManaSpent: 2, DamageDealt: 0},
		{GameID: "game-1", TurnNumber: 2, Player: "Alice", ManaAvailable: 4, ManaSpent: 6, DamageDealt: 22},
	}
	raw := &domain.RawReplay{
		GameID:      "game-1",
		Payload:     []byte(`{"id":"game-1"}`),
		Compression: domain.CompressionNone,
		CreatedAt:   now,
	}

	if err := repo.SaveGame(ctx, record, playerDeck, oppDeck, turns, raw); err != nil {
		t.Fatalf("SaveGame error: %v", err)
	}

	// Duplicate SaveGame should be idempotent.
	if err := repo.SaveGame(ctx, record, playerDeck, oppDeck, turns, raw); err != nil {
		t.Fatalf("duplicate SaveGame error: %v", err)
	}

	gotTurns, err := repo.GetGameTurns(ctx, "game-1")
	if err != nil {
		t.Fatalf("GetGameTurns error: %v", err)
	}
	if len(gotTurns) != 2 {
		t.Fatalf("expected 2 turns, got %d", len(gotTurns))
	}
	if gotTurns[0].ManaWasted != 1 {
		t.Errorf("turn 1 mana_wasted = %d, want 1", gotTurns[0].ManaWasted)
	}
	if gotTurns[1].ManaWasted != 0 {
		t.Errorf("turn 2 mana_wasted = %d, want 0", gotTurns[1].ManaWasted)
	}

	unindexed, err := repo.ListUnindexedGames(ctx, 10)
	if err != nil || len(unindexed) != 1 || unindexed[0].GameID != "game-1" {
		t.Fatalf("expected 1 unindexed game, got %+v err=%v", unindexed, err)
	}

	if err := repo.MarkGameGraphIndexed(ctx, "game-1", now); err != nil {
		t.Fatalf("MarkGameGraphIndexed error: %v", err)
	}
	unindexed, err = repo.ListUnindexedGames(ctx, 10)
	if err != nil || len(unindexed) != 0 {
		t.Fatalf("expected 0 unindexed games after marking, got %+v err=%v", unindexed, err)
	}
}

func TestSQLiteRepository_CardsAndReplays(t *testing.T) {
	repo, err := sqlite.Open("")
	if err != nil {
		t.Fatalf("Open memory error: %v", err)
	}
	defer func() { _ = repo.Close() }()

	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)

	replay := domain.GameReplay{
		ID:        "rep-zstd-1",
		Format:    domain.FormatTwist,
		StartedAt: now,
		Events:    []domain.GameEvent{{ID: "e1", ReplayID: "rep-zstd-1", Type: domain.EventGameStart, Format: domain.FormatTwist, Timestamp: now}},
	}
	if err := repo.SaveReplay(ctx, replay); err != nil {
		t.Fatalf("SaveReplay error: %v", err)
	}
	gotReplay, err := repo.GetReplay(ctx, "rep-zstd-1")
	if err != nil || gotReplay.ID != "rep-zstd-1" || gotReplay.Format != domain.FormatTwist {
		t.Fatalf("GetReplay mismatch: %+v err=%v", gotReplay, err)
	}

	cards := []domain.Card{
		{ID: "CS2_029", DBFId: 315, Name: "Fireball", Collectible: true, UpdatedAt: now},
	}
	if err := repo.UpsertCards(ctx, cards, now); err != nil {
		t.Fatalf("UpsertCards error: %v", err)
	}
	unindexedCards, err := repo.ListUnindexedCards(ctx, 10)
	if err != nil || len(unindexedCards) != 1 {
		t.Fatalf("expected 1 unindexed card, got %d err=%v", len(unindexedCards), err)
	}
	if err := repo.MarkCardsGraphIndexed(ctx, []string{"CS2_029"}, now); err != nil {
		t.Fatalf("MarkCardsGraphIndexed error: %v", err)
	}
	unindexedCards, err = repo.ListUnindexedCards(ctx, 10)
	if err != nil || len(unindexedCards) != 0 {
		t.Fatalf("expected 0 unindexed cards, got %d err=%v", len(unindexedCards), err)
	}
}

func TestSQLiteRepository_SaveGameIdempotent(t *testing.T) {
	ctx := context.Background()
	repo, err := sqlite.Open("")
	if err != nil {
		t.Fatalf("sqlite.Open error: %v", err)
	}
	defer func() { _ = repo.Close() }()

	now := time.Date(2027, 1, 1, 14, 0, 0, 0, time.UTC)
	rec := domain.GameRecord{
		GameID:       "idemp-game-1",
		Format:       domain.FormatStandard,
		PlayerName:   "Alice",
		OpponentName: "Bob",
		Result:       "WIN",
		StartedAt:    now,
	}
	turns := []domain.GameTurn{
		{GameID: "idemp-game-1", TurnNumber: 1, Player: "Alice", ManaAvailable: 1, ManaSpent: 1, DamageDealt: 2},
	}
	raw := &domain.RawReplay{
		GameID:      "idemp-game-1",
		Payload:     []byte(`{"id":"idemp-game-1"}`),
		Compression: domain.CompressionNone,
		CreatedAt:   now,
	}

	for i := 0; i < 2; i++ {
		if err := repo.SaveGame(ctx, rec, nil, nil, turns, raw); err != nil {
			t.Fatalf("SaveGame #%d error: %v", i+1, err)
		}
	}

	var count int
	if err := repo.DB().QueryRow(`SELECT COUNT(*) FROM games WHERE game_id = ?`, "idemp-game-1").Scan(&count); err != nil {
		t.Fatalf("query games count error: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected exactly 1 row in games for idemp-game-1, got %d", count)
	}
}
