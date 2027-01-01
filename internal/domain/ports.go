// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

package domain

import (
	"context"
	"time"
)

// ReplayRepository persists and retrieves Hearthstone game replays.
type ReplayRepository interface {
	SaveReplay(ctx context.Context, replay GameReplay) error
	GetReplay(ctx context.Context, id string) (GameReplay, error)
	ListReplays(ctx context.Context) ([]GameReplay, error)
}

// GameStore persists relational match, deck, turn, raw replay, and graph-indexing state in SQLite.
type GameStore interface {
	SaveGame(ctx context.Context, record GameRecord, playerDeck *Deck, opponentDeck *Deck, turns []GameTurn, raw *RawReplay) error
	GetGame(ctx context.Context, gameID string) (GameRecord, error)
	GetGameTurns(ctx context.Context, gameID string) ([]GameTurn, error)
	ListUnindexedGames(ctx context.Context, limit int) ([]GameRecord, error)
	MarkGameGraphIndexed(ctx context.Context, gameID string, indexedAt time.Time) error
	ListUnindexedCards(ctx context.Context, limit int) ([]Card, error)
	MarkCardsGraphIndexed(ctx context.Context, cardIDs []string, indexedAt time.Time) error
}

// GraphStore indexes match graphs and 768-dimensional vector embeddings in LadyBugDB.
type GraphStore interface {
	IndexGame(ctx context.Context, input GraphGameInput) error
	FindSimilarActions(ctx context.Context, embedding []float32, limit int) ([]SimilarAction, error)
	IndexCards(ctx context.Context, cards []CardEmbedding) error
	Close() error
}

// EmbeddingClient generates 768-dimensional vector embeddings via local LM Studio.
type EmbeddingClient interface {
	Embed(ctx context.Context, texts []string) ([][]float32, error)
}

// CardRepository persists and queries synchronized Hearthstone card metadata.
type CardRepository interface {
	UpsertCards(ctx context.Context, cards []Card, updatedAt time.Time) error
	GetCard(ctx context.Context, id string) (Card, error)
	CountCards(ctx context.Context) (int, error)
	LastUpdated(ctx context.Context) (time.Time, error)
}

// CardSyncClient fetches card metadata from an external source such as HearthstoneJSON.
type CardSyncClient interface {
	FetchCards(ctx context.Context) ([]Card, error)
}

// LogWatcher streams parsed Hearthstone game events from a log directory.
type LogWatcher interface {
	Watch(ctx context.Context, logDir string) (<-chan GameEvent, <-chan error)
}

// ReleaseClient queries GitHub Releases and downloads release assets and checksums.
type ReleaseClient interface {
	LatestRelease(ctx context.Context) (ReleaseInfo, error)
	DownloadAsset(ctx context.Context, url string, dstPath string) error
	DownloadChecksums(ctx context.Context, url string) (map[string]string, error)
}

// BinaryUpdater handles inspecting and replacing the running CLI executable.
type BinaryUpdater interface {
	CurrentExecutablePath() (string, error)
	ReplaceBinary(ctx context.Context, newBinaryPath string) error
}

// SignatureVerifier verifies the OS-native cryptographic signature of a downloaded binary.
type SignatureVerifier interface {
	VerifySignature(ctx context.Context, binaryPath string) error
}
