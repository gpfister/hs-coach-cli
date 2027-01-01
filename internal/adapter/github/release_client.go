// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

// Package github implements GitHub Releases API querying, checksum parsing, and binary replacement.
package github

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gpfister/hs-coach-cli/internal/domain"
)

// DefaultAPIBaseURL is the GitHub REST API base URL.
const DefaultAPIBaseURL = "https://api.github.com"

// DefaultRepoSlug is the repository slug for hs-coach-cli releases.
const DefaultRepoSlug = "gpfister/hs-coach-cli"

// ReleaseClient queries GitHub Releases and downloads assets and checksums.
type ReleaseClient struct {
	baseURL    string
	repoSlug   string
	httpClient *http.Client
}

// NewReleaseClient constructs a GitHub ReleaseClient with explicit timeouts.
func NewReleaseClient(baseURL, repoSlug string, httpClient *http.Client) *ReleaseClient {
	if baseURL == "" {
		baseURL = DefaultAPIBaseURL
	}
	if repoSlug == "" {
		repoSlug = DefaultRepoSlug
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 30 * time.Second}
	}
	return &ReleaseClient{
		baseURL:    strings.TrimRight(baseURL, "/"),
		repoSlug:   repoSlug,
		httpClient: httpClient,
	}
}

// LatestRelease fetches the latest published GitHub release for the configured repository.
func (c *ReleaseClient) LatestRelease(ctx context.Context) (domain.ReleaseInfo, error) {
	endpoint := fmt.Sprintf("%s/repos/%s/releases/latest", c.baseURL, c.repoSlug)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return domain.ReleaseInfo{}, fmt.Errorf("build github release request: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "hs-coach-cli")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return domain.ReleaseInfo{}, fmt.Errorf("query github release: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusNotFound {
		return domain.ReleaseInfo{}, domain.ErrNoReleaseFound
	}
	if resp.StatusCode != http.StatusOK {
		return domain.ReleaseInfo{}, fmt.Errorf("github releases API returned status %d", resp.StatusCode)
	}

	var rel domain.ReleaseInfo
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return domain.ReleaseInfo{}, fmt.Errorf("decode github release: %w", err)
	}
	for _, asset := range rel.Assets {
		if asset.Name == "checksums.txt" {
			rel.ChecksumsURL = asset.DownloadURL
			break
		}
	}
	return rel, nil
}

// DownloadAsset downloads a release asset to dstPath.
func (c *ReleaseClient) DownloadAsset(ctx context.Context, url, dstPath string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("build asset download request: %w", err)
	}
	req.Header.Set("User-Agent", "hs-coach-cli")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("download asset: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("asset download returned status %d", resp.StatusCode)
	}

	out, err := os.OpenFile(dstPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return fmt.Errorf("create asset file: %w", err)
	}
	defer func() { _ = out.Close() }()

	if _, err := io.Copy(out, resp.Body); err != nil {
		return fmt.Errorf("write asset file: %w", err)
	}
	return nil
}

// DownloadChecksums fetches and parses a sha256sum-formatted checksums.txt file.
func (c *ReleaseClient) DownloadChecksums(ctx context.Context, url string) (map[string]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("build checksums request: %w", err)
	}
	req.Header.Set("User-Agent", "hs-coach-cli")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("download checksums: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("checksums download returned status %d", resp.StatusCode)
	}

	return ParseChecksums(resp.Body)
}

// ParseChecksums parses sha256sum output lines ("<sha256>  <filename>") into a filename->hash map.
func ParseChecksums(r io.Reader) (map[string]string, error) {
	result := make(map[string]string)
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		hash := strings.ToLower(fields[0])
		name := strings.TrimPrefix(fields[1], "*")
		result[name] = hash
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("scan checksums: %w", err)
	}
	return result, nil
}
