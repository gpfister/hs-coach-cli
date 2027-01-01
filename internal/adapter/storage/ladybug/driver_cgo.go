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
	extensions := []string{
		"INSTALL vector;",
		"LOAD vector;",
	}
	for _, q := range extensions {
		res, err := b.conn.Query(q)
		if err != nil {
			return fmt.Errorf("init ladybugdb vector extension (%s): %w", q, err)
		}
		res.Close()
	}

	ddl := []string{
		"CREATE NODE TABLE IF NOT EXISTS Replay(id STRING, payload STRING, PRIMARY KEY(id))",
		"CREATE NODE TABLE IF NOT EXISTS Meta(key STRING, value STRING, PRIMARY KEY(key))",
		"CREATE NODE TABLE IF NOT EXISTS Match(game_id STRING, format STRING, player_name STRING, opponent_name STRING, result STRING, otk_type STRING, PRIMARY KEY(game_id))",
		"CREATE NODE TABLE IF NOT EXISTS ArchetypePair(id STRING, player_archetype STRING, opponent_archetype STRING, PRIMARY KEY(id))",
		"CREATE NODE TABLE IF NOT EXISTS Card(id STRING, dbf_id INT64, name STRING, card_set STRING, card_class STRING, card_embedding FLOAT[384], payload STRING, PRIMARY KEY(id))",
		"CREATE NODE TABLE IF NOT EXISTS State(state_id STRING, game_id STRING, turn_number INT64, player STRING, action_name STRING, summary STRING, state_embedding FLOAT[384], PRIMARY KEY(state_id))",
		"CREATE NODE TABLE IF NOT EXISTS ActionTemplate(name STRING, PRIMARY KEY(name))",
		"CREATE REL TABLE IF NOT EXISTS HAS_STATE(FROM Match TO State)",
		"CREATE REL TABLE IF NOT EXISTS NEXT_STATE(FROM State TO State)",
		"CREATE REL TABLE IF NOT EXISTS MATCHUP(FROM Match TO ArchetypePair)",
		"CREATE REL TABLE IF NOT EXISTS TOOK_ACTION(FROM State TO ActionTemplate)",
		"CREATE REL TABLE IF NOT EXISTS HAS_CARD_IN_HAND(FROM State TO Card)",
		"CREATE REL TABLE IF NOT EXISTS HAS_BOARD_MINION(FROM State TO Card)",
	}
	for _, q := range ddl {
		res, err := b.conn.Query(q)
		if err != nil {
			return fmt.Errorf("init ladybugdb schema: %w", err)
		}
		res.Close()
	}

	vectorIndexes := []string{
		"CALL CREATE_VECTOR_INDEX('State', 'idx_state_embedding', 'state_embedding', metric := 'cosine')",
		"CALL CREATE_VECTOR_INDEX('Card', 'idx_card_embedding', 'card_embedding', metric := 'cosine')",
	}
	for _, q := range vectorIndexes {
		if res, err := b.conn.Query(q); err == nil {
			res.Close()
		}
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

func (b *nativeBackend) IndexGame(ctx context.Context, input domain.GraphGameInput) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	matchStmt, err := b.conn.Prepare("MERGE (m:Match {game_id: $game_id}) SET m.format = $format, m.player_name = $player_name, m.opponent_name = $opponent_name, m.result = $result, m.otk_type = $otk_type")
	if err != nil {
		return err
	}
	defer matchStmt.Close()
	res, err := b.conn.Execute(matchStmt, map[string]any{
		"game_id":       input.Game.GameID,
		"format":        string(input.Game.Format),
		"player_name":   input.Game.PlayerName,
		"opponent_name": input.Game.OpponentName,
		"result":        input.Game.Result,
		"otk_type":      string(input.Game.OTKType),
	})
	if err != nil {
		return err
	}
	res.Close()

	pairID := fmt.Sprintf("%s::%s", input.PlayerArchetype, input.OpponentArchetype)
	pairStmt, err := b.conn.Prepare("MERGE (a:ArchetypePair {id: $id}) SET a.player_archetype = $p, a.opponent_archetype = $o")
	if err != nil {
		return err
	}
	defer pairStmt.Close()
	pairRes, err := b.conn.Execute(pairStmt, map[string]any{
		"id": pairID,
		"p":  input.PlayerArchetype,
		"o":  input.OpponentArchetype,
	})
	if err != nil {
		return err
	}
	pairRes.Close()

	matchupStmt, err := b.conn.Prepare("MATCH (m:Match {game_id: $game_id}), (a:ArchetypePair {id: $pair_id}) MERGE (m)-[:MATCHUP]->(a)")
	if err != nil {
		return err
	}
	defer matchupStmt.Close()
	muRes, err := b.conn.Execute(matchupStmt, map[string]any{"game_id": input.Game.GameID, "pair_id": pairID})
	if err != nil {
		return err
	}
	muRes.Close()

	stateStmt, err := b.conn.Prepare("MERGE (s:State {state_id: $state_id}) SET s.game_id = $game_id, s.turn_number = $turn, s.player = $player, s.action_name = $action, s.summary = $summary, s.state_embedding = $emb")
	if err != nil {
		return err
	}
	defer stateStmt.Close()

	hasStateStmt, err := b.conn.Prepare("MATCH (m:Match {game_id: $game_id}), (s:State {state_id: $state_id}) MERGE (m)-[:HAS_STATE]->(s)")
	if err != nil {
		return err
	}
	defer hasStateStmt.Close()

	nextStateStmt, err := b.conn.Prepare("MATCH (s1:State {state_id: $prev_id}), (s2:State {state_id: $curr_id}) MERGE (s1)-[:NEXT_STATE]->(s2)")
	if err != nil {
		return err
	}
	defer nextStateStmt.Close()

	var prevStateID string
	for _, st := range input.States {
		sr, err := b.conn.Execute(stateStmt, map[string]any{
			"state_id": st.StateID,
			"game_id":  input.Game.GameID,
			"turn":     int64(st.TurnNumber),
			"player":   st.Player,
			"action":   st.ActionName,
			"summary":  st.Summary,
			"emb":      st.Embedding,
		})
		if err != nil {
			return err
		}
		sr.Close()

		hsr, err := b.conn.Execute(hasStateStmt, map[string]any{"game_id": input.Game.GameID, "state_id": st.StateID})
		if err != nil {
			return err
		}
		hsr.Close()

		if prevStateID != "" {
			nsr, err := b.conn.Execute(nextStateStmt, map[string]any{"prev_id": prevStateID, "curr_id": st.StateID})
			if err != nil {
				return err
			}
			nsr.Close()
		}
		prevStateID = st.StateID
	}
	return nil
}

