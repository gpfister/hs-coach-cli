// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

// Package hearthstonejson implements an HTTP client for api.hearthstonejson.com.
package hearthstonejson

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/gpfister/hs-coach-cli/internal/domain"
)

// DefaultBaseURL is the public HearthstoneJSON API base URL.
const DefaultBaseURL = "https://api.hearthstonejson.com"

// Client fetches collectible card metadata from api.hearthstonejson.com.
type Client struct {
	baseURL    string
	httpClient *http.Client
}

// NewClient constructs a HearthstoneJSON API client with explicit timeout defaults.
func NewClient(baseURL string, httpClient *http.Client) *Client {
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 20 * time.Second}
	}
	return &Client{
		baseURL:    baseURL,
		httpClient: httpClient,
	}
}

// FetchCards retrieves the latest collectible English card metadata from HearthstoneJSON.
func (c *Client) FetchCards(ctx context.Context) ([]domain.Card, error) {
	endpoint := c.baseURL + "/v1/latest/enUS/cards.collectible.json"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("build hearthstonejson request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "hs-coach-cli")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request hearthstonejson: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("hearthstonejson returned status %d", resp.StatusCode)
	}

	var cards []domain.Card
	if err := json.NewDecoder(resp.Body).Decode(&cards); err != nil {
		return nil, fmt.Errorf("decode hearthstonejson response: %w", err)
	}
	return cards, nil
}
