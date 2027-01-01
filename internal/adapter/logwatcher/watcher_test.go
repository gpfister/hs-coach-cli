// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

package logwatcher_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gpfister/hs-coach-cli/internal/adapter/logwatcher"
	"github.com/gpfister/hs-coach-cli/internal/domain"
)

func TestParseLogLine(t *testing.T) {
	ev, ok := logwatcher.ParseLogLine(
		`D 12:00:01 CREATE_GAME ReplayID=r1 FormatType=FT_STANDARD PackCode=LATEST`,
		domain.FormatUnknown,
		"",
		"",
	)
	if !ok {
		t.Fatal("expected CREATE_GAME line to parse")
	}
	if ev.Type != domain.EventGameStart || ev.Format != domain.FormatStandard || ev.PackCode != "LATEST" || ev.ReplayID != "r1" {
		t.Fatalf("unexpected parsed event: %+v", ev)
	}

	wildEv, ok := logwatcher.ParseLogLine(
		`D 12:00:02 CARD_PLAYED ReplayID=r2 FormatType=FT_WILD PackCode=LATEST Turn=3 CardID=CS2_029 CardName="Fireball"`,
		domain.FormatStandard,
		"LATEST",
		"",
	)
	if !ok {
		t.Fatal("expected CARD_PLAYED line to parse")
	}
	if wildEv.Format != domain.FormatWild || wildEv.Turn != 3 || wildEv.CardName != "Fireball" {
		t.Fatalf("unexpected wild event: %+v", wildEv)
	}
}

