// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

// Package logwatcher tails and parses Hearthstone log files into domain GameEvents.
package logwatcher

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/gpfister/hs-coach-cli/internal/domain"
)

// Watcher polls a Hearthstone log directory and emits parsed GameEvents.
type Watcher struct {
	pollInterval time.Duration
}

// NewWatcher constructs a Hearthstone log Watcher.
func NewWatcher(pollInterval time.Duration) *Watcher {
	if pollInterval <= 0 {
		pollInterval = 500 * time.Millisecond
	}
	return &Watcher{pollInterval: pollInterval}
}

// Watch monitors logDir for Power.log updates until ctx is cancelled.
func (w *Watcher) Watch(ctx context.Context, logDir string) (<-chan domain.GameEvent, <-chan error) {
	eventsCh := make(chan domain.GameEvent, 32)
	errCh := make(chan error, 1)

	go func() {
		defer close(eventsCh)
		defer close(errCh)

		var activeLogFile string
		var offset int64
		initialAttachPending := true
		waitingNotified := false
		state := newParserState()

		ticker := time.NewTicker(w.pollInterval)
		defer ticker.Stop()

		for {
			if ctx.Err() != nil {
				return
			}

			resolved, err := resolveActiveLogFile(logDir)
			if err != nil {
				sendError(ctx, errCh, err)
				return
			}

			if resolved == "" {
				activeLogFile = ""
				offset = 0
				initialAttachPending = false
				if !waitingNotified {
					waitingNotified = true
					emitStatus(ctx, eventsCh, fmt.Sprintf("Waiting for Hearthstone logs at %s", logDir))
				}
			} else {
				if resolved != activeLogFile {
					activeLogFile = resolved
					offset = 0
					if initialAttachPending {
						if initInfo, initErr := os.Stat(activeLogFile); initErr == nil {
							offset = initInfo.Size()
						}
						initialAttachPending = false
					}
					waitingNotified = false
					state.resetForSession()
					emitStatus(ctx, eventsCh, fmt.Sprintf("Connected to Hearthstone log %s", activeLogFile))
				}

				info, statErr := os.Stat(activeLogFile)
				if statErr != nil {
					if os.IsNotExist(statErr) {
						activeLogFile = ""
						offset = 0
					} else {
						sendError(ctx, errCh, fmt.Errorf("stat %s: %w", activeLogFile, statErr))
						return
					}
				} else {
					if info.Size() < offset {
						offset = 0
					}
					newOffset, readErr := w.readNewLines(ctx, activeLogFile, offset, &state, eventsCh)
					if readErr != nil {
						sendError(ctx, errCh, readErr)
						return
					}
					offset = newOffset
				}
			}

			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()

	return eventsCh, errCh
}

type logCandidate struct {
	path    string
	dirName string
	modTime time.Time
}

func resolveActiveLogFile(logDir string) (string, error) {
	entries, err := os.ReadDir(logDir)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", fmt.Errorf("read log directory %s: %w", logDir, err)
	}

	var candidates []logCandidate
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), "Hearthstone_") {
			continue
		}
		candidatePath := filepath.Join(logDir, entry.Name(), "Power.log")
		info, statErr := os.Stat(candidatePath)
		if statErr != nil || info.IsDir() {
			continue
		}
		candidates = append(candidates, logCandidate{
			path:    candidatePath,
			dirName: entry.Name(),
			modTime: info.ModTime(),
		})
	}

	if len(candidates) > 0 {
		sort.Slice(candidates, func(i, j int) bool {
			if !candidates[i].modTime.Equal(candidates[j].modTime) {
				return candidates[i].modTime.After(candidates[j].modTime)
			}
			return candidates[i].dirName > candidates[j].dirName
		})
		return candidates[0].path, nil
	}

	directPath := filepath.Join(logDir, "Power.log")
	if info, statErr := os.Stat(directPath); statErr == nil && !info.IsDir() {
		return directPath, nil
	}

	return "", nil
}

func (w *Watcher) readNewLines(
	ctx context.Context,
	logFile string,
	offset int64,
	state *parserState,
	eventsCh chan<- domain.GameEvent,
) (int64, error) {
	f, err := os.Open(logFile)
	if err != nil {
		return offset, fmt.Errorf("open %s: %w", logFile, err)
	}
	defer func() { _ = f.Close() }()

	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return offset, fmt.Errorf("seek %s: %w", logFile, err)
	}

	reader := bufio.NewReader(f)
	for {
		line, err := reader.ReadString('\n')
		if err == io.EOF && !strings.HasSuffix(line, "\n") {
			// Incomplete line at EOF; wait for the trailing newline on a future poll tick.
			break
		}
		if len(line) > 0 {
			offset += int64(len(line))
			if ev, ok := state.parseLine(line); ok {
				select {
				case eventsCh <- ev:
				case <-ctx.Done():
					return offset, nil
				}
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return offset, fmt.Errorf("read %s: %w", logFile, err)
		}
	}
	return offset, nil
}

func emitStatus(ctx context.Context, out chan<- domain.GameEvent, msg string) {
	select {
	case out <- domain.GameEvent{
		Type:      domain.EventStatus,
		Message:   msg,
		Timestamp: time.Now().UTC(),
	}:
	case <-ctx.Done():
	}
}

func sendError(ctx context.Context, errCh chan<- error, err error) {
	select {
	case errCh <- err:
	case <-ctx.Done():
	}
}
