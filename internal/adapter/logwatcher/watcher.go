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
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gpfister/hs-coach-cli/internal/domain"
)

var (
	reFormat = regexp.MustCompile(`FormatType=(\w+)`)
	rePack   = regexp.MustCompile(`PackCode=([A-Za-z0-9_-]+)`)
	reTurn   = regexp.MustCompile(`Turn=(\d+)`)
	reCard   = regexp.MustCompile(`CardID=([A-Za-z0-9_]+)`)
	reName   = regexp.MustCompile(`CardName="([^"]+)"`)
	rePlayer = regexp.MustCompile(`Player=([A-Za-z0-9_#-]+)`)
	reReplay = regexp.MustCompile(`ReplayID=([A-Za-z0-9_-]+)`)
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

		logFile := filepath.Join(logDir, "Power.log")
		var offset int64
		waitingNotified := false
		activeFormat := domain.FormatStandard
		activePack := domain.DefaultLatestPackCode
		activeReplay := ""

		ticker := time.NewTicker(w.pollInterval)
		defer ticker.Stop()

		for {
			if ctx.Err() != nil {
				return
			}

			info, err := os.Stat(logFile)
			if err != nil {
				if os.IsNotExist(err) {
					if !waitingNotified {
						waitingNotified = true
						emitStatus(ctx, eventsCh, fmt.Sprintf("Waiting for Hearthstone logs at %s", logFile))
					}
				} else {
					errCh <- fmt.Errorf("stat %s: %w", logFile, err)
					return
				}
			} else {
				if waitingNotified {
					waitingNotified = false
					emitStatus(ctx, eventsCh, fmt.Sprintf("Connected to Hearthstone log %s", logFile))
				}
				if info.Size() < offset {
					offset = 0
				}
				newOffset, err := w.readNewLines(ctx, logFile, offset, &activeFormat, &activePack, &activeReplay, eventsCh)
				if err != nil {
					errCh <- err
					return
				}
				offset = newOffset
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

func (w *Watcher) readNewLines(
	ctx context.Context,
	logFile string,
	offset int64,
	activeFormat *domain.Format,
	activePack *string,
	activeReplay *string,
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
		if len(line) > 0 {
			offset += int64(len(line))
			if ev, ok := ParseLogLine(line, *activeFormat, *activePack, *activeReplay); ok {
				*activeFormat = ev.Format
				if ev.PackCode != "" {
					*activePack = ev.PackCode
				}
				if ev.ReplayID != "" {
					*activeReplay = ev.ReplayID
				}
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

// ParseLogLine parses a single Hearthstone Power.log line into a GameEvent.
func ParseLogLine(
	line string,
	defaultFormat domain.Format,
	defaultPack string,
	defaultReplay string,
) (domain.GameEvent, bool) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return domain.GameEvent{}, false
	}

	evType, ok := detectEventType(trimmed)
	if !ok {
		return domain.GameEvent{}, false
	}

	format := defaultFormat
	if m := reFormat.FindStringSubmatch(trimmed); len(m) == 2 {
		format = parseFormat(m[1])
	}

	pack := defaultPack
	if m := rePack.FindStringSubmatch(trimmed); len(m) == 2 {
		pack = m[1]
	}

	replayID := defaultReplay
	if m := reReplay.FindStringSubmatch(trimmed); len(m) == 2 {
		replayID = m[1]
	}
	if replayID == "" {
		replayID = "standard-live"
	}

	turn := 0
	if m := reTurn.FindStringSubmatch(trimmed); len(m) == 2 {
		turn, _ = strconv.Atoi(m[1])
	}

	cardID := ""
	if m := reCard.FindStringSubmatch(trimmed); len(m) == 2 {
		cardID = m[1]
	}

	cardName := ""
	if m := reName.FindStringSubmatch(trimmed); len(m) == 2 {
		cardName = m[1]
	}

	player := ""
	if m := rePlayer.FindStringSubmatch(trimmed); len(m) == 2 {
		player = m[1]
	}

	now := time.Now().UTC()
	return domain.GameEvent{
		ID:        fmt.Sprintf("ev-%d", now.UnixNano()),
		ReplayID:  replayID,
		Type:      evType,
		Format:    format,
		PackCode:  pack,
		Turn:      turn,
		Player:    player,
		CardID:    cardID,
		CardName:  cardName,
		Message:   trimmed,
		Timestamp: now,
	}, true
}

func detectEventType(line string) (domain.GameEventType, bool) {
	switch {
	case strings.Contains(line, "CREATE_GAME"):
		return domain.EventGameStart, true
	case strings.Contains(line, "TURN_START"):
		return domain.EventTurnStart, true
	case strings.Contains(line, "CARD_DRAWN"):
		return domain.EventCardDrawn, true
	case strings.Contains(line, "CARD_PLAYED"):
		return domain.EventCardPlayed, true
	case strings.Contains(line, "DECK_UPDATED"):
		return domain.EventDeckUpdated, true
	case strings.Contains(line, "GAME_END"):
		return domain.EventGameEnd, true
	default:
		return "", false
	}
}

func parseFormat(raw string) domain.Format {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "STANDARD", "FT_STANDARD":
		return domain.FormatStandard
	case "WILD", "FT_WILD":
		return domain.FormatWild
	case "CASUAL", "FT_CASUAL":
		return domain.FormatCasual
	default:
		return domain.FormatUnknown
	}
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
