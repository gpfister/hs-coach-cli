// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

package usecase

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/gpfister/hs-coach-cli/internal/domain"
)

// ClassifyOTK classifies lethal / One-Turn-Kill patterns observed in a turn or match.
func ClassifyOTK(destroysHero bool, infiniteDamage bool, turnDamageInstances []int) domain.OTKType {
	if destroysHero {
		return domain.OTKTypeDestroyHero
	}
	if infiniteDamage {
		return domain.OTKTypeInfiniteDmg
	}
	total := 0
	for _, dmg := range turnDamageInstances {
		if dmg > 20 {
			return domain.OTKTypeSingleSrcGt20
		}
		if dmg > 0 {
			total += dmg
		}
	}
	if total > 25 {
		return domain.OTKTypeMultiSrcGt25
	}
	return domain.OTKTypeNone
}

// CanonicalDeckID computes a deterministic SHA-256 hex digest for a deck's sorted card list
// (or its deckstring if the card map is empty).
func CanonicalDeckID(cards map[string]int, deckstring string) string {
	if len(cards) > 0 {
		keys := make([]string, 0, len(cards))
		for k, count := range cards {
			if k != "" && count > 0 {
				keys = append(keys, k)
			}
		}
		if len(keys) > 0 {
			sort.Strings(keys)
			var b strings.Builder
			for _, k := range keys {
				fmt.Fprintf(&b, "%s:%d;", k, cards[k])
			}
			sum := sha256.Sum256([]byte(b.String()))
			return hex.EncodeToString(sum[:])
		}
	}

	trimmed := strings.TrimSpace(deckstring)
	if trimmed == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(trimmed))
	return hex.EncodeToString(sum[:])
}

// FilterNaturalOpponentDeck extracts only natural opponent deck cards
// (CREATOR/CREATOR_DBID unset or 0, and ZONE=DECK).
func FilterNaturalOpponentDeck(observed []domain.ObservedCard) map[string]int {
	deck := make(map[string]int)
	for _, c := range observed {
		if c.CardID == "" {
			continue
		}
		if !strings.EqualFold(strings.TrimSpace(c.Zone), "DECK") {
			continue
		}
		creator := strings.TrimSpace(c.Creator)
		if (creator != "" && creator != "0") || c.CreatorDBID != 0 {
			continue
		}
		deck[c.CardID]++
	}
	return deck
}

// DeterministicGameID computes a deterministic SHA-256 game_id from match startup attributes.
func DeterministicGameID(startTS time.Time, friendlyAccountHiLo, opponentBattletag, firstTurnSeed string) string {
	raw := fmt.Sprintf("%s|%s|%s|%s",
		startTS.UTC().Format(time.RFC3339Nano),
		strings.TrimSpace(friendlyAccountHiLo),
		strings.TrimSpace(opponentBattletag),
		strings.TrimSpace(firstTurnSeed),
	)
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
