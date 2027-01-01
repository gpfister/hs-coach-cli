// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

package usecase_test

import (
	"testing"
	"time"

	"github.com/gpfister/hs-coach-cli/internal/domain"
	"github.com/gpfister/hs-coach-cli/internal/usecase"
)

func TestClassifyOTK(t *testing.T) {
	tests := []struct {
		name     string
		destroy  bool
		infinite bool
		dmgs     []int
		want     domain.OTKType
	}{
		{name: "destroy hero", destroy: true, dmgs: []int{30}, want: domain.OTKTypeDestroyHero},
		{name: "infinite dmg", infinite: true, dmgs: []int{5}, want: domain.OTKTypeInfiniteDmg},
		{name: "single source > 20", dmgs: []int{4, 21}, want: domain.OTKTypeSingleSrcGt20},
		{name: "multi source > 25", dmgs: []int{10, 10, 6}, want: domain.OTKTypeMultiSrcGt25},
		{name: "normal lethal <= 25", dmgs: []int{12, 13}, want: domain.OTKTypeNone},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := usecase.ClassifyOTK(tc.destroy, tc.infinite, tc.dmgs); got != tc.want {
				t.Fatalf("ClassifyOTK = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestCanonicalDeckID_And_FilterNaturalOpponentDeck(t *testing.T) {
	observed := []domain.ObservedCard{
		{CardID: "CS2_029", Zone: "DECK"},
		{CardID: "EX1_277", Zone: "DECK", Creator: "0", CreatorDBID: 0},
		{CardID: "CREATED_1", Zone: "DECK", Creator: "Discover", CreatorDBID: 123},
		{CardID: "HAND_ONLY", Zone: "HAND"},
	}
	filtered := usecase.FilterNaturalOpponentDeck(observed)
	if len(filtered) != 2 || filtered["CS2_029"] != 1 || filtered["EX1_277"] != 1 {
		t.Fatalf("unexpected filtered deck: %+v", filtered)
	}

	id1 := usecase.CanonicalDeckID(map[string]int{"A": 2, "B": 1}, "")
	id2 := usecase.CanonicalDeckID(map[string]int{"B": 1, "A": 2}, "")
	if id1 == "" || id1 != id2 {
		t.Fatalf("expected deterministic canonical deck IDs, got %q and %q", id1, id2)
	}

	ts := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	gid1 := usecase.DeterministicGameID(ts, "hi-lo", "Bob#1234", "seed1")
	gid2 := usecase.DeterministicGameID(ts, "hi-lo", "Bob#1234", "seed1")
	if gid1 == "" || gid1 != gid2 {
		t.Fatalf("expected deterministic game ID, got %q and %q", gid1, gid2)
	}
}