func TestWatcherSessionDiscovery(t *testing.T) {
	logDir := t.TempDir()
	oldDir := filepath.Join(logDir, "Hearthstone_2027_01_01_10_00_00")
	newDir := filepath.Join(logDir, "Hearthstone_2027_01_01_13_08_24")
	if err := os.MkdirAll(oldDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(newDir, 0o755); err != nil {
		t.Fatal(err)
	}

	oldLog := filepath.Join(oldDir, "Power.log")
	newLog := filepath.Join(newDir, "Power.log")
	if err := os.WriteFile(oldLog, []byte("D 10:00:00.0000000 GameState.DebugPrintPower() - CREATE_GAME ReplayID=old-game\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(newLog, []byte("D 13:08:24.0000000 GameState.DebugPrintPower() - CREATE_GAME ReplayID=new-game\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	now := time.Now()
	_ = os.Chtimes(oldLog, now.Add(-2*time.Hour), now.Add(-2*time.Hour))
	_ = os.Chtimes(newLog, now.Add(-1*time.Minute), now.Add(-1*time.Minute))

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	watcher := logwatcher.NewWatcher(20 * time.Millisecond)
	eventsCh, errCh := watcher.Watch(ctx, logDir)

	var connectedMsg string
	for connectedMsg == "" {
		select {
		case err := <-errCh:
			if err != nil {
				t.Fatalf("unexpected watcher error: %v", err)
			}
		case ev, ok := <-eventsCh:
			if !ok {
				t.Fatal("eventsCh closed before receiving connected status")
			}
			if ev.Type == domain.EventStatus && strings.Contains(ev.Message, "Connected to Hearthstone log") {
				connectedMsg = ev.Message
			}
		case <-ctx.Done():
			t.Fatalf("timed out waiting for session discovery status")
		}
	}

	if !strings.Contains(connectedMsg, "Hearthstone_2027_01_01_13_08_24") {
		t.Fatalf("expected connection to newer session, got status: %q", connectedMsg)
	}

	// Append a new event after initial attach and verify it is emitted from the newer session.
	f, err := os.OpenFile(newLog, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("D 13:08:25.0000000 GameState.DebugPrintPower() - CREATE_GAME ReplayID=new-game-live\n"); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()

	var gameStart domain.GameEvent
	for gameStart.Type == "" {
		select {
		case err := <-errCh:
			if err != nil {
				t.Fatalf("unexpected watcher error: %v", err)
			}
		case ev, ok := <-eventsCh:
			if !ok {
				t.Fatal("eventsCh closed before receiving game start")
			}
			if ev.Type == domain.EventGameStart {
				gameStart = ev
			}
		case <-ctx.Done():
			t.Fatalf("timed out waiting for session discovery event")
		}
	}

	if gameStart.ReplayID != "new-game-live" {
		t.Fatalf("expected event from newer session, got ReplayID=%q", gameStart.ReplayID)
	}
}

func TestWatcherDirectPowerLogFallback(t *testing.T) {
	logDir := t.TempDir()
	directLog := filepath.Join(logDir, "Power.log")
	if err := os.WriteFile(directLog, []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	watcher := logwatcher.NewWatcher(20 * time.Millisecond)
	eventsCh, errCh := watcher.Watch(ctx, logDir)

	for {
		select {
		case err := <-errCh:
			if err != nil {
				t.Fatalf("unexpected watcher error: %v", err)
			}
		case ev, ok := <-eventsCh:
			if !ok {
				t.Fatal("eventsCh closed")
			}
			if ev.Type == domain.EventStatus && strings.Contains(ev.Message, "Connected to Hearthstone log") {
				goto appendDirect
			}
		case <-ctx.Done():
			t.Fatal("timed out waiting for direct Power.log connection")
		}
	}

appendDirect:
	f, err := os.OpenFile(directLog, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("D 12:00:01 CREATE_GAME ReplayID=direct-1 FormatType=FT_STANDARD\n"); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()

	for {
		select {
		case err := <-errCh:
			if err != nil {
				t.Fatalf("unexpected watcher error: %v", err)
			}
		case ev, ok := <-eventsCh:
			if !ok {
				t.Fatal("eventsCh closed")
			}
			if ev.Type == domain.EventGameStart {
				if ev.ReplayID != "direct-1" {
					t.Fatalf("expected ReplayID=direct-1, got %q", ev.ReplayID)
				}
				return
			}
		case <-ctx.Done():
			t.Fatal("timed out waiting for direct Power.log event")
		}
	}
}

func TestWatcherIgnoresEmptyHearthstoneDir(t *testing.T) {
	logDir := t.TempDir()
	emptyDir := filepath.Join(logDir, "Hearthstone_2027_01_01_12_00_00")
	if err := os.MkdirAll(emptyDir, 0o755); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	watcher := logwatcher.NewWatcher(20 * time.Millisecond)
	eventsCh, errCh := watcher.Watch(ctx, logDir)

	// Wait for the waiting status first.
	waitingSeen := false
	for !waitingSeen {
		select {
		case err := <-errCh:
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		case ev := <-eventsCh:
			if ev.Type == domain.EventStatus && strings.Contains(ev.Message, "Waiting for Hearthstone logs") {
				waitingSeen = true
			}
		case <-ctx.Done():
			t.Fatal("timed out waiting for initial waiting status")
		}
	}

	// Now create Power.log inside the previously empty directory.
	logPath := filepath.Join(emptyDir, "Power.log")
	if err := os.WriteFile(logPath, []byte("D 12:00:05.0000000 GameState.DebugPrintPower() - CREATE_GAME ReplayID=delayed-1\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	for {
		select {
		case err := <-errCh:
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		case ev := <-eventsCh:
			if ev.Type == domain.EventGameStart && ev.ReplayID == "delayed-1" {
				return
			}
		case <-ctx.Done():
			t.Fatal("timed out waiting for delayed Power.log event")
		}
	}
}

func TestWatcherLiveRestartSwitching(t *testing.T) {
	logDir := t.TempDir()
	dir1 := filepath.Join(logDir, "Hearthstone_2027_01_01_10_00_00")
	if err := os.MkdirAll(dir1, 0o755); err != nil {
		t.Fatal(err)
	}
	log1 := filepath.Join(dir1, "Power.log")
	if err := os.WriteFile(log1, []byte("D 10:00:00.0000000 GameState.DebugPrintPower() - CREATE_GAME ReplayID=session-1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-10 * time.Minute)
	_ = os.Chtimes(log1, past, past)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	watcher := logwatcher.NewWatcher(20 * time.Millisecond)
	eventsCh, errCh := watcher.Watch(ctx, logDir)

	// Wait for first session connection, then append session-1 event.
	for {
		select {
		case err := <-errCh:
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		case ev := <-eventsCh:
			if ev.Type == domain.EventStatus && strings.Contains(ev.Message, "Connected to Hearthstone log") {
				f, openErr := os.OpenFile(log1, os.O_APPEND|os.O_WRONLY, 0o644)
				if openErr != nil {
					t.Fatal(openErr)
				}
				if _, wErr := f.WriteString("D 10:00:01.0000000 GameState.DebugPrintPower() - CREATE_GAME ReplayID=session-1\n"); wErr != nil {
					t.Fatal(wErr)
				}
				_ = f.Close()
			}
			if ev.Type == domain.EventGameStart && ev.ReplayID == "session-1" {
				goto createSecondSession
			}
		case <-ctx.Done():
			t.Fatal("timed out waiting for first session")
		}
	}

createSecondSession:
	dir2 := filepath.Join(logDir, "Hearthstone_2027_01_01_14_00_00")
	if err := os.MkdirAll(dir2, 0o755); err != nil {
		t.Fatal(err)
	}
	log2 := filepath.Join(dir2, "Power.log")
	if err := os.WriteFile(log2, []byte("D 14:00:00.0000000 GameState.DebugPrintPower() - CREATE_GAME ReplayID=session-2\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var switchedStatus bool
	for {
		select {
		case err := <-errCh:
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		case ev := <-eventsCh:
			if ev.Type == domain.EventStatus && strings.Contains(ev.Message, "Hearthstone_2027_01_01_14_00_00") {
				switchedStatus = true
			}
			if ev.Type == domain.EventGameStart && ev.ReplayID == "session-2" {
				if !switchedStatus {
					t.Fatal("expected status event for new session before game start")
				}
				return
			}
		case <-ctx.Done():
			t.Fatal("timed out waiting for second session")
		}
	}
}

func TestWatcherDeduplicatesPowerTaskList(t *testing.T) {
	logDir := t.TempDir()
	sessionDir := filepath.Join(logDir, "Hearthstone_2027_01_01_13_00_00")
	if err := os.MkdirAll(sessionDir, 0o755); err != nil {
		t.Fatal(err)
	}

	lines := strings.Join([]string{
		`D 13:00:01.0000000 GameState.DebugPrintPower() - CREATE_GAME`,
		`D 13:00:01.0001000 PowerTaskList.DebugPrintPower() -     CREATE_GAME`,
		`D 13:00:02.0000000 GameState.DebugPrintPower() -     TAG_CHANGE Entity=GameEntity tag=STATE value=COMPLETE`,
		`D 13:00:02.0001000 PowerTaskList.DebugPrintPower() -     TAG_CHANGE Entity=GameEntity tag=STATE value=COMPLETE`,
	}, "\n") + "\n"

	logPath := filepath.Join(sessionDir, "Power.log")
	if err := os.WriteFile(logPath, []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	watcher := logwatcher.NewWatcher(20 * time.Millisecond)
	eventsCh, errCh := watcher.Watch(ctx, logDir)

	for {
		select {
		case err := <-errCh:
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		case ev := <-eventsCh:
			if ev.Type == domain.EventStatus && strings.Contains(ev.Message, "Connected to Hearthstone log") {
				goto appendPowerTaskList
			}
		case <-ctx.Done():
			t.Fatal("timed out waiting for connection")
		}
	}

appendPowerTaskList:
	if err := os.WriteFile(logPath, []byte(lines), 0o644); err != nil {
		t.Fatal(err)
	}

	var gameStarts, gameEnds int
	for gameEnds == 0 {
		select {
		case err := <-errCh:
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		case ev := <-eventsCh:
			switch ev.Type {
			case domain.EventGameStart:
				gameStarts++
			case domain.EventGameEnd:
				gameEnds++
			}
		case <-ctx.Done():
			t.Fatal("timed out waiting for events")
		}
	}

	// Drain briefly to ensure no duplicate arrives.
	time.Sleep(50 * time.Millisecond)
	for {
		select {
		case ev := <-eventsCh:
			switch ev.Type {
			case domain.EventGameStart:
				gameStarts++
			case domain.EventGameEnd:
				gameEnds++
			}
		default:
			if gameStarts != 1 || gameEnds != 1 {
				t.Fatalf("expected 1 start and 1 end, got starts=%d ends=%d", gameStarts, gameEnds)
			}
			return
		}
	}
}

func TestWatcherRealPowerLogLifecycle(t *testing.T) {
	logDir := t.TempDir()
	sessionDir := filepath.Join(logDir, "Hearthstone_2027_01_01_13_08_24")
	if err := os.MkdirAll(sessionDir, 0o755); err != nil {
		t.Fatal(err)
	}

	lines := strings.Join([]string{
		`D 13:08:24.1000000 GameState.DebugPrintPower() - CREATE_GAME`,
		`D 13:08:24.1005000 GameState.DebugPrintGame() - GameType=GT_RANKED`,
		`D 13:08:24.1006000 GameState.DebugPrintGame() - FormatType=FT_STANDARD`,
		`D 13:08:25.0000000 GameState.DebugPrintPower() -     TAG_CHANGE Entity=GameEntity tag=TURN value=1`,
		`D 13:08:26.0000000 GameState.DebugPrintPower() -     TAG_CHANGE Entity=[entityName=Frostbolt id=10 zone=DECK zonePos=0 cardId=CS2_024 player=1] tag=ZONE value=HAND`,
		`D 13:08:27.0000000 GameState.DebugPrintPower() - BLOCK_START BlockType=PLAY Entity=[entityName=Fireball id=12 zone=HAND zonePos=2 cardId=CS2_029 player=1] EffectCardId=System.Collections.Generic.List` + "`1[System.String]`",
		`D 13:08:28.0000000 GameState.DebugPrintPower() -     TAG_CHANGE Entity=GameEntity tag=STATE value=COMPLETE`,
	}, "\n") + "\n"

	logPath := filepath.Join(sessionDir, "Power.log")
	if err := os.WriteFile(logPath, []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	watcher := logwatcher.NewWatcher(20 * time.Millisecond)
	eventsCh, errCh := watcher.Watch(ctx, logDir)

	for {
		select {
		case err := <-errCh:
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		case ev := <-eventsCh:
			if ev.Type == domain.EventStatus && strings.Contains(ev.Message, "Connected to Hearthstone log") {
				goto appendRealPowerLog
			}
		case <-ctx.Done():
			t.Fatal("timed out waiting for connection")
		}
	}

appendRealPowerLog:
	if err := os.WriteFile(logPath, []byte(lines), 0o644); err != nil {
		t.Fatal(err)
	}

	var gameEvents []domain.GameEvent
	for len(gameEvents) < 5 {
		select {
		case err := <-errCh:
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		case ev := <-eventsCh:
			if ev.Type == domain.EventStatus {
				continue
			}
			gameEvents = append(gameEvents, ev)
		case <-ctx.Done():
			t.Fatalf("timed out waiting for lifecycle events; got %d", len(gameEvents))
		}
	}

	expectedTypes := []domain.GameEventType{
		domain.EventGameStart,
		domain.EventTurnStart,
		domain.EventCardDrawn,
		domain.EventCardPlayed,
		domain.EventGameEnd,
	}
	replayID := gameEvents[0].ReplayID
	if replayID == "" {
		t.Fatal("expected generated ReplayID on EventGameStart")
	}

	for i, wantType := range expectedTypes {
		ev := gameEvents[i]
		if ev.Type != wantType {
			t.Fatalf("event[%d]: expected %s, got %s", i, wantType, ev.Type)
		}
		if ev.ReplayID != replayID {
			t.Fatalf("event[%d]: expected consistent ReplayID %q, got %q", i, replayID, ev.ReplayID)
		}
		if ev.Format != domain.FormatStandard {
			t.Fatalf("event[%d]: expected FormatStandard, got %s", i, ev.Format)
		}
	}

	if gameEvents[1].Turn != 1 {
		t.Fatalf("expected Turn=1 on EventTurnStart, got %d", gameEvents[1].Turn)
	}
	if gameEvents[2].CardID != "CS2_024" || gameEvents[2].CardName != "Frostbolt" || gameEvents[2].Turn != 1 {
		t.Fatalf("unexpected EventCardDrawn: %+v", gameEvents[2])
	}
	if gameEvents[3].CardID != "CS2_029" || gameEvents[3].CardName != "Fireball" || gameEvents[3].Turn != 1 {
		t.Fatalf("unexpected EventCardPlayed: %+v", gameEvents[3])
	}
}

func TestWatcherFormatAndGameTypeExclusion(t *testing.T) {
	logDir := t.TempDir()
	sessionDir := filepath.Join(logDir, "Hearthstone_2027_01_01_15_00_00")
	if err := os.MkdirAll(sessionDir, 0o755); err != nil {
		t.Fatal(err)
	}

	lines := strings.Join([]string{
		`D 15:00:00.0000000 GameState.DebugPrintPower() - CREATE_GAME`,
		`D 15:00:00.1000000 GameState.DebugPrintGame() - FormatType=FT_WILD`,
		`D 15:00:01.0000000 GameState.DebugPrintPower() -     TAG_CHANGE Entity=GameEntity tag=TURN value=1`,
		`D 15:01:00.0000000 GameState.DebugPrintPower() - CREATE_GAME`,
		`D 15:01:00.1000000 GameState.DebugPrintGame() - GameType=GT_CASUAL`,
		`D 15:01:00.2000000 GameState.DebugPrintGame() - FormatType=FT_STANDARD`,
		`D 15:01:01.0000000 GameState.DebugPrintPower() -     TAG_CHANGE Entity=GameEntity tag=TURN value=1`,
	}, "\n") + "\n"

	logPath := filepath.Join(sessionDir, "Power.log")
	if err := os.WriteFile(logPath, []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	watcher := logwatcher.NewWatcher(20 * time.Millisecond)
	eventsCh, errCh := watcher.Watch(ctx, logDir)

	for {
		select {
		case err := <-errCh:
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		case ev := <-eventsCh:
			if ev.Type == domain.EventStatus && strings.Contains(ev.Message, "Connected to Hearthstone log") {
				goto appendFormatTest
			}
		case <-ctx.Done():
			t.Fatal("timed out waiting for connection")
		}
	}

appendFormatTest:
	if err := os.WriteFile(logPath, []byte(lines), 0o644); err != nil {
		t.Fatal(err)
	}

	var turns []domain.GameEvent
	for len(turns) < 2 {
		select {
		case err := <-errCh:
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		case ev := <-eventsCh:
			if ev.Type == domain.EventTurnStart {
				turns = append(turns, ev)
			}
		case <-ctx.Done():
			t.Fatalf("timed out waiting for turn events; got %d", len(turns))
		}
	}

	if turns[0].Format != domain.FormatWild {
		t.Fatalf("expected first game turn to have FormatWild, got %s", turns[0].Format)
	}
	if turns[1].Format != domain.FormatCasual {
		t.Fatalf("expected second game turn (GT_CASUAL) to have FormatCasual, got %s", turns[1].Format)
	}
}

func TestWatcherPartialLineEOF(t *testing.T) {
	logDir := t.TempDir()
	logPath := filepath.Join(logDir, "Power.log")
	if err := os.WriteFile(logPath, []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	watcher := logwatcher.NewWatcher(20 * time.Millisecond)
	eventsCh, errCh := watcher.Watch(ctx, logDir)

	// Wait for connected status, then write partial line.
	for {
		select {
		case err := <-errCh:
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		case ev := <-eventsCh:
			if ev.Type == domain.EventStatus && strings.Contains(ev.Message, "Connected to Hearthstone log") {
				if err := os.WriteFile(logPath, []byte("D 12:00:00.0000000 GameState.DebugPrintPower() - CREATE_"), 0o644); err != nil {
					t.Fatal(err)
				}
				goto appendRest
			}
			if ev.Type == domain.EventGameStart {
				t.Fatal("partial line should not have been parsed before newline")
			}
		case <-ctx.Done():
			t.Fatal("timed out waiting for connection status")
		}
	}

appendRest:
	time.Sleep(40 * time.Millisecond)
	f, err := os.OpenFile(logPath, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("GAME ReplayID=partial-1\n"); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()

	for {
		select {
		case err := <-errCh:
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		case ev := <-eventsCh:
			if ev.Type == domain.EventGameStart {
				if ev.ReplayID != "partial-1" {
					t.Fatalf("expected ReplayID=partial-1, got %q", ev.ReplayID)
				}
				return
			}
		case <-ctx.Done():
			t.Fatal("timed out waiting for completed partial line event")
		}
	}
}

func TestParseLogLine_AllFormatsAndTelemetry(t *testing.T) {
	evTwist, ok := logwatcher.ParseLogLine(
		`CREATE_GAME FormatType=FT_TWIST ReplayID=tw-1 Opponent=Bob#1234 Patch=31.4`,
		domain.FormatStandard, "", "",
	)
	if !ok || evTwist.Format != domain.FormatTwist || evTwist.Opponent != "Bob#1234" || evTwist.PatchVersion != "31.4" {
		t.Fatalf("unexpected Twist event: ok=%v ev=%+v", ok, evTwist)
	}

	evArena, ok := logwatcher.ParseLogLine(
		`CARD_PLAYED FormatType=FT_ARENA Turn=4 CardID=CS2_029 ZONE=DECK CREATOR_DBID=0 ManaAvailable=4 ManaSpent=4 DamageDealt=6`,
		domain.FormatStandard, "", "ar-1",
	)
	if !ok || evArena.Format != domain.FormatArena || evArena.Zone != "DECK" || evArena.ManaAvailable != 4 || evArena.DamageDealt != 6 {
		t.Fatalf("unexpected Arena telemetry event: ok=%v ev=%+v", ok, evArena)
	}
}

func TestWatcherInitialAttachSkipsHistoricalGames(t *testing.T) {
	logDir := t.TempDir()
	sessionDir := filepath.Join(logDir, "Hearthstone_2027_01_01_09_00_00")
	if err := os.MkdirAll(sessionDir, 0o755); err != nil {
		t.Fatal(err)
	}

	historical := strings.Join([]string{
		`D 09:00:00.0000000 GameState.DebugPrintPower() - CREATE_GAME ReplayID=old-hist-1`,
		`D 09:05:00.0000000 GameState.DebugPrintPower() -     TAG_CHANGE Entity=GameEntity tag=STATE value=COMPLETE`,
		`D 09:10:00.0000000 GameState.DebugPrintPower() - CREATE_GAME ReplayID=old-hist-2`,
		`D 09:15:00.0000000 GameState.DebugPrintPower() -     TAG_CHANGE Entity=GameEntity tag=STATE value=COMPLETE`,
	}, "\n") + "\n"
	logPath := filepath.Join(sessionDir, "Power.log")
	if err := os.WriteFile(logPath, []byte(historical), 0o644); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	watcher := logwatcher.NewWatcher(20 * time.Millisecond)
	eventsCh, errCh := watcher.Watch(ctx, logDir)

	// Wait for initial attach status.
	for {
		select {
		case err := <-errCh:
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		case ev := <-eventsCh:
			if ev.Type == domain.EventStatus && strings.Contains(ev.Message, "Connected to Hearthstone log") {
				goto verifyNoHistorical
			}
			if ev.Type != domain.EventStatus {
				t.Fatalf("expected zero historical game events on initial attach, got %+v", ev)
			}
		case <-ctx.Done():
			t.Fatal("timed out waiting for initial attach")
		}
	}

verifyNoHistorical:
	time.Sleep(60 * time.Millisecond)
	for {
		select {
		case ev := <-eventsCh:
			if ev.Type != domain.EventStatus {
				t.Fatalf("expected zero historical game events after initial attach, got %+v", ev)
			}
		default:
			goto appendLive
		}
	}

appendLive:
	f, err := os.OpenFile(logPath, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("D 12:00:00.0000000 GameState.DebugPrintPower() - CREATE_GAME ReplayID=live-after-attach\n"); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()

	for {
		select {
		case err := <-errCh:
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		case ev := <-eventsCh:
			if ev.Type == domain.EventGameStart {
				if ev.ReplayID != "live-after-attach" {
					t.Fatalf("expected ReplayID=live-after-attach, got %q", ev.ReplayID)
				}
				return
			}
		case <-ctx.Done():
			t.Fatal("timed out waiting for newly appended game event")
		}
	}
}

func TestWatcherNewSessionFolderReadsFromOffsetZero(t *testing.T) {
	logDir := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	watcher := logwatcher.NewWatcher(20 * time.Millisecond)
	eventsCh, errCh := watcher.Watch(ctx, logDir)

	// Wait for initial empty poll.
	for {
		select {
		case err := <-errCh:
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		case ev := <-eventsCh:
			if ev.Type == domain.EventStatus && strings.Contains(ev.Message, "Waiting for Hearthstone logs") {
				goto createNewSession
			}
		case <-ctx.Done():
			t.Fatal("timed out waiting for initial waiting status")
		}
	}

createNewSession:
	newSession := filepath.Join(logDir, "Hearthstone_2027_01_01_16_00_00")
	if err := os.MkdirAll(newSession, 0o755); err != nil {
		t.Fatal(err)
	}
	lines := strings.Join([]string{
		`D 16:00:00.0000000 GameState.DebugPrintPower() - CREATE_GAME ReplayID=new-folder-game`,
		`D 16:00:01.0000000 GameState.DebugPrintPower() -     TAG_CHANGE Entity=GameEntity tag=STATE value=COMPLETE`,
	}, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(newSession, "Power.log"), []byte(lines), 0o644); err != nil {
		t.Fatal(err)
	}

	var sawStart, sawEnd bool
	for !sawStart || !sawEnd {
		select {
		case err := <-errCh:
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		case ev := <-eventsCh:
			if ev.Type == domain.EventGameStart && ev.ReplayID == "new-folder-game" {
				sawStart = true
			}
			if ev.Type == domain.EventGameEnd && ev.ReplayID == "new-folder-game" {
				sawEnd = true
			}
		case <-ctx.Done():
			t.Fatalf("timed out waiting for events from new session folder (sawStart=%v sawEnd=%v)", sawStart, sawEnd)
		}
	}
}

func TestWatcherTruncationResetsOffset(t *testing.T) {
	logDir := t.TempDir()
	logPath := filepath.Join(logDir, "Power.log")
	initial := strings.Repeat("D 10:00:00.0000000 GameState.DebugPrintPower() - NOISE\n", 10)
	if err := os.WriteFile(logPath, []byte(initial), 0o644); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	watcher := logwatcher.NewWatcher(20 * time.Millisecond)
	eventsCh, errCh := watcher.Watch(ctx, logDir)

	for {
		select {
		case err := <-errCh:
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		case ev := <-eventsCh:
			if ev.Type == domain.EventStatus && strings.Contains(ev.Message, "Connected to Hearthstone log") {
				goto truncateFile
			}
		case <-ctx.Done():
			t.Fatal("timed out waiting for connection")
		}
	}

truncateFile:
	// Truncate to smaller size than initial offset.
	if err := os.WriteFile(logPath, []byte("D 11:00:00.0000000 GameState.DebugPrintPower() - CREATE_GAME ReplayID=after-trunc\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	for {
		select {
		case err := <-errCh:
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		case ev := <-eventsCh:
			if ev.Type == domain.EventGameStart && ev.ReplayID == "after-trunc" {
				return
			}
		case <-ctx.Done():
			t.Fatal("timed out waiting for event after truncation")
		}
	}
}
