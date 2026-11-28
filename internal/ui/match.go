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
	m := &Match{world: sim.NewMatch(seed)}
	m.human = pickHuman(m.world, 0, -1)
	return m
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
			m.human = pickHuman(m.world, 0, m.human)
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

	w := m.world
	secs := w.Clock / sim.Hz
	team := func(i int, name string) string {
		return bold.Foreground(lipgloss.Color(render.Default.Teams[i].String())).Render(name)
	}
	score := team(0, "HOME") + bold.Render(fmt.Sprintf("  %d - %d  ", w.Score[0], w.Score[1])) + team(1, "AWAY")
	status := ""
	switch w.Phase {
	case sim.Scored:
		status = "GOAL"
	case sim.FullTime:
		status = "FULL TIME"
	}
	top := bar(m.cols, bold.Render(fmt.Sprintf(" %02d:%02d", secs/60, secs%60)), score, bold.Render(status+" "))

	mode := "keys: repeat"
	if m.keys.Releases() {
		mode = "keys: release"
	}
	bottom := bar(m.cols, dim.Render(" wasd move · j pass · k shoot · l tackle · space sprint · q quit"), "", dim.Render(mode+" "))

	f := render.Fit(m.cols, m.rows-2)
	v.SetContent(top + "\n" + render.Pitch(m.world, f, render.Default, m.human) + "\n" + bottom)
	return v
}

// pickHuman says who the human should control: whoever has the ball, else
// the outfield player nearest to it. cur only loses control to someone
// clearly closer, so it doesn't flicker between two players.
func pickHuman(w *sim.World, team, cur int) int {
	if o := w.Ball.Owner; o >= 0 && w.Players[o].Team == team {
		return o
	}
	near := w.Nearest(team, w.Ball.Pos, true)
	if cur < 0 || w.Players[cur].Role == sim.Keeper {
		return near
	}
	if w.Players[near].Pos.Dist(w.Ball.Pos)+4 < w.Players[cur].Pos.Dist(w.Ball.Pos) {
		return near
	}
	return cur
}

// bar lays out three pieces on one line: left, centred, right.
func bar(width int, left, mid, right string) string {
	lw, mw, rw := lipgloss.Width(left), lipgloss.Width(mid), lipgloss.Width(right)
	a := max((width-mw)/2-lw, 1)
	b := max(width-lw-a-mw-rw, 1)
	line := left + hud.Render(strings.Repeat(" ", a)) + mid + hud.Render(strings.Repeat(" ", b)) + right
	// a narrow terminal would wrap the line and push the pitch down
	return lipgloss.NewStyle().MaxWidth(width).Render(line)
}

// keyName folds shift and caps lock away so "D" still moves right.
func keyName(k tea.Key) string {
	return strings.ToLower(strings.TrimPrefix(k.String(), "shift+"))
}
