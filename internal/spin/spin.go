// Package spin is tidybin's braille loading animation, a Bubble Tea component.
//
// Frames and Next mirror glyph/next in spec/model.bend; the law
// spinner_cycles proves the cycle has exactly eight frames, and the plan
// conformance test checks this package against the model.
package spin

import (
	"time"

	tea "charm.land/bubbletea/v2"
)

// Frames are the braille glyphs, in order.
var Frames = [8]string{"⣾", "⣽", "⣻", "⢿", "⡿", "⣟", "⣯", "⣷"}

// Next is the frame after f.
func Next(f int) int { return (f + 1) % len(Frames) }

// Interval is the time between frames.
const Interval = 80 * time.Millisecond

// TickMsg advances a spinner. ID keeps stale ticks from a finished spinner
// out of a new one.
type TickMsg struct{ ID int }

// Model is a running spinner.
type Model struct {
	frame int
	id    int
	on    bool
}

var lastID int

// Start returns a running spinner and the command that drives it.
func Start() (Model, tea.Cmd) {
	lastID++
	m := Model{id: lastID, on: true}
	return m, m.tick()
}

// Stop halts the spinner; pending ticks are ignored.
func (m Model) Stop() Model { m.on = false; return m }

func (m Model) Running() bool { return m.on }

// ID is the id this spinner's ticks carry.
func (m Model) ID() int { return m.id }

// Tick is the command that drives a started spinner; Start returns it too.
func (m Model) Tick() tea.Cmd { return m.tick() }

func (m Model) tick() tea.Cmd {
	id := m.id
	return tea.Tick(Interval, func(time.Time) tea.Msg { return TickMsg{ID: id} })
}

// Update advances the frame on this spinner's own ticks.
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	t, ok := msg.(TickMsg)
	if !ok || t.ID != m.id || !m.on {
		return m, nil
	}
	m.frame = Next(m.frame)
	return m, m.tick()
}

// View is the current glyph.
func (m Model) View() string { return Frames[m.frame] }
