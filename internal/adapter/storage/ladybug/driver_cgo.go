// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

//go:build cgo && ladybug_native

package ladybug

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	lbug "github.com/LadybugDB/go-ladybug"

	"github.com/gpfister/hs-coach-cli/internal/domain"
)

type nativeBackend struct {
	db   *lbug.Database
	conn *lbug.Connection
}

func openBackend(dbPath string) (store, error) {
	var (
		db  *lbug.Database
		err error
	)
	if dbPath == "" {
		db, err = lbug.OpenInMemoryDatabase(lbug.DefaultSystemConfig())
	} else {
		db, err = lbug.OpenDatabase(dbPath, lbug.DefaultSystemConfig())
	}
	if err != nil {
		return nil, fmt.Errorf("open native ladybugdb: %w", err)
	}

	conn, err := lbug.OpenConnection(db)
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("open ladybugdb connection: %w", err)
	}

	nb := &nativeBackend{db: db, conn: conn}
	if err := nb.initSchema(); err != nil {
		_ = nb.Close()
		return nil, err
	}
	return nb, nil
}

func (b *nativeBackend) initSchema() error {
	ddl := []string{
		"CREATE NODE TABLE IF NOT EXISTS Replay(id STRING, payload STRING, PRIMARY KEY(id))",
		"CREATE NODE TABLE IF NOT EXISTS Card(id STRING, payload STRING, PRIMARY KEY(id))",
		"CREATE NODE TABLE IF NOT EXISTS Meta(key STRING, value STRING, PRIMARY KEY(key))",
	}
	for _, q := range ddl {
		res, err := b.conn.Query(q)
		if err != nil {
			return fmt.Errorf("init ladybugdb schema: %w", err)
		}
		res.Close()
	}
	return nil
}

func (b *nativeBackend) SaveReplay(ctx context.Context, replay domain.GameReplay) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	payload, err := json.Marshal(replay)
	if err != nil {
		return err
	}
	stmt, err := b.conn.Prepare("MERGE (r:Replay {id: $id}) SET r.payload = $payload")
	if err != nil {
		return err
	}
	defer stmt.Close()

	res, err := b.conn.Execute(stmt, map[string]any{"id": replay.ID, "payload": string(payload)})
	if err != nil {
		return err
	}
	res.Close()
	return nil
}

func (b *nativeBackend) GetReplay(ctx context.Context, id string) (domain.GameReplay, error) {
	if err := ctx.Err(); err != nil {
		return domain.GameReplay{}, err
	}
	stmt, err := b.conn.Prepare("MATCH (r:Replay {id: $id}) RETURN r.payload")
	if err != nil {
		return domain.GameReplay{}, err
	}
	defer stmt.Close()

	res, err := b.conn.Execute(stmt, map[string]any{"id": id})
	if err != nil {
		return domain.GameReplay{}, err
	}
	defer res.Close()

	if !res.HasNext() {
		return domain.GameReplay{}, domain.ErrNotFound
	}
	row, err := res.Next()
	if err != nil {
		return domain.GameReplay{}, err
	}
	defer row.Close()

	val, err := row.GetValue(0)
	if err != nil {
		return domain.GameReplay{}, err
	}
	var replay domain.GameReplay
	if err := json.Unmarshal([]byte(fmt.Sprint(val)), &replay); err != nil {
		return domain.GameReplay{}, err
	}
	return replay, nil
}

func (b *nativeBackend) ListReplays(ctx context.Context) ([]domain.GameReplay, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	res, err := b.conn.Query("MATCH (r:Replay) RETURN r.payload")
	if err != nil {
		return nil, err
	}
	defer res.Close()

	var replays []domain.GameReplay
	for res.HasNext() {
		row, err := res.Next()
		if err != nil {
			return nil, err
		}
		val, err := row.GetValue(0)
		row.Close()
		if err != nil {
			return nil, err
		}
		var replay domain.GameReplay
		if err := json.Unmarshal([]byte(fmt.Sprint(val)), &replay); err != nil {
			return nil, err
		}
		replays = append(replays, replay)
	}
	return replays, nil
}

func (b *nativeBackend) UpsertCards(ctx context.Context, cards []domain.Card, updatedAt time.Time) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	stmt, err := b.conn.Prepare("MERGE (c:Card {id: $id}) SET c.payload = $payload")
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, card := range cards {
		payload, err := json.Marshal(card)
		if err != nil {
			return err
		}
		res, err := b.conn.Execute(stmt, map[string]any{"id": card.ID, "payload": string(payload)})
		if err != nil {
			return err
		}
		res.Close()
	}

	metaStmt, err := b.conn.Prepare("MERGE (m:Meta {key: 'cards_updated_at'}) SET m.value = $val")
	if err != nil {
		return err
	}
	defer metaStmt.Close()

	metaRes, err := b.conn.Execute(metaStmt, map[string]any{"val": updatedAt.UTC().Format(time.RFC3339Nano)})
	if err != nil {
		return err
	}
	metaRes.Close()
	return nil
}

func (b *nativeBackend) GetCard(ctx context.Context, id string) (domain.Card, error) {
	if err := ctx.Err(); err != nil {
		return domain.Card{}, err
	}
	stmt, err := b.conn.Prepare("MATCH (c:Card {id: $id}) RETURN c.payload")
	if err != nil {
		return domain.Card{}, err
	}
	defer stmt.Close()

	res, err := b.conn.Execute(stmt, map[string]any{"id": id})
	if err != nil {
		return domain.Card{}, err
	}
	defer res.Close()

	if !res.HasNext() {
		return domain.Card{}, domain.ErrNotFound
	}
	row, err := res.Next()
	if err != nil {
		return domain.Card{}, err
	}
	defer row.Close()

	val, err := row.GetValue(0)
	if err != nil {
		return domain.Card{}, err
	}
	var card domain.Card
	if err := json.Unmarshal([]byte(fmt.Sprint(val)), &card); err != nil {
		return domain.Card{}, err
	}
	return card, nil
}

func (b *nativeBackend) CountCards(ctx context.Context) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	res, err := b.conn.Query("MATCH (c:Card) RETURN count(c)")
	if err != nil {
		return 0, err
	}
	defer res.Close()

	if !res.HasNext() {
		return 0, nil
	}
	row, err := res.Next()
	if err != nil {
		return 0, err
	}
	defer row.Close()

	val, err := row.GetValue(0)
	if err != nil {
		return 0, err
	}
	switch v := val.(type) {
	case int64:
		return int(v), nil
	case int:
		return v, nil
	default:
		return 0, nil
	}
}

func (b *nativeBackend) LastUpdated(ctx context.Context) (time.Time, error) {
	if err := ctx.Err(); err != nil {
		return time.Time{}, err
	}
	res, err := b.conn.Query("MATCH (m:Meta {key: 'cards_updated_at'}) RETURN m.value")
	if err != nil {
		return time.Time{}, err
	}
	defer res.Close()

	if !res.HasNext() {
		return time.Time{}, nil
	}
	row, err := res.Next()
	if err != nil {
		return time.Time{}, err
	}
	defer row.Close()

	val, err := row.GetValue(0)
	if err != nil {
		return time.Time{}, err
	}
	parsed, err := time.Parse(time.RFC3339Nano, fmt.Sprint(val))
	if err != nil {
		return time.Time{}, nil
	}
	return parsed, nil
}

func (b *nativeBackend) Close() error {
	if b.conn != nil {
		b.conn.Close()
	}
	if b.db != nil {
		b.db.Close()
	}
	return nil
}
