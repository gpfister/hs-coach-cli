// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

package hearthstonejson_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gpfister/hs-coach-cli/internal/adapter/hearthstonejson"
)

func TestClient_FetchCards(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/latest/enUS/cards.collectible.json" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"id":"CS2_029","dbfId":315,"name":"Fireball","set":"CORE","cardClass":"MAGE","cost":4,"collectible":true}]`))
	}))
	defer srv.Close()

	client := hearthstonejson.NewClient(srv.URL, srv.Client())
	cards, err := client.FetchCards(context.Background())
	if err != nil {
		t.Fatalf("FetchCards returned error: %v", err)
	}
	if len(cards) != 1 || cards[0].ID != "CS2_029" || cards[0].Name != "Fireball" {
		t.Fatalf("unexpected cards: %+v", cards)
	}
}
