// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gpfister/hs-coach-cli/internal/adapter/cli"
	"github.com/gpfister/hs-coach-cli/internal/adapter/lmstudio"
	"github.com/gpfister/hs-coach-cli/internal/domain"
	"github.com/gpfister/hs-coach-cli/internal/usecase"
)

type stubCardSyncClient struct{}

func (stubCardSyncClient) FetchCards(_ context.Context) ([]domain.Card, error) {
	return []domain.Card{{ID: "EX1_001", Name: "Lightwarden"}}, nil
}

type stubCardRepo struct{}

func (stubCardRepo) UpsertCards(_ context.Context, _ []domain.Card, _ time.Time) error {
	return nil
}
func (stubCardRepo) GetCard(_ context.Context, _ string) (domain.Card, error) {
	return domain.Card{}, nil
}
func (stubCardRepo) CountCards(_ context.Context) (int, error) { return 1, nil }
func (stubCardRepo) LastUpdated(_ context.Context) (time.Time, error) {
	return time.Now(), nil
}

type stubReplayRepo struct{}

func (stubReplayRepo) SaveReplay(_ context.Context, _ domain.GameReplay) error { return nil }
func (stubReplayRepo) GetReplay(_ context.Context, _ string) (domain.GameReplay, error) {
	return domain.GameReplay{}, nil
}
func (stubReplayRepo) ListReplays(_ context.Context) ([]domain.GameReplay, error) {
	return nil, nil
}

type stubLogWatcher struct{}

func (stubLogWatcher) Watch(_ context.Context, _ string) (<-chan domain.GameEvent, <-chan error) {
	eventsCh := make(chan domain.GameEvent)
	errCh := make(chan error)
	close(eventsCh)
	close(errCh)
	return eventsCh, errCh
}

func TestRootCmd_OpenAIAPIURLFlagHelpAndDefault(t *testing.T) {
	embedClient := lmstudio.NewClient("", "", nil)
	cmd := cli.NewRootCmd(cli.Dependencies{EmbedClient: embedClient})

	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{"--help"})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute(--help) error: %v", err)
	}

	helpText := out.String()
	if !strings.Contains(helpText, "--openai-api-url") {
		t.Fatalf("expected --openai-api-url in help output, got:\n%s", helpText)
	}
	if !strings.Contains(helpText, lmstudio.DefaultBaseURL) {
		t.Fatalf("expected default %q in help output, got:\n%s", lmstudio.DefaultBaseURL, helpText)
	}
}

func TestRootCmd_OpenAIAPIURLOverrideAndOfflineCommands(t *testing.T) {
	var modelsRequests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/models" {
			modelsRequests.Add(1)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	embedClient := lmstudio.NewClient("", "", srv.Client())
	deps := cli.Dependencies{
		VersionUC:   usecase.NewVersionUseCase("1.0.0", "abc123", "Copyright", os.Executable),
		EmbedClient: embedClient,
	}

	for _, args := range [][]string{
		{"--openai-api-url", srv.URL + "/", "version"},
		{"--openai-api-url", srv.URL, "--help"},
	} {
		cmd := cli.NewRootCmd(deps)
		var out bytes.Buffer
		var errOut bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&errOut)
		cmd.SetArgs(args)

		if err := cmd.Execute(); err != nil {
			t.Fatalf("Execute(%v) error: %v", args, err)
		}
	}

	if got := modelsRequests.Load(); got != 0 {
		t.Fatalf("expected 0 /models requests for offline commands, got %d", got)
	}
	if embedClient.BaseURL() != srv.URL {
		t.Fatalf("expected EmbedClient BaseURL to be updated to %q, got %q", srv.URL, embedClient.BaseURL())
	}
}

func TestRootCmd_EmbeddingModelFlagHelpAndDefault(t *testing.T) {
	embedClient := lmstudio.NewClient("", "", nil)
	cmd := cli.NewRootCmd(cli.Dependencies{EmbedClient: embedClient})

	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{"--help"})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute(--help) error: %v", err)
	}

	helpText := out.String()
	if !strings.Contains(helpText, "--embedding-model") {
		t.Fatalf("expected --embedding-model in help output, got:\n%s", helpText)
	}
	if !strings.Contains(helpText, lmstudio.DefaultModel) {
		t.Fatalf("expected default %q in help output, got:\n%s", lmstudio.DefaultModel, helpText)
	}
}

