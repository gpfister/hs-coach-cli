// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

package lmstudio_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/gpfister/hs-coach-cli/internal/adapter/lmstudio"
	"github.com/gpfister/hs-coach-cli/internal/domain"
)

func TestClient_DefaultModel(t *testing.T) {
	if lmstudio.DefaultModel != "text-embedding-embeddinggemma-2" {
		t.Fatalf("expected DefaultModel to be %q, got %q", "text-embedding-embeddinggemma-2", lmstudio.DefaultModel)
	}

	var gotModel string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Model string `json:"model"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		gotModel = req.Model
		vec := make([]float32, domain.EmbeddingDimensions)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]any{
				{"index": 0, "embedding": vec},
			},
		})
	}))
	defer srv.Close()

	client := lmstudio.NewClient(srv.URL, "", srv.Client())
	if client.Model() != lmstudio.DefaultModel {
		t.Fatalf("expected client.Model() to be %q, got %q", lmstudio.DefaultModel, client.Model())
	}
	if _, err := client.Embed(context.Background(), []string{"hello"}); err != nil {
		t.Fatalf("Embed error: %v", err)
	}
	if gotModel != "text-embedding-embeddinggemma-2" {
		t.Fatalf("expected request model %q, got %q", "text-embedding-embeddinggemma-2", gotModel)
	}
}

func TestClient_SetBaseURL(t *testing.T) {
	client := lmstudio.NewClient("", "", nil)
	if client.BaseURL() != lmstudio.DefaultBaseURL {
		t.Fatalf("expected default baseURL %q, got %q", lmstudio.DefaultBaseURL, client.BaseURL())
	}

	var modelsHit bool
	var embedHit bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/models":
			modelsHit = true
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": []map[string]any{{"id": lmstudio.DefaultModel}},
			})
		case "/embeddings":
			embedHit = true
			vec := make([]float32, domain.EmbeddingDimensions)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": []map[string]any{{"index": 0, "embedding": vec}},
			})
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	client.SetBaseURL("  " + srv.URL + "///  ")
	if client.BaseURL() != srv.URL {
		t.Fatalf("expected normalized baseURL %q, got %q", srv.URL, client.BaseURL())
	}

	if err := client.CheckModelAvailability(context.Background()); err != nil {
		t.Fatalf("CheckModelAvailability error: %v", err)
	}
	if _, err := client.Embed(context.Background(), []string{"card"}); err != nil {
		t.Fatalf("Embed error: %v", err)
	}
	if !modelsHit || !embedHit {
		t.Fatalf("expected both /models and /embeddings to be hit on updated URL, got models=%v embed=%v", modelsHit, embedHit)
	}

	client.SetBaseURL("   ")
	if client.BaseURL() != lmstudio.DefaultBaseURL {
		t.Fatalf("expected fallback to DefaultBaseURL %q on whitespace input, got %q", lmstudio.DefaultBaseURL, client.BaseURL())
	}
}

func TestClient_SetModel(t *testing.T) {
	client := lmstudio.NewClient("", "", nil)
	if client.Model() != lmstudio.DefaultModel {
		t.Fatalf("expected default model %q, got %q", lmstudio.DefaultModel, client.Model())
	}

	var mu sync.Mutex
	var lastEmbedModel string
	var modelsHit bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/models":
			mu.Lock()
			modelsHit = true
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": []map[string]any{
					{"id": "custom-embed"},
					{"id": lmstudio.DefaultModel},
				},
			})
		case "/embeddings":
			var req struct {
				Model string `json:"model"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Fatalf("decode request: %v", err)
			}
			mu.Lock()
			lastEmbedModel = req.Model
			mu.Unlock()
			vec := make([]float32, domain.EmbeddingDimensions)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": []map[string]any{{"index": 0, "embedding": vec}},
			})
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	client.SetBaseURL(srv.URL)
	client.SetModel("  custom-embed  ")
	if client.Model() != "custom-embed" {
		t.Fatalf("expected normalized model %q, got %q", "custom-embed", client.Model())
	}

	if err := client.CheckModelAvailability(context.Background()); err != nil {
		t.Fatalf("CheckModelAvailability error: %v", err)
	}
	if _, err := client.Embed(context.Background(), []string{"card"}); err != nil {
		t.Fatalf("Embed error: %v", err)
	}

	mu.Lock()
	gotModelsHit := modelsHit
	gotEmbedModel := lastEmbedModel
	mu.Unlock()
	if !gotModelsHit {
		t.Fatalf("expected /models to be hit")
	}
	if gotEmbedModel != "custom-embed" {
		t.Fatalf("expected /embeddings model %q, got %q", "custom-embed", gotEmbedModel)
	}

	client.SetModel("   ")
	if client.Model() != lmstudio.DefaultModel {
		t.Fatalf("expected fallback to DefaultModel %q on whitespace input, got %q", lmstudio.DefaultModel, client.Model())
	}

	// Verify concurrent SetModel / Model / Embed / CheckModelAvailability safety under -race.
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			if idx%2 == 0 {
				client.SetModel("custom-embed")
			} else {
				client.SetModel("  " + lmstudio.DefaultModel + "  ")
			}
			_ = client.Model()
			_ = client.CheckModelAvailability(context.Background())
			_, _ = client.Embed(context.Background(), []string{"concurrent"})
		}(i)
	}
	wg.Wait()
}

