// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

package logwatcher

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gpfister/hs-coach-cli/internal/domain"
)

var (
	reFormat          = regexp.MustCompile(`FormatType=(\w+)`)
	reGameType        = regexp.MustCompile(`GameType=(\w+)`)
	rePack            = regexp.MustCompile(`PackCode=([A-Za-z0-9_-]+)`)
	reTurn            = regexp.MustCompile(`Turn=(\d+)`)
	reCard            = regexp.MustCompile(`(?:CardID|cardId)=([A-Za-z0-9_]+)`)
	reName            = regexp.MustCompile(`CardName="([^"]+)"`)
	reEntityName      = regexp.MustCompile(`entityName=([^\]]+?)(?:\s+id=|\])`)
	rePlayer          = regexp.MustCompile(`(?:Player|player)=([A-Za-z0-9_#-]+)`)
	reReplay          = regexp.MustCompile(`ReplayID=([A-Za-z0-9_-]+)`)
	reTagTurn         = regexp.MustCompile(`TAG_CHANGE\s+Entity=GameEntity\s+tag=TURN\s+value=(\d+)`)
	reTagGameComplete = regexp.MustCompile(`TAG_CHANGE\s+Entity=GameEntity\s+tag=STATE\s+value=COMPLETE\b`)
	reBlockPlay       = regexp.MustCompile(`BLOCK_START\s+BlockType=PLAY\b`)
	reTagZoneHand     = regexp.MustCompile(`TAG_CHANGE\s+.*tag=ZONE\s+value=HAND\b`)
	reZone            = regexp.MustCompile(`(?:Zone|ZONE|tag=ZONE\s+value)=([A-Za-z0-9_]+)`)
	reCreator         = regexp.MustCompile(`(?:Creator|CREATOR)=([A-Za-z0-9_#-]+)`)
	reCreatorDBID     = regexp.MustCompile(`(?:CreatorDBID|CREATOR_DBID)=(\d+)`)
	reManaAvailable   = regexp.MustCompile(`ManaAvailable=(\d+)`)
	reManaSpent       = regexp.MustCompile(`ManaSpent=(\d+)`)
	reDamageDealt     = regexp.MustCompile(`DamageDealt=(\d+)`)
	rePatch           = regexp.MustCompile(`(?:Patch|HearthstonePatch)=([0-9]+(?:\.[0-9]+)+)`)
	reOpponent        = regexp.MustCompile(`Opponent=([A-Za-z0-9_#-]+)`)
	reResult          = regexp.MustCompile(`Result=([A-Za-z0-9_]+)`)
)

type parserState struct {
	activeFormat   domain.Format
	activeGameType string
	activePack     string
	activeReplay   string
	activeTurn     int
	replaySeq      uint64
}

func newParserState() parserState {
	return parserState{
		activeFormat: domain.FormatStandard,
		activePack:   domain.DefaultLatestPackCode,
	}
}

func (s *parserState) resetForSession() {
	s.activeFormat = domain.FormatStandard
	s.activeGameType = ""
	s.activePack = domain.DefaultLatestPackCode
	s.activeReplay = ""
	s.activeTurn = 0
}

func (s *parserState) nextReplayID(seedLine string) string {
	s.replaySeq++
	raw := fmt.Sprintf("%s|%s|%d|%s", s.activeFormat, s.activePack, s.replaySeq, strings.TrimSpace(seedLine))
	sum := sha256.Sum256([]byte(raw))
	return "live-" + hex.EncodeToString(sum[:12])
}

func (s *parserState) ensureReplayID(seedLine string) {
	if s.activeReplay == "" {
		s.activeReplay = s.nextReplayID(seedLine)
	}
}