func (b *nativeBackend) FindSimilarActions(ctx context.Context, embedding []float32, limit int) ([]domain.SimilarAction, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	stmt, err := b.conn.Prepare("CALL QUERY_VECTOR_INDEX('State', 'idx_state_embedding', $emb, $k) RETURN node.game_id, node.state_id, node.action_name, node.turn_number, distance")
	if err != nil {
		return nil, err
	}
	defer stmt.Close()

	res, err := b.conn.Execute(stmt, map[string]any{"emb": embedding, "k": int64(limit)})
	if err != nil {
		return nil, err
	}
	defer res.Close()

	var out []domain.SimilarAction
	for res.HasNext() {
		row, err := res.Next()
		if err != nil {
			return nil, err
		}
		gameID, _ := row.GetValue(0)
		stateID, _ := row.GetValue(1)
		actionName, _ := row.GetValue(2)
		turnVal, _ := row.GetValue(3)
		distVal, _ := row.GetValue(4)
		row.Close()

		var turnNum int
		if v, ok := turnVal.(int64); ok {
			turnNum = int(v)
		}
		var similarity float32
		if d, ok := distVal.(float64); ok {
			similarity = float32(1.0 - d)
		} else if d, ok := distVal.(float32); ok {
			similarity = 1.0 - d
		}
		out = append(out, domain.SimilarAction{
			GameID:     fmt.Sprint(gameID),
			StateID:    fmt.Sprint(stateID),
			ActionName: fmt.Sprint(actionName),
			TurnNumber: turnNum,
			Similarity: similarity,
		})
	}
	return out, nil
}

func (b *nativeBackend) IndexCards(ctx context.Context, cards []domain.CardEmbedding) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	stmt, err := b.conn.Prepare("MERGE (c:Card {id: $id}) SET c.dbf_id = $dbf_id, c.name = $name, c.card_set = $card_set, c.card_class = $card_class, c.card_embedding = $emb, c.payload = $payload")
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, ce := range cards {
		payload, err := json.Marshal(ce.Card)
		if err != nil {
			return err
		}
		res, err := b.conn.Execute(stmt, map[string]any{
			"id":         ce.Card.ID,
			"dbf_id":     int64(ce.Card.DBFId),
			"name":       ce.Card.Name,
			"card_set":   ce.Card.Set,
			"card_class": ce.Card.CardClass,
			"emb":        ce.Embedding,
			"payload":    string(payload),
		})
		if err != nil {
			return err
		}
		res.Close()
	}
	return nil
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