func TestClient_CheckModelAvailability_Success(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/models" {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]any{
				{"id": "other-model"},
				{"id": "text-embedding-embeddinggemma-2"},
			},
		})
	}))
	defer srv.Close()

	client := lmstudio.NewClient(srv.URL, "", srv.Client())
	if err := client.CheckModelAvailability(context.Background()); err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
}

func TestClient_CheckModelAvailability_Errors(t *testing.T) {
	t.Run("missing model", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": []map[string]any{{"id": "some-other-model"}},
			})
		}))
		defer srv.Close()

		client := lmstudio.NewClient(srv.URL, "", srv.Client())
		if err := client.CheckModelAvailability(context.Background()); !errors.Is(err, domain.ErrEmbeddingUnavailable) {
			t.Fatalf("expected ErrEmbeddingUnavailable, got %v", err)
		}
	})

	t.Run("non-200 status", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}))
		defer srv.Close()

		client := lmstudio.NewClient(srv.URL, "", srv.Client())
		if err := client.CheckModelAvailability(context.Background()); !errors.Is(err, domain.ErrEmbeddingUnavailable) {
			t.Fatalf("expected ErrEmbeddingUnavailable, got %v", err)
		}
	})

	t.Run("malformed JSON", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte("{not-json"))
		}))
		defer srv.Close()

		client := lmstudio.NewClient(srv.URL, "", srv.Client())
		if err := client.CheckModelAvailability(context.Background()); !errors.Is(err, domain.ErrEmbeddingUnavailable) {
			t.Fatalf("expected ErrEmbeddingUnavailable, got %v", err)
		}
	})

	t.Run("unreachable server", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
		srv.Close()

		client := lmstudio.NewClient(srv.URL, "", srv.Client())
		if err := client.CheckModelAvailability(context.Background()); !errors.Is(err, domain.ErrEmbeddingUnavailable) {
			t.Fatalf("expected ErrEmbeddingUnavailable, got %v", err)
		}
	})

	t.Run("2-second timeout", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-r.Context().Done():
			case <-time.After(3 * time.Second):
			}
		}))
		defer srv.Close()

		client := lmstudio.NewClient(srv.URL, "", srv.Client())
		start := time.Now()
		err := client.CheckModelAvailability(context.Background())
		elapsed := time.Since(start)
		if !errors.Is(err, domain.ErrEmbeddingUnavailable) {
			t.Fatalf("expected ErrEmbeddingUnavailable on timeout, got %v", err)
		}
		if elapsed >= 2900*time.Millisecond {
			t.Fatalf("expected timeout around 2s, took %v", elapsed)
		}
	})
}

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
