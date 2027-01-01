// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

package cli_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/gpfister/hs-coach-cli/internal/adapter/cli"
	"github.com/gpfister/hs-coach-cli/internal/domain"
	"github.com/gpfister/hs-coach-cli/internal/usecase"
)

type recordingWatcher struct {
	capturedDir string
}

func (w *recordingWatcher) Watch(_ context.Context, logDir string) (<-chan domain.GameEvent, <-chan error) {
	w.capturedDir = logDir
	evCh := make(chan domain.GameEvent)
	errCh := make(chan error)
	close(evCh)
	close(errCh)
	return evCh, errCh
}

func TestMonitorCmd_HelpShowsHearthstoneLogPathAndHidesLogDir(t *testing.T) {
	cmd := cli.NewRootCmd(cli.Dependencies{})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{"monitor", "--help"})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute(monitor --help) error: %v", err)
	}

	helpText := out.String()
	if !strings.Contains(helpText, "--hearthstone-log-path") {
		t.Fatalf("expected --hearthstone-log-path in monitor --help, got:\n%s", helpText)
	}
	if strings.Contains(helpText, "--log-dir") {
		t.Fatalf("expected --log-dir to be hidden in monitor --help, got:\n%s", helpText)
	}
}

func TestMonitorCmd_FlagPrecedenceAndBackwardCompat(t *testing.T) {
	cases := []struct {
		name       string
		args       []string
		defaultDir string
		wantDir    string
	}{
		{
			name:       "default log dir",
			args:       []string{"monitor"},
			defaultDir: "/default/hs/logs",
			wantDir:    "/default/hs/logs",
		},
		{
			name:       "hearthstone-log-path flag",
			args:       []string{"monitor", "--hearthstone-log-path", "/custom/hs/logs"},
			defaultDir: "/default/hs/logs",
			wantDir:    "/custom/hs/logs",
		},
		{
			name:       "legacy log-dir alias",
			args:       []string{"monitor", "--log-dir", "/legacy/hs/logs"},
			defaultDir: "/default/hs/logs",
			wantDir:    "/legacy/hs/logs",
		},
		{
			name:       "hearthstone-log-path takes precedence over log-dir",
			args:       []string{"monitor", "--log-dir", "/legacy/hs/logs", "--hearthstone-log-path", "/preferred/hs/logs"},
			defaultDir: "/default/hs/logs",
			wantDir:    "/preferred/hs/logs",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := &recordingWatcher{}
			deps := cli.Dependencies{
				MonitorUC:     usecase.NewMonitorUseCase(w, stubReplayRepo{}),
				DefaultLogDir: tc.defaultDir,
			}
			cmd := cli.NewRootCmd(deps)
			var out bytes.Buffer
			var errOut bytes.Buffer
			cmd.SetOut(&out)
			cmd.SetErr(&errOut)
			cmd.SetIn(strings.NewReader(""))
			cmd.SetArgs(tc.args)

			if err := cmd.Execute(); err != nil {
				t.Fatalf("Execute(%v) error: %v", tc.args, err)
			}
			if w.capturedDir != tc.wantDir {
				t.Fatalf("expected Watch logDir=%q, got %q", tc.wantDir, w.capturedDir)
			}
		})
	}
}
