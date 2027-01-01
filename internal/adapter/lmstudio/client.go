// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

// Package lmstudio implements an OpenAI-compatible embedding client targeting local LM Studio.
package lmstudio

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gpfister/hs-coach-cli/internal/domain"
)

const (
	// DefaultBaseURL is the local LM Studio OpenAI-compatible API base URL.
	DefaultBaseURL = "http://localhost:1234/v1"
	// DefaultModel is the local embedding model used for 768-dimensional vectors.
	DefaultModel = "text-embedding-embeddinggemma-300m"
	// modelCheckTimeout bounds startup availability probes against LM Studio.
	modelCheckTimeout = 2 * time.Second
	// maxErrorBodyBytes caps HTTP error body reads from LM Studio to avoid unbounded allocation.
	maxErrorBodyBytes = 512
)

// Client calls LM Studio /v1/embeddings to generate 768-dimensional float32 vectors.
type Client struct {
	mu         sync.RWMutex
	baseURL    string
	model      string
	httpClient *http.Client
}

// NewClient constructs an LM Studio embedding client with explicit defaults.
func NewClient(baseURL, model string, httpClient *http.Client) *Client {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 10 * time.Second}
	}
	return &Client{
		baseURL:    normalizeBaseURL(baseURL),
		model:      normalizeModel(model),
		httpClient: httpClient,
	}
}

func normalizeBaseURL(baseURL string) string {
	trimmed := strings.TrimSpace(baseURL)
	if trimmed == "" {
		return DefaultBaseURL
	}
	return strings.TrimRight(trimmed, "/")
}

func normalizeModel(model string) string {
	trimmed := strings.TrimSpace(model)
	if trimmed == "" {
		return DefaultModel
	}
	return trimmed
}

// SetBaseURL updates the OpenAI-compatible base URL, falling back to DefaultBaseURL if empty.
func (c *Client) SetBaseURL(baseURL string) {
	normalized := normalizeBaseURL(baseURL)
	c.mu.Lock()
	c.baseURL = normalized
	c.mu.Unlock()
}

// BaseURL returns the configured OpenAI-compatible base URL.
func (c *Client) BaseURL() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.baseURL
}

// SetModel updates the embedding model name, falling back to DefaultModel if empty.
func (c *Client) SetModel(model string) {
	normalized := normalizeModel(model)
	c.mu.Lock()
	c.model = normalized
	c.mu.Unlock()
}

// Model returns the configured embedding model name.
func (c *Client) Model() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.model
}

type embeddingRequest struct {
	Model string   `json:"model"`
	Input []string `json:"input"`
}

type embeddingResponse struct {
	Data []struct {
		Index     int       `json:"index"`
		Embedding []float32 `json:"embedding"`
	} `json:"data"`
}

// Embed requests 768-dimensional embeddings for each input text.
func (c *Client) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	if len(texts) == 0 {
		return nil, nil
	}

	reqBody, err := json.Marshal(embeddingRequest{
		Model: c.Model(),
		Input: texts,
	})
	if err != nil {
		return nil, fmt.Errorf("marshal embedding request: %w", err)
	}

	endpoint := c.BaseURL() + "/embeddings"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(reqBody))
	if err != nil {
		return nil, fmt.Errorf("%w: build request: %v", domain.ErrEmbeddingUnavailable, err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", domain.ErrEmbeddingUnavailable, err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		if detail := extractErrorDetail(resp.Body); detail != "" {
			return nil, fmt.Errorf("%w: status %d: %s", domain.ErrEmbeddingUnavailable, resp.StatusCode, detail)
		}
		return nil, fmt.Errorf("%w: status %d", domain.ErrEmbeddingUnavailable, resp.StatusCode)
	}

	var parsed embeddingResponse
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("%w: decode response: %v", domain.ErrEmbeddingUnavailable, err)
	}
	if len(parsed.Data) != len(texts) {
		return nil, fmt.Errorf("%w: expected %d embeddings, got %d", domain.ErrEmbeddingUnavailable, len(texts), len(parsed.Data))
	}

	out := make([][]float32, len(texts))
	for i, item := range parsed.Data {
		idx := item.Index
		if idx < 0 || idx >= len(texts) {
			idx = i
		}
		if len(item.Embedding) != domain.EmbeddingDimensions {
			return nil, fmt.Errorf("%w: got %d", domain.ErrInvalidEmbeddingDimension, len(item.Embedding))
		}
		out[idx] = item.Embedding
	}
	return out, nil
}

type modelsResponse struct {
	Data []struct {
		ID string `json:"id"`
	} `json:"data"`
}

// CheckModelAvailability queries GET <baseURL>/models with a 2-second timeout and
// verifies that the configured embedding model is listed in data[].id.
func (c *Client) CheckModelAvailability(ctx context.Context) error {
	checkCtx, cancel := context.WithTimeout(ctx, modelCheckTimeout)
	defer cancel()

	endpoint := c.BaseURL() + "/models"
	req, err := http.NewRequestWithContext(checkCtx, http.MethodGet, endpoint, nil)
	if err != nil {
		return fmt.Errorf("%w: build models request: %v", domain.ErrEmbeddingUnavailable, err)
	}
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("%w: query %s: %v", domain.ErrEmbeddingUnavailable, endpoint, err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		if detail := extractErrorDetail(resp.Body); detail != "" {
			return fmt.Errorf("%w: %s returned status %d: %s", domain.ErrEmbeddingUnavailable, endpoint, resp.StatusCode, detail)
		}
		return fmt.Errorf("%w: %s returned status %d", domain.ErrEmbeddingUnavailable, endpoint, resp.StatusCode)
	}

	var parsed modelsResponse
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return fmt.Errorf("%w: decode %s response: %v", domain.ErrEmbeddingUnavailable, endpoint, err)
	}

	model := c.Model()
	for _, item := range parsed.Data {
		if item.ID == model {
			return nil
		}
	}

	return fmt.Errorf("%w: model %q not found at %s", domain.ErrEmbeddingUnavailable, model, endpoint)
}

type errorEnvelope struct {
	Error json.RawMessage `json:"error"`
}

type openAIErrorObject struct {
	Message string `json:"message"`
}

// extractErrorDetail reads up to maxErrorBodyBytes from r and extracts a concise error message
// from LM Studio ({"error": "..."}) or OpenAI ({"error": {"message": "..."}}) JSON payloads,
// falling back to normalized plain text for non-JSON responses.
func extractErrorDetail(r io.Reader) string {
	if r == nil {
		return ""
	}
	raw, err := io.ReadAll(io.LimitReader(r, maxErrorBodyBytes))
	if err != nil {
		return ""
	}
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" {
		return ""
	}

	var env errorEnvelope
	if json.Unmarshal([]byte(trimmed), &env) == nil && len(env.Error) > 0 {
		var msg string
		if json.Unmarshal(env.Error, &msg) == nil {
			if clean := strings.TrimSpace(msg); clean != "" {
				return clean
			}
		}
		var obj openAIErrorObject
		if json.Unmarshal(env.Error, &obj) == nil {
			if clean := strings.TrimSpace(obj.Message); clean != "" {
				return clean
			}
		}
	}

	return strings.Join(strings.Fields(trimmed), " ")
}
