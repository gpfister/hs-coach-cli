// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

// Package sqlite provides a pure-Go SQLite storage adapter (games.db) implementing
// domain.GameStore, domain.ReplayRepository, and domain.CardRepository.
package sqlite

import (
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/klauspost/compress/zstd"
	_ "modernc.org/sqlite"

	"github.com/gpfister/hs-coach-cli/internal/domain"
)

// Repository implements domain.GameStore, domain.ReplayRepository, and domain.CardRepository
// backed by SQLite (games.db).
type Repository struct {
	db *sql.DB
}

// Open opens or initializes the SQLite database at dbPath (or in-memory if empty),
// enabling WAL mode, foreign keys, and running idempotent schema migrations.
func Open(dbPath string) (*Repository, error) {
	dsn := ":memory:"
	if dbPath != "" {
		if err := os.MkdirAll(filepath.Dir(dbPath), 0o750); err != nil {
			return nil, fmt.Errorf("create sqlite directory: %w", err)
		}
		dsn = dbPath
	}

	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite database: %w", err)
	}
	if dbPath == "" {
		// Keep a single connection for in-memory databases so schema/data persist across queries.
		db.SetMaxOpenConns(1)
	}

	repo := &Repository{db: db}
	if err := repo.init(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return repo, nil
}

func (r *Repository) init() error {
	pragmas := []string{
		"PRAGMA journal_mode = WAL;",
		"PRAGMA foreign_keys = ON;",
	}
	for _, p := range pragmas {
		if _, err := r.db.Exec(p); err != nil {
			return fmt.Errorf("execute sqlite pragma %q: %w", p, err)
		}
	}

	ddl := []string{
		`CREATE TABLE IF NOT EXISTS decks (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL DEFAULT '',
			format TEXT NOT NULL DEFAULT '',
			hero_class TEXT NOT NULL DEFAULT '',
			deckstring TEXT NOT NULL DEFAULT '',
			cards_json TEXT NOT NULL DEFAULT '{}',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS deck_aliases (
			alias TEXT PRIMARY KEY,
			deck_id TEXT NOT NULL,
			name TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			FOREIGN KEY (deck_id) REFERENCES decks(id) ON DELETE CASCADE
		);`,
		`CREATE TABLE IF NOT EXISTS games (
			game_id TEXT PRIMARY KEY,
			format TEXT NOT NULL,
			player_name TEXT NOT NULL DEFAULT '',
			opponent_name TEXT NOT NULL DEFAULT '',
			player_deck_id TEXT,
			opponent_deck_id TEXT,
			result TEXT NOT NULL DEFAULT '',
			started_at TEXT NOT NULL,
			ended_at TEXT,
			otk_type TEXT NOT NULL DEFAULT '',
			graph_indexed_at TEXT,
			FOREIGN KEY (player_deck_id) REFERENCES decks(id) ON DELETE SET NULL,
			FOREIGN KEY (opponent_deck_id) REFERENCES decks(id) ON DELETE SET NULL
		);`,
		`CREATE TABLE IF NOT EXISTS raw_replays (
			game_id TEXT PRIMARY KEY,
			payload BLOB NOT NULL,
			compression TEXT NOT NULL CHECK (compression IN ('zstd', 'gzip', 'none')),
			created_at TEXT NOT NULL,
			FOREIGN KEY (game_id) REFERENCES games(game_id) ON DELETE CASCADE
		);`,
		`CREATE TABLE IF NOT EXISTS game_turns (
			game_id TEXT NOT NULL,
			turn_number INTEGER NOT NULL,
			player TEXT NOT NULL DEFAULT '',
			mana_available INTEGER NOT NULL DEFAULT 0,
			mana_spent INTEGER NOT NULL DEFAULT 0,
			mana_wasted INTEGER GENERATED ALWAYS AS (CASE WHEN mana_available > mana_spent THEN mana_available - mana_spent ELSE 0 END) VIRTUAL,
			damage_dealt INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (game_id, turn_number, player),
			FOREIGN KEY (game_id) REFERENCES games(game_id) ON DELETE CASCADE
		);`,
		`CREATE TABLE IF NOT EXISTS cards (
			id TEXT PRIMARY KEY,
			dbf_id INTEGER NOT NULL DEFAULT 0,
			name TEXT NOT NULL DEFAULT '',
			card_set TEXT NOT NULL DEFAULT '',
			card_class TEXT NOT NULL DEFAULT '',
			rarity TEXT NOT NULL DEFAULT '',
			card_type TEXT NOT NULL DEFAULT '',
			cost INTEGER NOT NULL DEFAULT 0,
			text TEXT NOT NULL DEFAULT '',
			collectible INTEGER NOT NULL DEFAULT 0,
			updated_at TEXT NOT NULL,
			graph_indexed_at TEXT
		);`,
		`CREATE TABLE IF NOT EXISTS meta (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_games_player_deck ON games(player_deck_id);`,
		`CREATE INDEX IF NOT EXISTS idx_games_matchup ON games(player_deck_id, opponent_deck_id);`,
		`CREATE INDEX IF NOT EXISTS idx_games_otk ON games(otk_type);`,
	}

	for _, stmt := range ddl {
		if _, err := r.db.Exec(stmt); err != nil {
			return fmt.Errorf("init sqlite schema: %w", err)
		}
	}
	return nil
}

