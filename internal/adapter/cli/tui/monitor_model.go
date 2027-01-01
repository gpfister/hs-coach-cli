// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/gpfister/hs-coach-cli/internal/domain"
)

// EventMsg delivers a domain.GameEvent to the Bubble Tea update loop.
type EventMsg domain.GameEvent

// DoneMsg signals that the background monitor stream has terminated.
type DoneMsg struct {
	Err error
}

// MonitorModel is a non-fullscreen Bubble Tea model for live Hearthstone event rendering.
type MonitorModel struct {
	events   []domain.GameEvent
	verbose  bool
	localDB  bool
	packCode string
	done     bool
	err      error
	onCancel func()
}

// NewMonitorModel constructs a non-fullscreen MonitorModel.
func NewMonitorModel(localDB, verbose bool, packCode string, onCancel func()) MonitorModel {
	if packCode == "" {
		packCode = domain.DefaultLatestPackCode
	}
	return MonitorModel{
		localDB:  localDB,
		verbose:  verbose,
		packCode: packCode,
		onCancel: onCancel,
	}
}

// Init implements tea.Model.
func (m MonitorModel) Init() tea.Cmd {
	return nil
}

// Update implements tea.Model.
func (m MonitorModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "q":
			m.done = true
			if m.onCancel != nil {
				m.onCancel()
			}
			return m, tea.Quit
		}
	case EventMsg:
		m.events = append(m.events, domain.GameEvent(msg))
		if len(m.events) > 50 {
			m.events = m.events[len(m.events)-50:]
		}
		return m, nil
	case DoneMsg:
		m.done = true
		m.err = msg.Err
		return m, tea.Quit
	}
	return m, nil
}

// View implements tea.Model without alternate screen mode to preserve terminal scrollback.
func (m MonitorModel) View() string {
	var b strings.Builder
	b.WriteString(HeaderStyle.Render("hscli monitor"))
	b.WriteString(" ")
	b.WriteString(FormatStatusBadge("STANDARD", true))
	b.WriteString(" ")
	b.WriteString(FormatStatusBadge("PACK:"+m.packCode, true))
	b.WriteString(" ")
	b.WriteString(FormatStatusBadge(fmt.Sprintf("LOCAL_DB=%v", m.localDB), m.localDB))
	b.WriteString("\n")

	if len(m.events) == 0 {
		b.WriteString(MutedStyle.Render("Listening for Standard Hearthstone events... (press q or Ctrl+C to quit)\n"))
	} else {
		for _, ev := range m.events {
			b.WriteString(FormatEventRow(ev, m.verbose))
			b.WriteString("\n")
		}
	}

	if m.err != nil {
		fmt.Fprintf(&b, "Error: %v\n", m.err)
	} else if !m.done {
		b.WriteString(MutedStyle.Render("Press q or Ctrl+C to stop monitoring."))
		b.WriteString("\n")
	}
	return b.String()
}
