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
	// FormatUnknown represents an unrecognized format.
	FormatUnknown Format = "UNKNOWN"
)

// IsStandard returns true if the format is Standard.
func (f Format) IsStandard() bool {
	return f == FormatStandard
}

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
	ID        string        `json:"id"`
	ReplayID  string        `json:"replayId"`
	Type      GameEventType `json:"type"`
	Format    Format        `json:"format"`
	PackCode  string        `json:"packCode"`
	Turn      int           `json:"turn"`
	Player    string        `json:"player"`
	CardID    string        `json:"cardId,omitempty"`
	CardName  string        `json:"cardName,omitempty"`
	Message   string        `json:"message"`
	Timestamp time.Time     `json:"timestamp"`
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
