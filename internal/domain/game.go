// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

package domain

import "time"

// Format represents a Hearthstone play format.
type Format string

const (
	// FormatStandard represents Hearthstone Standard format.
	FormatStandard Format = "STANDARD"
	// FormatWild represents Hearthstone Wild format.
	FormatWild Format = "WILD"
	// FormatCasual represents Hearthstone Casual format.
	FormatCasual Format = "CASUAL"
	// FormatTwist represents Hearthstone Twist format.
	FormatTwist Format = "TWIST"
	// FormatArena represents Hearthstone Arena format.
	FormatArena Format = "ARENA"
	// FormatUnknown represents an unrecognized format.
	FormatUnknown Format = "UNKNOWN"
)

// IsStandard returns true if the format is Standard.
func (f Format) IsStandard() bool {
	return f == FormatStandard
}

// EmbeddingDimensions defines the fixed vector size for LM Studio text-embedding-embeddinggemma-300m.
const EmbeddingDimensions = 768

// OTKType classifies lethal / One-Turn-Kill patterns observed in a match.
type OTKType string

const (
	// OTKTypeNone indicates no OTK pattern was detected.
	OTKTypeNone OTKType = ""
	// OTKTypeDestroyHero indicates a direct hero-destruction effect (e.g., Mecha'thun, Uther).
	OTKTypeDestroyHero OTKType = "DESTROY_HERO"
	// OTKTypeInfiniteDmg indicates an unbounded/infinite damage loop.
	OTKTypeInfiniteDmg OTKType = "INFINITE_DMG"
	// OTKTypeSingleSrcGt20 indicates a single damage source dealing > 20 damage in one turn.
	OTKTypeSingleSrcGt20 OTKType = "SINGLE_SRC_GT_20"
	// OTKTypeMultiSrcGt25 indicates combined damage sources dealing > 25 damage in one turn.
	OTKTypeMultiSrcGt25 OTKType = "MULTI_SRC_GT_25"
)

// CompressionType identifies raw replay payload compression.
type CompressionType string

const (
	// CompressionNone stores raw replay bytes uncompressed.
	CompressionNone CompressionType = "none"
	// CompressionGzip stores raw replay bytes compressed with gzip.
	CompressionGzip CompressionType = "gzip"
	// CompressionZstd stores raw replay bytes compressed with zstd.
	CompressionZstd CompressionType = "zstd"
)

// DefaultLatestPackCode identifies the latest Hearthstone expansion pack filter.
const DefaultLatestPackCode = "LATEST"

