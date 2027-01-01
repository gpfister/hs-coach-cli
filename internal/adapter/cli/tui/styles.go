// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

// Package tui provides reusable non-fullscreen Bubble Tea models and Lipgloss styles for hscli.
package tui

import (
	"fmt"

	"github.com/charmbracelet/lipgloss"

	"github.com/gpfister/hs-coach-cli/internal/domain"
)

var (
	// HeaderStyle styles the monitor header line.
	HeaderStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("214"))
	// BadgeStandardStyle styles the Standard format badge.
	BadgeStandardStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("42"))
	// BadgeStatusStyle styles status messages.
	BadgeStatusStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("244"))
	// MutedStyle styles secondary hints and timestamps.
	MutedStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
)

// FormatStatusBadge renders a compact status badge for terminal output.
func FormatStatusBadge(label string, active bool) string {
	if active {
		return BadgeStandardStyle.Render("[" + label + "]")
	}
	return BadgeStatusStyle.Render("[" + label + "]")
}

// FormatEventRow formats a GameEvent for non-fullscreen terminal scrollback output.
func FormatEventRow(ev domain.GameEvent, verbose bool) string {
	ts := MutedStyle.Render(ev.Timestamp.Format("15:04:05"))
	if ev.Type == domain.EventStatus {
		return fmt.Sprintf("%s %s %s", ts, FormatStatusBadge("STATUS", false), ev.Message)
	}

	badge := FormatStatusBadge(string(ev.Type), true)
	detail := ev.CardName
	if detail == "" {
		detail = ev.CardID
	}
	if detail == "" {
		detail = ev.Message
	}
	if verbose {
		return fmt.Sprintf("%s %s [Format=%s Pack=%s Turn=%d] %s",
			ts, badge, ev.Format, ev.PackCode, ev.Turn, detail)
	}
	return fmt.Sprintf("%s %s Turn %d: %s", ts, badge, ev.Turn, detail)
}