func TestRootCmd_EmbeddingModelOverrideAndOfflineCommands(t *testing.T) {
	var modelsRequests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/models" {
			modelsRequests.Add(1)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	embedClient := lmstudio.NewClient("", "", srv.Client())
	deps := cli.Dependencies{
		VersionUC:   usecase.NewVersionUseCase("1.0.0", "abc123", "Copyright", os.Executable),
		EmbedClient: embedClient,
	}

	for _, args := range [][]string{
		{"--embedding-model", "  custom-model  ", "version"},
		{"--embedding-model", "custom-model", "--help"},
	} {
		cmd := cli.NewRootCmd(deps)
		var out bytes.Buffer
		var errOut bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&errOut)
		cmd.SetArgs(args)

		if err := cmd.Execute(); err != nil {
			t.Fatalf("Execute(%v) error: %v", args, err)
		}
	}

	if got := modelsRequests.Load(); got != 0 {
		t.Fatalf("expected 0 /models requests for offline commands, got %d", got)
	}
	if embedClient.Model() != "custom-model" {
		t.Fatalf("expected EmbedClient Model to be updated to %q, got %q", "custom-model", embedClient.Model())
	}
}

func TestUpdateCardsCmd_StartupModelCheck(t *testing.T) {
	t.Run("model present emits no warning", func(t *testing.T) {
		var modelsHits atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/models" {
				modelsHits.Add(1)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"data": []map[string]any{{"id": lmstudio.DefaultModel}},
				})
				return
			}
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}))
		defer srv.Close()

		embedClient := lmstudio.NewClient("", "", srv.Client())
		cmd := cli.NewRootCmd(cli.Dependencies{
			UpdateCardsUC: usecase.NewUpdateCardsUseCase(stubCardSyncClient{}, stubCardRepo{}, nil),
			EmbedClient:   embedClient,
		})

		var out, errOut bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&errOut)
		cmd.SetArgs([]string{"--openai-api-url", srv.URL, "update", "cards"})

		if err := cmd.Execute(); err != nil {
			t.Fatalf("Execute(update cards) error: %v", err)
		}
		if modelsHits.Load() != 1 {
			t.Fatalf("expected 1 /models request, got %d", modelsHits.Load())
		}
		if strings.Contains(errOut.String(), "Warning:") {
			t.Fatalf("expected no warning on stderr, got: %s", errOut.String())
		}
	})

	t.Run("missing model emits non-blocking warning", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/models" {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"data": []map[string]any{{"id": "other-model"}},
				})
			}
		}))
		defer srv.Close()

		embedClient := lmstudio.NewClient("", "", srv.Client())
		cmd := cli.NewRootCmd(cli.Dependencies{
			UpdateCardsUC: usecase.NewUpdateCardsUseCase(stubCardSyncClient{}, stubCardRepo{}, nil),
			EmbedClient:   embedClient,
		})

		var out, errOut bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&errOut)
		cmd.SetArgs([]string{"--openai-api-url", srv.URL, "update", "cards"})

		if err := cmd.Execute(); err != nil {
			t.Fatalf("expected update cards to continue on missing model, got error: %v", err)
		}
		if !strings.Contains(errOut.String(), lmstudio.DefaultModel) {
			t.Fatalf("expected warning mentioning %q on stderr, got: %s", lmstudio.DefaultModel, errOut.String())
		}
		if !strings.Contains(out.String(), "Successfully synchronized 1 collectible cards") {
			t.Fatalf("expected card sync to complete, got stdout: %s", out.String())
		}
	})

	t.Run("unreachable endpoint emits non-blocking warning", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
		srv.Close()

		embedClient := lmstudio.NewClient("", "", srv.Client())
		cmd := cli.NewRootCmd(cli.Dependencies{
			UpdateCardsUC: usecase.NewUpdateCardsUseCase(stubCardSyncClient{}, stubCardRepo{}, nil),
			EmbedClient:   embedClient,
		})

		var out, errOut bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&errOut)
		cmd.SetArgs([]string{"--openai-api-url", srv.URL, "update", "cards"})

		if err := cmd.Execute(); err != nil {
			t.Fatalf("expected update cards to continue when endpoint unreachable, got error: %v", err)
		}
		if !strings.Contains(errOut.String(), "Warning:") {
			t.Fatalf("expected warning on stderr, got: %s", errOut.String())
		}
	})

	t.Run("custom embedding model present emits no warning", func(t *testing.T) {
		var modelsHits atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/models" {
				modelsHits.Add(1)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"data": []map[string]any{{"id": "custom-model"}},
				})
				return
			}
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}))
		defer srv.Close()

		embedClient := lmstudio.NewClient("", "", srv.Client())
		cmd := cli.NewRootCmd(cli.Dependencies{
			UpdateCardsUC: usecase.NewUpdateCardsUseCase(stubCardSyncClient{}, stubCardRepo{}, nil),
			EmbedClient:   embedClient,
		})

		var out, errOut bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&errOut)
		cmd.SetArgs([]string{"--embedding-model", "custom-model", "--openai-api-url", srv.URL, "update", "cards"})

		if err := cmd.Execute(); err != nil {
			t.Fatalf("Execute(update cards) error: %v", err)
		}
		if modelsHits.Load() != 1 {
			t.Fatalf("expected 1 /models request, got %d", modelsHits.Load())
		}
		if strings.Contains(errOut.String(), "Warning:") {
			t.Fatalf("expected no warning on stderr, got: %s", errOut.String())
		}
	})

	t.Run("custom embedding model missing emits warning naming custom model", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/models" {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"data": []map[string]any{{"id": lmstudio.DefaultModel}},
				})
			}
		}))
		defer srv.Close()

		embedClient := lmstudio.NewClient("", "", srv.Client())
		cmd := cli.NewRootCmd(cli.Dependencies{
			UpdateCardsUC: usecase.NewUpdateCardsUseCase(stubCardSyncClient{}, stubCardRepo{}, nil),
			EmbedClient:   embedClient,
		})

		var out, errOut bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&errOut)
		cmd.SetArgs([]string{"--embedding-model", "custom-model", "--openai-api-url", srv.URL, "update", "cards"})

		if err := cmd.Execute(); err != nil {
			t.Fatalf("expected update cards to continue on missing custom model, got error: %v", err)
		}
		errStr := errOut.String()
		if !strings.Contains(errStr, "custom-model") {
			t.Fatalf("expected warning naming %q on stderr, got: %s", "custom-model", errStr)
		}
		if !strings.Contains(errStr, "--embedding-model") {
			t.Fatalf("expected warning mentioning --embedding-model on stderr, got: %s", errStr)
		}
	})
}