// Card represents Hearthstone card metadata synchronized from HearthstoneJSON.
type Card struct {
	ID          string    `json:"id"`
	DBFId       int       `json:"dbfId"`
	Name        string    `json:"name"`
	Set         string    `json:"set"`
	CardClass   string    `json:"cardClass"`
	Rarity      string    `json:"rarity"`
	Type        string    `json:"type"`
	Cost        int       `json:"cost"`
	Text        string    `json:"text"`
	Collectible bool      `json:"collectible"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// DeckState represents the active player's deck state during a game.
type DeckState struct {
	DeckID    string         `json:"deckId"`
	Name      string         `json:"name"`
	Format    Format         `json:"format"`
	HeroClass string         `json:"heroClass"`
	Cards     map[string]int `json:"cards"`
	UpdatedAt time.Time      `json:"updatedAt"`
}

// GameEventType classifies Hearthstone log events.
type GameEventType string

const (
	// EventGameStart signals the start of a Hearthstone match.
	EventGameStart GameEventType = "GAME_START"
	// EventTurnStart signals the start of a turn.
	EventTurnStart GameEventType = "TURN_START"
	// EventCardDrawn signals a card drawn by a player.
	EventCardDrawn GameEventType = "CARD_DRAWN"
	// EventCardPlayed signals a card played by a player.
	EventCardPlayed GameEventType = "CARD_PLAYED"
	// EventDeckUpdated signals a deck state update.
	EventDeckUpdated GameEventType = "DECK_UPDATED"
	// EventGameEnd signals the end of a Hearthstone match.
	EventGameEnd GameEventType = "GAME_END"
	// EventStatus signals an informational monitor status message.
	EventStatus GameEventType = "STATUS"
)

// GameEvent represents a single parsed Hearthstone game event.
type GameEvent struct {
	ID             string        `json:"id"`
	ReplayID       string        `json:"replayId"`
	Type           GameEventType `json:"type"`
	Format         Format        `json:"format"`
	PackCode       string        `json:"packCode"`
	Turn           int           `json:"turn"`
	Player         string        `json:"player"`
	Opponent       string        `json:"opponent,omitempty"`
	CardID         string        `json:"cardId,omitempty"`
	CardName       string        `json:"cardName,omitempty"`
	Zone           string        `json:"zone,omitempty"`
	Creator        string        `json:"creator,omitempty"`
	CreatorDBID    int           `json:"creatorDbid,omitempty"`
	ManaAvailable  int           `json:"manaAvailable,omitempty"`
	ManaSpent      int           `json:"manaSpent,omitempty"`
	DamageDealt    int           `json:"damageDealt,omitempty"`
	DestroysHero   bool          `json:"destroysHero,omitempty"`
	InfiniteDamage bool          `json:"infiniteDamage,omitempty"`
	PatchVersion   string        `json:"patchVersion,omitempty"`
	Result         string        `json:"result,omitempty"`
	Message        string        `json:"message"`
	Timestamp      time.Time     `json:"timestamp"`
}

// GameReplay aggregates a monitored Hearthstone match and its events.
type GameReplay struct {
	ID        string      `json:"id"`
	Format    Format      `json:"format"`
	PackCode  string      `json:"packCode"`
	StartedAt time.Time   `json:"startedAt"`
	EndedAt   *time.Time  `json:"endedAt,omitempty"`
	Deck      *DeckState  `json:"deck,omitempty"`
	Events    []GameEvent `json:"events"`
}

// Deck represents a canonicalized Hearthstone deck keyed by SHA-256 of sorted cards/deckstring.
type Deck struct {
	ID         string         `json:"id"`
	Name       string         `json:"name"`
	Format     Format         `json:"format"`
	HeroClass  string         `json:"heroClass"`
	Deckstring string         `json:"deckstring,omitempty"`
	Cards      map[string]int `json:"cards"`
	CreatedAt  time.Time      `json:"createdAt"`
	UpdatedAt  time.Time      `json:"updatedAt"`
}

// DeckAlias maps an observed deckstring or user-facing name to a canonical Deck ID.
type DeckAlias struct {
	Alias     string    `json:"alias"`
	DeckID    string    `json:"deckId"`
	Name      string    `json:"name,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}

// GameRecord represents a match row persisted in SQLite games.db.
type GameRecord struct {
	GameID         string     `json:"gameId"`
	Format         Format     `json:"format"`
	PlayerName     string     `json:"playerName"`
	OpponentName   string     `json:"opponentName"`
	PlayerDeckID   string     `json:"playerDeckId,omitempty"`
	OpponentDeckID string     `json:"opponentDeckId,omitempty"`
	Result         string     `json:"result,omitempty"`
	StartedAt      time.Time  `json:"startedAt"`
	EndedAt        *time.Time `json:"endedAt,omitempty"`
	OTKType        OTKType    `json:"otkType,omitempty"`
	GraphIndexedAt *time.Time `json:"graphIndexedAt,omitempty"`
}

// RawReplay holds the compressed or raw replay payload for a match.
type RawReplay struct {
	GameID      string          `json:"gameId"`
	Payload     []byte          `json:"payload"`
	Compression CompressionType `json:"compression"`
	CreatedAt   time.Time       `json:"createdAt"`
}

// GameTurn captures turn-by-turn mana and damage telemetry for a match.
type GameTurn struct {
	GameID        string `json:"gameId"`
	TurnNumber    int    `json:"turnNumber"`
	Player        string `json:"player"`
	ManaAvailable int    `json:"manaAvailable"`
	ManaSpent     int    `json:"manaSpent"`
	ManaWasted    int    `json:"manaWasted"`
	DamageDealt   int    `json:"damageDealt"`
}

// ObservedCard represents a card seen in a game log with zone and creator metadata.
type ObservedCard struct {
	CardID      string `json:"cardId"`
	Zone        string `json:"zone"`
	Creator     string `json:"creator,omitempty"`
	CreatorDBID int    `json:"creatorDbid,omitempty"`
	Player      string `json:"player,omitempty"`
}

// StateNode represents an analytical game state node indexed in LadyBugDB.
type StateNode struct {
	StateID        string    `json:"stateId"`
	GameID         string    `json:"gameId"`
	TurnNumber     int       `json:"turnNumber"`
	Player         string    `json:"player"`
	ActionName     string    `json:"actionName"`
	Summary        string    `json:"summary"`
	HandCardIDs    []string  `json:"handCardIds,omitempty"`
	BoardMinionIDs []string  `json:"boardMinionIds,omitempty"`
	Embedding      []float32 `json:"embedding"`
}

// GraphGameInput bundles match metadata and state transitions for GraphStore indexing.
type GraphGameInput struct {
	Game              GameRecord  `json:"game"`
	PlayerArchetype   string      `json:"playerArchetype"`
	OpponentArchetype string      `json:"opponentArchetype"`
	States            []StateNode `json:"states"`
}

// SimilarAction represents a vector-similarity match returned from GraphStore.FindSimilarActions.
type SimilarAction struct {
	GameID     string  `json:"gameId"`
	StateID    string  `json:"stateId"`
	ActionName string  `json:"actionName"`
	TurnNumber int     `json:"turnNumber"`
	Similarity float32 `json:"similarity"`
}

// CardEmbedding pairs a Card with its 768-dimensional vector embedding for GraphStore indexing.
type CardEmbedding struct {
	Card      Card      `json:"card"`
	Embedding []float32 `json:"embedding"`
}
