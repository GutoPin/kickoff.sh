// package ui holds the bubble tea screens.
package ui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/GutoPin/kickoff.sh/internal/input"
	"github.com/GutoPin/kickoff.sh/internal/render"
	"github.com/GutoPin/kickoff.sh/internal/sim"
)

const step = time.Second / sim.Hz

type tickMsg time.Time

func tick() tea.Cmd {
	return tea.Tick(step, func(t time.Time) tea.Msg { return tickMsg(t) })
}

type Match struct {
	world *sim.World
	keys  input.State
	human int

	cols, rows int
	last       time.Time
	acc        time.Duration
}

func NewMatch(seed uint64) *Match {
	return &Match{world: sim.New(seed, []int{0}), human: 0}
}

func (m *Match) Init() tea.Cmd { return tick() }

func (m *Match) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.cols, m.rows = msg.Width, msg.Height
	case tea.KeyboardEnhancementsMsg:
		if msg.SupportsEventTypes() {
			m.keys.UseReleases()
		}
	case tea.BlurMsg:
		m.keys.Clear()
	case tea.KeyPressMsg:
		switch k := keyName(msg.Key()); k {
		case "q", "esc", "ctrl+c":
			return m, tea.Quit
		default:
			m.keys.Press(k, m.world.Tick)
		}
	case tea.KeyReleaseMsg:
		m.keys.Release(keyName(msg.Key()))
	case tickMsg:
		now := time.Time(msg)
		if !m.last.IsZero() {
			// a long stall (suspend, slow terminal) shouldn't fast forward the match
			m.acc += min(now.Sub(m.last), 100*time.Millisecond)
		}
		m.last = now
		for m.acc >= step {
			acts := make([]sim.Action, len(m.world.Players))
			acts[m.human] = m.keys.Action(m.world.Tick)
			m.world.Step(acts)
			m.acc -= step
		}
		return m, tick()
	}
	return m, nil
}

var (
	hud  = lipgloss.NewStyle().Foreground(lipgloss.Color("#cfe3c8")).Background(lipgloss.Color("#101c14"))
	dim  = hud.Foreground(lipgloss.Color("#6f8a77"))
	bold = hud.Bold(true)
)

func (m *Match) View() tea.View {
	v := tea.NewView("")
	v.AltScreen = true
	v.ReportFocus = true
	v.WindowTitle = "kickoff"
	v.KeyboardEnhancements.ReportEventTypes = true
	v.BackgroundColor = lipgloss.Color("#101c14")
	if m.cols == 0 {
		return v
	}
	if m.cols < 20 || m.rows < 6 {
		v.SetContent(hud.Render("terminal too small"))
		return v
	}

	secs := m.world.Tick / sim.Hz
	top := bold.Render(fmt.Sprintf(" %02d:%02d", secs/60, secs%60))
	mode := "keys: repeat"
	if m.keys.Releases() {
		mode = "keys: release"
	}
	help := dim.Render(" wasd move · j pass · k shoot · space sprint · q quit")
	gap := max(m.cols-lipgloss.Width(help)-len(mode)-1, 1)
	bottom := help + hud.Render(strings.Repeat(" ", gap)) + dim.Render(mode+" ")

	f := render.Fit(m.cols, m.rows-2)
	v.SetContent(top + "\n" + render.Pitch(m.world, f, render.Default, m.human) + "\n" + bottom)
	return v
}

// keyName folds shift and caps lock away so "D" still moves right.
func keyName(k tea.Key) string {
	return strings.ToLower(strings.TrimPrefix(k.String(), "shift+"))
}