func (s *parserState) parseLine(line string) (domain.GameEvent, bool) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return domain.GameEvent{}, false
	}

	if isRealPowerLogLine(trimmed) {
		if strings.Contains(trimmed, "GameState.DebugPrintGame()") {
			s.applyGameMetadata(trimmed)
			return domain.GameEvent{}, false
		}
		if strings.Contains(trimmed, "GameState.DebugPrintPower()") {
			return s.parseGameStatePowerLine(trimmed)
		}
		return domain.GameEvent{}, false
	}

	ev, ok := parseSyntheticLine(trimmed, s.activeFormat, s.activePack, s.activeReplay)
	if ok {
		s.activeFormat = ev.Format
		if ev.PackCode != "" {
			s.activePack = ev.PackCode
		}
		if ev.ReplayID != "" {
			s.activeReplay = ev.ReplayID
		}
		if ev.Turn > 0 {
			s.activeTurn = ev.Turn
		}
	}
	return ev, ok
}

func (s *parserState) applyGameMetadata(trimmed string) {
	if m := reFormat.FindStringSubmatch(trimmed); len(m) == 2 {
		if parsed := parseFormat(m[1]); parsed != domain.FormatUnknown {
			s.activeFormat = parsed
		}
	}
	if m := reGameType.FindStringSubmatch(trimmed); len(m) == 2 {
		s.activeGameType = strings.ToUpper(strings.TrimSpace(m[1]))
	}
	if s.activeGameType == "GT_CASUAL" && s.activeFormat != domain.FormatWild {
		s.activeFormat = domain.FormatCasual
	} else if s.activeGameType == "GT_ARENA" {
		s.activeFormat = domain.FormatArena
	}
	if m := rePack.FindStringSubmatch(trimmed); len(m) == 2 {
		s.activePack = m[1]
	}
}

func (s *parserState) parseGameStatePowerLine(trimmed string) (domain.GameEvent, bool) {
	cardID, cardName, player := extractEntityFields(trimmed)

	switch {
	case strings.Contains(trimmed, "CREATE_GAME"):
		s.activeTurn = 0
		s.activeGameType = ""
		s.activeFormat = domain.FormatStandard
		if m := reFormat.FindStringSubmatch(trimmed); len(m) == 2 {
			if parsed := parseFormat(m[1]); parsed != domain.FormatUnknown {
				s.activeFormat = parsed
			}
		}
		if m := rePack.FindStringSubmatch(trimmed); len(m) == 2 {
			s.activePack = m[1]
		}
		if m := reReplay.FindStringSubmatch(trimmed); len(m) == 2 {
			s.activeReplay = m[1]
		} else {
			s.activeReplay = s.nextReplayID(trimmed)
		}
		return s.buildEvent(domain.EventGameStart, trimmed, 0, player, cardID, cardName), true

	case reTagTurn.MatchString(trimmed):
		if m := reTagTurn.FindStringSubmatch(trimmed); len(m) == 2 {
			if turn, err := strconv.Atoi(m[1]); err == nil {
				s.activeTurn = turn
			}
		}
		s.ensureReplayID(trimmed)
		return s.buildEvent(domain.EventTurnStart, trimmed, s.activeTurn, player, cardID, cardName), true

	case reTagGameComplete.MatchString(trimmed):
		s.ensureReplayID(trimmed)
		return s.buildEvent(domain.EventGameEnd, trimmed, s.activeTurn, player, cardID, cardName), true

	case reBlockPlay.MatchString(trimmed):
		s.ensureReplayID(trimmed)
		return s.buildEvent(domain.EventCardPlayed, trimmed, s.activeTurn, player, cardID, cardName), true

	case reTagZoneHand.MatchString(trimmed):
		s.ensureReplayID(trimmed)
		return s.buildEvent(domain.EventCardDrawn, trimmed, s.activeTurn, player, cardID, cardName), true

	default:
		return domain.GameEvent{}, false
	}
}

