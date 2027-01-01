// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

package usecase

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/gpfister/hs-coach-cli/internal/domain"
)

// BackfillReport summarizes the outcome of a deferred graph/vector backfill pass.
type BackfillReport struct {
	GamesIndexed int
	CardsIndexed int
	Warning      string
}

// BackfillUseCase synchronizes unindexed SQLite games and cards into LadyBugDB GraphStore
// using embeddings from LM Studio.
type BackfillUseCase struct {
	gameStore   domain.GameStore
	graphStore  domain.GraphStore
	embedClient domain.EmbeddingClient
	now         func() time.Time
}

// NewBackfillUseCase constructs a BackfillUseCase.
func NewBackfillUseCase(
	gameStore domain.GameStore,
	graphStore domain.GraphStore,
	embedClient domain.EmbeddingClient,
	now func() time.Time,
) *BackfillUseCase {
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}
	return &BackfillUseCase{
		gameStore:   gameStore,
		graphStore:  graphStore,
		embedClient: embedClient,
		now:         now,
	}
}

// Run backfills unindexed games and cards from SQLite into GraphStore.
// Embedding service unavailability is treated as non-fatal and reported via BackfillReport.Warning.
func (uc *BackfillUseCase) Run(ctx context.Context) (BackfillReport, error) {
	var report BackfillReport
	if uc == nil || uc.gameStore == nil || uc.graphStore == nil || uc.embedClient == nil {
		return report, nil
	}

	games, err := uc.gameStore.ListUnindexedGames(ctx, 50)
	if err != nil {
		return report, fmt.Errorf("list unindexed games: %w", err)
	}

	for _, g := range games {
		turns, err := uc.gameStore.GetGameTurns(ctx, g.GameID)
		if err != nil {
			return report, fmt.Errorf("get turns for %s: %w", g.GameID, err)
		}
		if err := uc.IndexSingleGame(ctx, g, turns); err != nil {
			report.Warning = fmt.Sprintf("deferred graph backfill paused: %v", err)
			return report, nil
		}
		report.GamesIndexed++
	}

	cards, err := uc.gameStore.ListUnindexedCards(ctx, 200)
	if err != nil {
		return report, fmt.Errorf("list unindexed cards: %w", err)
	}
	if len(cards) > 0 {
		if err := uc.IndexCardBatch(ctx, cards); err != nil {
			report.Warning = fmt.Sprintf("deferred card vector backfill paused: %v", err)
			return report, nil
		}
		report.CardsIndexed += len(cards)
	}

	return report, nil
}

// IndexSingleGame generates state embeddings for a game, indexes it into GraphStore,
// and marks games.graph_indexed_at in SQLite only after GraphStore succeeds.
func (uc *BackfillUseCase) IndexSingleGame(ctx context.Context, g domain.GameRecord, turns []domain.GameTurn) error {
	if uc == nil || uc.gameStore == nil || uc.graphStore == nil || uc.embedClient == nil {
		return fmt.Errorf("backfill dependencies not configured")
	}

	texts := make([]string, 0, len(turns)+1)
	stateTemplates := make([]domain.StateNode, 0, len(turns)+1)

	if len(turns) == 0 {
		summary := fmt.Sprintf("Match %s format=%s result=%s otk=%s", g.GameID, g.Format, g.Result, g.OTKType)
		texts = append(texts, summary)
		stateTemplates = append(stateTemplates, domain.StateNode{
			StateID:    fmt.Sprintf("%s:t0", g.GameID),
			GameID:     g.GameID,
			TurnNumber: 0,
			Player:     g.PlayerName,
			ActionName: "MATCH_SUMMARY",
			Summary:    summary,
		})
	} else {
		for _, t := range turns {
			summary := fmt.Sprintf("Turn %d player=%s mana=%d/%d dmg=%d format=%s",
				t.TurnNumber, t.Player, t.ManaSpent, t.ManaAvailable, t.DamageDealt, g.Format)
			texts = append(texts, summary)
			stateTemplates = append(stateTemplates, domain.StateNode{
				StateID:    fmt.Sprintf("%s:t%d:%s", g.GameID, t.TurnNumber, t.Player),
				GameID:     g.GameID,
				TurnNumber: t.TurnNumber,
				Player:     t.Player,
				ActionName: "TURN_ACTION",
				Summary:    summary,
			})
		}
	}

	vecs, err := uc.embedClient.Embed(ctx, texts)
	if err != nil {
		return err
	}
	if len(vecs) != len(stateTemplates) {
		return fmt.Errorf("%w: embedding count mismatch", domain.ErrEmbeddingUnavailable)
	}
	for i := range stateTemplates {
		stateTemplates[i].Embedding = vecs[i]
	}

	input := domain.GraphGameInput{
		Game:              g,
		PlayerArchetype:   g.PlayerDeckID,
		OpponentArchetype: g.OpponentDeckID,
		States:            stateTemplates,
	}
	if err := uc.graphStore.IndexGame(ctx, input); err != nil {
		return err
	}
	return uc.gameStore.MarkGameGraphIndexed(ctx, g.GameID, uc.now())
}

// IndexCardBatch generates card embeddings, indexes them into GraphStore,
// and marks cards.graph_indexed_at in SQLite only after GraphStore succeeds.
func (uc *BackfillUseCase) IndexCardBatch(ctx context.Context, cards []domain.Card) error {
	if len(cards) == 0 {
		return nil
	}
	if uc == nil || uc.gameStore == nil || uc.graphStore == nil || uc.embedClient == nil {
		return fmt.Errorf("backfill dependencies not configured")
	}
	texts := make([]string, len(cards))
	ids := make([]string, len(cards))
	for i, c := range cards {
		ids[i] = c.ID
		texts[i] = strings.TrimSpace(fmt.Sprintf("%s %s %s %s", c.Name, c.CardClass, c.Type, c.Text))
	}

	vecs, err := uc.embedClient.Embed(ctx, texts)
	if err != nil {
		return err
	}
	if len(vecs) != len(cards) {
		return fmt.Errorf("%w: card embedding count mismatch", domain.ErrEmbeddingUnavailable)
	}

	payload := make([]domain.CardEmbedding, len(cards))
	for i, c := range cards {
		payload[i] = domain.CardEmbedding{Card: c, Embedding: vecs[i]}
	}
	if err := uc.graphStore.IndexCards(ctx, payload); err != nil {
		return err
	}
	return uc.gameStore.MarkCardsGraphIndexed(ctx, ids, uc.now())
}
