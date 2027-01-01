// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

package lmstudio_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gpfister/hs-coach-cli/internal/adapter/lmstudio"
	"github.com/gpfister/hs-coach-cli/internal/domain"
)

func TestClient_Embed_Success(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/embeddings" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		vec := make([]float32, domain.EmbeddingDimensions)
		vec[0] = 0.5
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]any{
				{"index": 0, "embedding": vec},
			},
		})
	}))
	defer srv.Close()

	client := lmstudio.NewClient(srv.URL, "", srv.Client())
	vecs, err := client.Embed(context.Background(), []string{"Turn 1 play Fireball"})
	if err != nil {
		t.Fatalf("Embed error: %v", err)
	}
	if len(vecs) != 1 || len(vecs[0]) != domain.EmbeddingDimensions || vecs[0][0] != 0.5 {
		t.Fatalf("unexpected embeddings: len=%d dim=%d", len(vecs), len(vecs[0]))
	}
}

func TestClient_Embed_UnreachableAndBadStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	client := lmstudio.NewClient(srv.URL, "", srv.Client())
	if _, err := client.Embed(context.Background(), []string{"hello"}); !errors.Is(err, domain.ErrEmbeddingUnavailable) {
		t.Fatalf("expected ErrEmbeddingUnavailable on 503, got %v", err)
	}
	srv.Close()

	// Closed server -> connection error.
	if _, err := client.Embed(context.Background(), []string{"hello"}); !errors.Is(err, domain.ErrEmbeddingUnavailable) {
		t.Fatalf("expected ErrEmbeddingUnavailable on closed server, got %v", err)
	}
}

func TestClient_Embed_InvalidDimension(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]any{
				{"index": 0, "embedding": []float32{0.1, 0.2}},
			},
		})
	}))
	defer srv.Close()

	client := lmstudio.NewClient(srv.URL, "", srv.Client())
	if _, err := client.Embed(context.Background(), []string{"hello"}); !errors.Is(err, domain.ErrInvalidEmbeddingDimension) {
		t.Fatalf("expected ErrInvalidEmbeddingDimension, got %v", err)
	}
}
