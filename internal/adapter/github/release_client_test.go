// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

package github_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gpfister/hs-coach-cli/internal/adapter/github"
	"github.com/gpfister/hs-coach-cli/internal/domain"
)

func TestParseChecksums(t *testing.T) {
	input := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855  hscli-darwin-arm64\n" +
		"deadbeef  *hscli-windows-amd64.exe\n"

	parsed, err := github.ParseChecksums(strings.NewReader(input))
	if err != nil {
		t.Fatalf("ParseChecksums error: %v", err)
	}
	if parsed["hscli-darwin-arm64"] == "" || parsed["hscli-windows-amd64.exe"] != "deadbeef" {
		t.Fatalf("unexpected parsed checksums: %+v", parsed)
	}
}

func TestReleaseClient_LatestRelease_AndNotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/gpfister/hs-coach-cli/releases/latest":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"tag_name": "v1.0.0",
				"name": "v1.0.0",
				"assets": [
					{"name": "hscli-darwin-arm64", "browser_download_url": "https://example.com/bin", "size": 100},
					{"name": "checksums.txt", "browser_download_url": "https://example.com/checksums.txt", "size": 50}
				]
			}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := github.NewReleaseClient(srv.URL, "gpfister/hs-coach-cli", srv.Client())
	rel, err := client.LatestRelease(context.Background())
	if err != nil {
		t.Fatalf("LatestRelease error: %v", err)
	}
	if rel.TagName != "v1.0.0" || rel.ChecksumsURL != "https://example.com/checksums.txt" {
		t.Fatalf("unexpected release: %+v", rel)
	}

	missingClient := github.NewReleaseClient(srv.URL, "gpfister/missing", srv.Client())
	_, err = missingClient.LatestRelease(context.Background())
	if !errors.Is(err, domain.ErrNoReleaseFound) {
		t.Fatalf("expected ErrNoReleaseFound, got %v", err)
	}
}