func TestMonitorCmd_StartupModelCheck(t *testing.T) {
	t.Run("model present emits no warning", func(t *testing.T) {
		var modelsHits atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/models" {
				modelsHits.Add(1)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"data": []map[string]any{{"id": lmstudio.DefaultModel}},
				})
			}
		}))
		defer srv.Close()

		embedClient := lmstudio.NewClient("", "", srv.Client())
		cmd := cli.NewRootCmd(cli.Dependencies{
			MonitorUC:   usecase.NewMonitorUseCase(stubLogWatcher{}, stubReplayRepo{}),
			EmbedClient: embedClient,
		})

		var out, errOut bytes.Buffer
		cmd.SetIn(strings.NewReader(""))
		cmd.SetOut(&out)
		cmd.SetErr(&errOut)
		cmd.SetArgs([]string{"--openai-api-url", srv.URL, "monitor", "--log-dir", t.TempDir()})

		if err := cmd.Execute(); err != nil {
			t.Fatalf("Execute(monitor) error: %v", err)
		}
		if modelsHits.Load() != 1 {
			t.Fatalf("expected 1 /models request, got %d", modelsHits.Load())
		}
		if strings.Contains(errOut.String(), "Warning:") {
			t.Fatalf("expected no warning on stderr, got: %s", errOut.String())
		}
	})

	t.Run("unreachable endpoint emits non-blocking warning", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
		srv.Close()

		embedClient := lmstudio.NewClient("", "", srv.Client())
		cmd := cli.NewRootCmd(cli.Dependencies{
			MonitorUC:   usecase.NewMonitorUseCase(stubLogWatcher{}, stubReplayRepo{}),
			EmbedClient: embedClient,
		})

		var out, errOut bytes.Buffer
		cmd.SetIn(strings.NewReader(""))
		cmd.SetOut(&out)
		cmd.SetErr(&errOut)
		cmd.SetArgs([]string{"--openai-api-url", srv.URL, "monitor", "--log-dir", t.TempDir()})

		if err := cmd.Execute(); err != nil {
			t.Fatalf("expected monitor to continue when endpoint unreachable, got error: %v", err)
		}
		if !strings.Contains(errOut.String(), "Warning:") {
			t.Fatalf("expected warning on stderr, got: %s", errOut.String())
		}
	})
}