// Close releases underlying SQLite database resources.
func (r *Repository) Close() error {
	if r == nil || r.db == nil {
		return nil
	}
	return r.db.Close()
}

// DB exposes the underlying *sql.DB for diagnostics or inspection tests.
func (r *Repository) DB() *sql.DB {
	return r.db
}

// SaveGame atomically persists match, canonical decks/aliases, turns, and raw replay in a single transaction.
func (r *Repository) SaveGame(
	ctx context.Context,
	record domain.GameRecord,
	playerDeck *domain.Deck,
	opponentDeck *domain.Deck,
	turns []domain.GameTurn,
	raw *domain.RawReplay,
) error {
	if record.GameID == "" {
		return fmt.Errorf("game_id is required")
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin sqlite tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if err := upsertDeckTx(ctx, tx, playerDeck); err != nil {
		return err
	}
	if err := upsertDeckTx(ctx, tx, opponentDeck); err != nil {
		return err
	}

	var playerDeckID, opponentDeckID any
	if record.PlayerDeckID != "" {
		playerDeckID = record.PlayerDeckID
	} else if playerDeck != nil && playerDeck.ID != "" {
		playerDeckID = playerDeck.ID
	}
	if record.OpponentDeckID != "" {
		opponentDeckID = record.OpponentDeckID
	} else if opponentDeck != nil && opponentDeck.ID != "" {
		opponentDeckID = opponentDeck.ID
	}

	startedAt := record.StartedAt
	if startedAt.IsZero() {
		startedAt = time.Now().UTC()
	}

	var endedAt any
	if record.EndedAt != nil {
		endedAt = record.EndedAt.UTC().Format(time.RFC3339Nano)
	}
	var graphIndexedAt any
	if record.GraphIndexedAt != nil {
		graphIndexedAt = record.GraphIndexedAt.UTC().Format(time.RFC3339Nano)
	}

	_, err = tx.ExecContext(ctx, `
		INSERT OR IGNORE INTO games (
			game_id, format, player_name, opponent_name,
			player_deck_id, opponent_deck_id, result,
			started_at, ended_at, otk_type, graph_indexed_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`,
		record.GameID,
		string(record.Format),
		record.PlayerName,
		record.OpponentName,
		playerDeckID,
		opponentDeckID,
		record.Result,
		startedAt.UTC().Format(time.RFC3339Nano),
		endedAt,
		string(record.OTKType),
		graphIndexedAt,
	)
	if err != nil {
		return fmt.Errorf("insert game %s: %w", record.GameID, err)
	}

	if raw != nil && len(raw.Payload) > 0 {
		comp := raw.Compression
		if comp == "" {
			comp = domain.CompressionNone
		}
		createdAt := raw.CreatedAt
		if createdAt.IsZero() {
			createdAt = time.Now().UTC()
		}
		_, err = tx.ExecContext(ctx, `
			INSERT OR IGNORE INTO raw_replays (game_id, payload, compression, created_at)
			VALUES (?, ?, ?, ?)
		`, record.GameID, raw.Payload, string(comp), createdAt.UTC().Format(time.RFC3339Nano))
		if err != nil {
			return fmt.Errorf("insert raw replay %s: %w", record.GameID, err)
		}
	}

	for _, turn := range turns {
		_, err = tx.ExecContext(ctx, `
			INSERT OR IGNORE INTO game_turns (
				game_id, turn_number, player, mana_available, mana_spent, damage_dealt
			) VALUES (?, ?, ?, ?, ?, ?)
		`, record.GameID, turn.TurnNumber, turn.Player, turn.ManaAvailable, turn.ManaSpent, turn.DamageDealt)
		if err != nil {
			return fmt.Errorf("insert game turn %s#%d: %w", record.GameID, turn.TurnNumber, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit sqlite tx: %w", err)
	}
	return nil
}

func upsertDeckTx(ctx context.Context, tx *sql.Tx, deck *domain.Deck) error {
	if deck == nil || deck.ID == "" {
		return nil
	}
	now := time.Now().UTC()
	createdAt := deck.CreatedAt
	if createdAt.IsZero() {
		createdAt = now
	}
	updatedAt := deck.UpdatedAt
	if updatedAt.IsZero() {
		updatedAt = now
	}
	cardsJSON, err := json.Marshal(deck.Cards)
	if err != nil {
		return fmt.Errorf("marshal deck cards: %w", err)
	}

	_, err = tx.ExecContext(ctx, `
		INSERT INTO decks (id, name, format, hero_class, deckstring, cards_json, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name = CASE WHEN excluded.name != '' THEN excluded.name ELSE decks.name END,
			format = CASE WHEN excluded.format != '' THEN excluded.format ELSE decks.format END,
			hero_class = CASE WHEN excluded.hero_class != '' THEN excluded.hero_class ELSE decks.hero_class END,
			deckstring = CASE WHEN excluded.deckstring != '' THEN excluded.deckstring ELSE decks.deckstring END,
			updated_at = excluded.updated_at
	`,
		deck.ID,
		deck.Name,
		string(deck.Format),
		deck.HeroClass,
		deck.Deckstring,
		string(cardsJSON),
		createdAt.UTC().Format(time.RFC3339Nano),
		updatedAt.UTC().Format(time.RFC3339Nano),
	)
	if err != nil {
		return fmt.Errorf("upsert deck %s: %w", deck.ID, err)
	}

	alias := deck.Deckstring
	if alias == "" {
		alias = deck.Name
	}
	if alias != "" {
		_, err = tx.ExecContext(ctx, `
			INSERT OR IGNORE INTO deck_aliases (alias, deck_id, name, created_at)
			VALUES (?, ?, ?, ?)
		`, alias, deck.ID, deck.Name, createdAt.UTC().Format(time.RFC3339Nano))
		if err != nil {
			return fmt.Errorf("insert deck alias: %w", err)
		}
	}
	return nil
}

// GetGame retrieves a GameRecord by game_id.
func (r *Repository) GetGame(ctx context.Context, gameID string) (domain.GameRecord, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT game_id, format, player_name, opponent_name,
		       COALESCE(player_deck_id, ''), COALESCE(opponent_deck_id, ''),
		       result, started_at, ended_at, otk_type, graph_indexed_at
		FROM games WHERE game_id = ?
	`, gameID)

	rec, err := scanGameRecord(row)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.GameRecord{}, domain.ErrNotFound
	}
	return rec, err
}

// GetGameTurns returns all turn telemetry rows for a game_id ordered by turn_number.
func (r *Repository) GetGameTurns(ctx context.Context, gameID string) ([]domain.GameTurn, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT game_id, turn_number, player, mana_available, mana_spent, mana_wasted, damage_dealt
		FROM game_turns
		WHERE game_id = ?
		ORDER BY turn_number ASC, player ASC
	`, gameID)
	if err != nil {
		return nil, fmt.Errorf("query game turns: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var turns []domain.GameTurn
	for rows.Next() {
		var t domain.GameTurn
		if err := rows.Scan(&t.GameID, &t.TurnNumber, &t.Player, &t.ManaAvailable, &t.ManaSpent, &t.ManaWasted, &t.DamageDealt); err != nil {
			return nil, fmt.Errorf("scan game turn: %w", err)
		}
		turns = append(turns, t)
	}
	return turns, rows.Err()
}

// ListUnindexedGames returns games where graph_indexed_at IS NULL.
func (r *Repository) ListUnindexedGames(ctx context.Context, limit int) ([]domain.GameRecord, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT game_id, format, player_name, opponent_name,
		       COALESCE(player_deck_id, ''), COALESCE(opponent_deck_id, ''),
		       result, started_at, ended_at, otk_type, graph_indexed_at
		FROM games
		WHERE graph_indexed_at IS NULL
		ORDER BY started_at ASC
		LIMIT ?
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("list unindexed games: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []domain.GameRecord
	for rows.Next() {
		rec, err := scanGameRecord(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

// MarkGameGraphIndexed sets graph_indexed_at for a game_id in games.db.
func (r *Repository) MarkGameGraphIndexed(ctx context.Context, gameID string, indexedAt time.Time) error {
	if indexedAt.IsZero() {
		indexedAt = time.Now().UTC()
	}
	res, err := r.db.ExecContext(ctx, `
		UPDATE games SET graph_indexed_at = ? WHERE game_id = ?
	`, indexedAt.UTC().Format(time.RFC3339Nano), gameID)
	if err != nil {
		return fmt.Errorf("mark game graph indexed: %w", err)
	}
	affected, err := res.RowsAffected()
	if err == nil && affected == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// SaveReplay implements domain.ReplayRepository using zstd-compressed raw_replays inside a transaction.
func (r *Repository) SaveReplay(ctx context.Context, replay domain.GameReplay) error {
	rawJSON, err := json.Marshal(replay)
	if err != nil {
		return fmt.Errorf("marshal replay: %w", err)
	}
	compressed, err := compressPayload(rawJSON, domain.CompressionZstd)
	if err != nil {
		return err
	}

	var playerDeck *domain.Deck
	var playerDeckID string
	if replay.Deck != nil && replay.Deck.DeckID != "" {
		playerDeckID = replay.Deck.DeckID
		playerDeck = &domain.Deck{
			ID:        replay.Deck.DeckID,
			Name:      replay.Deck.Name,
			Format:    replay.Deck.Format,
			HeroClass: replay.Deck.HeroClass,
			Cards:     replay.Deck.Cards,
			CreatedAt: replay.StartedAt,
			UpdatedAt: replay.Deck.UpdatedAt,
		}
	}

	rec := domain.GameRecord{
		GameID:       replay.ID,
		Format:       replay.Format,
		PlayerDeckID: playerDeckID,
		StartedAt:    replay.StartedAt,
		EndedAt:      replay.EndedAt,
	}
	raw := &domain.RawReplay{
		GameID:      replay.ID,
		Payload:     compressed,
		Compression: domain.CompressionZstd,
		CreatedAt:   time.Now().UTC(),
	}
	return r.SaveGame(ctx, rec, playerDeck, nil, nil, raw)
}

// GetReplay retrieves and decompresses a GameReplay by ID.
func (r *Repository) GetReplay(ctx context.Context, id string) (domain.GameReplay, error) {
	var payload []byte
	var compression string
	err := r.db.QueryRowContext(ctx, `
		SELECT payload, compression FROM raw_replays WHERE game_id = ?
	`, id).Scan(&payload, &compression)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.GameReplay{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.GameReplay{}, fmt.Errorf("query raw replay: %w", err)
	}

	rawJSON, err := decompressPayload(payload, domain.CompressionType(compression))
	if err != nil {
		return domain.GameReplay{}, err
	}
	var replay domain.GameReplay
	if err := json.Unmarshal(rawJSON, &replay); err != nil {
		return domain.GameReplay{}, fmt.Errorf("unmarshal replay: %w", err)
	}
	return replay, nil
}

// ListReplays returns all stored GameReplays from raw_replays.
func (r *Repository) ListReplays(ctx context.Context) ([]domain.GameReplay, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT payload, compression FROM raw_replays ORDER BY created_at ASC`)
	if err != nil {
		return nil, fmt.Errorf("list raw replays: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var replays []domain.GameReplay
	for rows.Next() {
		var payload []byte
		var compression string
		if err := rows.Scan(&payload, &compression); err != nil {
			return nil, fmt.Errorf("scan raw replay: %w", err)
		}
		rawJSON, err := decompressPayload(payload, domain.CompressionType(compression))
		if err != nil {
			return nil, err
		}
		var replay domain.GameReplay
		if err := json.Unmarshal(rawJSON, &replay); err != nil {
			return nil, fmt.Errorf("unmarshal replay: %w", err)
		}
		replays = append(replays, replay)
	}
	return replays, rows.Err()
}

// UpsertCards persists synchronized Hearthstone cards into SQLite and records the update timestamp.
func (r *Repository) UpsertCards(ctx context.Context, cards []domain.Card, updatedAt time.Time) error {
	if updatedAt.IsZero() {
		updatedAt = time.Now().UTC()
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin cards tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO cards (
			id, dbf_id, name, card_set, card_class, rarity, card_type, cost, text, collectible, updated_at, graph_indexed_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NULL)
		ON CONFLICT(id) DO UPDATE SET
			dbf_id = excluded.dbf_id,
			name = excluded.name,
			card_set = excluded.card_set,
			card_class = excluded.card_class,
			rarity = excluded.rarity,
			card_type = excluded.card_type,
			cost = excluded.cost,
			text = excluded.text,
			collectible = excluded.collectible,
			updated_at = excluded.updated_at,
			graph_indexed_at = NULL
	`)
	if err != nil {
		return fmt.Errorf("prepare card upsert: %w", err)
	}
	defer func() { _ = stmt.Close() }()

	ts := updatedAt.UTC().Format(time.RFC3339Nano)
	for _, c := range cards {
		collectible := 0
		if c.Collectible {
			collectible = 1
		}
		cardTS := ts
		if !c.UpdatedAt.IsZero() {
			cardTS = c.UpdatedAt.UTC().Format(time.RFC3339Nano)
		}
		if _, err := stmt.ExecContext(ctx, c.ID, c.DBFId, c.Name, c.Set, c.CardClass, c.Rarity, c.Type, c.Cost, c.Text, collectible, cardTS); err != nil {
			return fmt.Errorf("upsert card %s: %w", c.ID, err)
		}
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO meta (key, value) VALUES ('cards_updated_at', ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value
	`, ts); err != nil {
		return fmt.Errorf("update cards_updated_at: %w", err)
	}

	return tx.Commit()
}

// GetCard retrieves a Card by ID.
func (r *Repository) GetCard(ctx context.Context, id string) (domain.Card, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT id, dbf_id, name, card_set, card_class, rarity, card_type, cost, text, collectible, updated_at
		FROM cards WHERE id = ?
	`, id)
	c, err := scanCard(row)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Card{}, domain.ErrNotFound
	}
	return c, err
}

// CountCards returns the total number of stored cards.
func (r *Repository) CountCards(ctx context.Context) (int, error) {
	var count int
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM cards`).Scan(&count); err != nil {
		return 0, fmt.Errorf("count cards: %w", err)
	}
	return count, nil
}

// LastUpdated returns the timestamp of the most recent card sync.
func (r *Repository) LastUpdated(ctx context.Context) (time.Time, error) {
	var val string
	err := r.db.QueryRowContext(ctx, `SELECT value FROM meta WHERE key = 'cards_updated_at'`).Scan(&val)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("query cards_updated_at: %w", err)
	}
	parsed, err := time.Parse(time.RFC3339Nano, val)
	if err != nil {
		return time.Time{}, nil
	}
	return parsed, nil
}

// ListUnindexedCards returns cards where graph_indexed_at IS NULL.
func (r *Repository) ListUnindexedCards(ctx context.Context, limit int) ([]domain.Card, error) {
	if limit <= 0 {
		limit = 500
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, dbf_id, name, card_set, card_class, rarity, card_type, cost, text, collectible, updated_at
		FROM cards
		WHERE graph_indexed_at IS NULL
		ORDER BY id ASC
		LIMIT ?
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("list unindexed cards: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []domain.Card
	for rows.Next() {
		c, err := scanCard(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// MarkCardsGraphIndexed sets graph_indexed_at for the given card IDs.
func (r *Repository) MarkCardsGraphIndexed(ctx context.Context, cardIDs []string, indexedAt time.Time) error {
	if len(cardIDs) == 0 {
		return nil
	}
	if indexedAt.IsZero() {
		indexedAt = time.Now().UTC()
	}
	ts := indexedAt.UTC().Format(time.RFC3339Nano)

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin mark cards tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	placeholders := strings.Repeat("?,", len(cardIDs))
	placeholders = strings.TrimSuffix(placeholders, ",")
	args := make([]any, 0, len(cardIDs)+1)
	args = append(args, ts)
	for _, id := range cardIDs {
		args = append(args, id)
	}

	query := fmt.Sprintf("UPDATE cards SET graph_indexed_at = ? WHERE id IN (%s)", placeholders)
	if _, err := tx.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("mark cards graph indexed: %w", err)
	}
	return tx.Commit()
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanGameRecord(s rowScanner) (domain.GameRecord, error) {
	var (
		rec         domain.GameRecord
		formatStr   string
		startedStr  string
		endedStr    sql.NullString
		otkStr      string
		indexedStr  sql.NullString
	)
	if err := s.Scan(
		&rec.GameID,
		&formatStr,
		&rec.PlayerName,
		&rec.OpponentName,
		&rec.PlayerDeckID,
		&rec.OpponentDeckID,
		&rec.Result,
		&startedStr,
		&endedStr,
		&otkStr,
		&indexedStr,
	); err != nil {
		return domain.GameRecord{}, err
	}
	rec.Format = domain.Format(formatStr)
	rec.OTKType = domain.OTKType(otkStr)
	if t, err := time.Parse(time.RFC3339Nano, startedStr); err == nil {
		rec.StartedAt = t
	}
	if endedStr.Valid && endedStr.String != "" {
		if t, err := time.Parse(time.RFC3339Nano, endedStr.String); err == nil {
			rec.EndedAt = &t
		}
	}
	if indexedStr.Valid && indexedStr.String != "" {
		if t, err := time.Parse(time.RFC3339Nano, indexedStr.String); err == nil {
			rec.GraphIndexedAt = &t
		}
	}
	return rec, nil
}

func scanCard(s rowScanner) (domain.Card, error) {
	var (
		c           domain.Card
		collectible int
		updatedStr  string
	)
	if err := s.Scan(&c.ID, &c.DBFId, &c.Name, &c.Set, &c.CardClass, &c.Rarity, &c.Type, &c.Cost, &c.Text, &collectible, &updatedStr); err != nil {
		return domain.Card{}, err
	}
	c.Collectible = collectible != 0
	if t, err := time.Parse(time.RFC3339Nano, updatedStr); err == nil {
		c.UpdatedAt = t
	}
	return c, nil
}

func compressPayload(data []byte, comp domain.CompressionType) ([]byte, error) {
	switch comp {
	case domain.CompressionNone, "":
		return data, nil
	case domain.CompressionZstd:
		enc, err := zstd.NewWriter(nil)
		if err != nil {
			return nil, fmt.Errorf("create zstd writer: %w", err)
		}
		defer func() { _ = enc.Close() }()
		return enc.EncodeAll(data, make([]byte, 0, len(data))), nil
	case domain.CompressionGzip:
		var buf bytes.Buffer
		gw := gzip.NewWriter(&buf)
		if _, err := gw.Write(data); err != nil {
			return nil, fmt.Errorf("gzip write: %w", err)
		}
		if err := gw.Close(); err != nil {
			return nil, fmt.Errorf("gzip close: %w", err)
		}
		return buf.Bytes(), nil
	default:
		return nil, fmt.Errorf("unsupported compression %q", comp)
	}
}

func decompressPayload(data []byte, comp domain.CompressionType) ([]byte, error) {
	switch comp {
	case domain.CompressionNone, "":
		return data, nil
	case domain.CompressionZstd:
		dec, err := zstd.NewReader(nil)
		if err != nil {
			return nil, fmt.Errorf("create zstd reader: %w", err)
		}
		defer dec.Close()
		out, err := dec.DecodeAll(data, nil)
		if err != nil {
			return nil, fmt.Errorf("zstd decode: %w", err)
		}
		return out, nil
	case domain.CompressionGzip:
		gr, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("gzip reader: %w", err)
		}
		defer func() { _ = gr.Close() }()
		out, err := io.ReadAll(gr)
		if err != nil {
			return nil, fmt.Errorf("gzip read: %w", err)
		}
		return out, nil
	default:
		return nil, fmt.Errorf("unsupported compression %q", comp)
	}
}
