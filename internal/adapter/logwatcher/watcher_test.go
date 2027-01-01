// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

package logwatcher_test

import (
	"testing"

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