func (s *parserState) buildEvent(
	evType domain.GameEventType,
	message string,
	turn int,
	player string,
	cardID string,
	cardName string,
) domain.GameEvent {
	now := time.Now().UTC()
	ev := domain.GameEvent{
		ID:        fmt.Sprintf("ev-%d", now.UnixNano()),
		ReplayID:  s.activeReplay,
		Type:      evType,
		Format:    s.activeFormat,
		PackCode:  s.activePack,
		Turn:      turn,
		Player:    player,
		CardID:    cardID,
		CardName:  cardName,
		Message:   message,
		Timestamp: now,
	}
	applyTelemetryFields(message, &ev)
	return ev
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

	if isRealPowerLogLine(trimmed) {
		state := newParserState()
		if defaultFormat != "" {
			state.activeFormat = defaultFormat
		}
		if defaultPack != "" {
			state.activePack = defaultPack
		}
		state.activeReplay = defaultReplay
		return state.parseLine(trimmed)
	}

	return parseSyntheticLine(trimmed, defaultFormat, defaultPack, defaultReplay)
}

func parseSyntheticLine(
	trimmed string,
	defaultFormat domain.Format,
	defaultPack string,
	defaultReplay string,
) (domain.GameEvent, bool) {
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

	turn := 0
	if m := reTurn.FindStringSubmatch(trimmed); len(m) == 2 {
		turn, _ = strconv.Atoi(m[1])
	}

	cardID, cardName, player := extractEntityFields(trimmed)

	now := time.Now().UTC()
	ev := domain.GameEvent{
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
	}
	applyTelemetryFields(trimmed, &ev)
	return ev, true
}

func applyTelemetryFields(trimmed string, ev *domain.GameEvent) {
	if m := reZone.FindStringSubmatch(trimmed); len(m) == 2 {
		ev.Zone = strings.ToUpper(m[1])
	}
	if m := reCreator.FindStringSubmatch(trimmed); len(m) == 2 {
		ev.Creator = m[1]
	}
	if m := reCreatorDBID.FindStringSubmatch(trimmed); len(m) == 2 {
		ev.CreatorDBID, _ = strconv.Atoi(m[1])
	}
	if m := reManaAvailable.FindStringSubmatch(trimmed); len(m) == 2 {
		ev.ManaAvailable, _ = strconv.Atoi(m[1])
	}
	if m := reManaSpent.FindStringSubmatch(trimmed); len(m) == 2 {
		ev.ManaSpent, _ = strconv.Atoi(m[1])
	}
	if m := reDamageDealt.FindStringSubmatch(trimmed); len(m) == 2 {
		ev.DamageDealt, _ = strconv.Atoi(m[1])
	}
	if m := rePatch.FindStringSubmatch(trimmed); len(m) == 2 {
		ev.PatchVersion = m[1]
	}
	if m := reOpponent.FindStringSubmatch(trimmed); len(m) == 2 {
		ev.Opponent = m[1]
	}
	if m := reResult.FindStringSubmatch(trimmed); len(m) == 2 {
		ev.Result = strings.ToUpper(m[1])
	}
}

func extractEntityFields(trimmed string) (cardID string, cardName string, player string) {
	if m := reCard.FindStringSubmatch(trimmed); len(m) == 2 {
		cardID = m[1]
	}
	if m := reName.FindStringSubmatch(trimmed); len(m) == 2 {
		cardName = m[1]
	} else if m := reEntityName.FindStringSubmatch(trimmed); len(m) == 2 {
		cardName = strings.TrimSpace(m[1])
	}
	if m := rePlayer.FindStringSubmatch(trimmed); len(m) == 2 {
		player = m[1]
	}
	return cardID, cardName, player
}

func isRealPowerLogLine(line string) bool {
	return strings.Contains(line, "DebugPrintPower()") || strings.Contains(line, "DebugPrintGame()")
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
	case "TWIST", "FT_TWIST":
		return domain.FormatTwist
	case "ARENA", "FT_ARENA":
		return domain.FormatArena
	default:
		return domain.FormatUnknown
	}
}
