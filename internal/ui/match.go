// package ui holds the bubble tea screens.
package ui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/GutoPin/kickoff.sh/internal/ai"
	"github.com/GutoPin/kickoff.sh/internal/input"
	"github.com/GutoPin/kickoff.sh/internal/narrate"
	"github.com/GutoPin/kickoff.sh/internal/render"
	"github.com/GutoPin/kickoff.sh/internal/replay"
	"github.com/GutoPin/kickoff.sh/internal/sim"
)

const (
	step = time.Second / sim.Hz

	replayLen   = 150 // ticks shown again after a goal
	replayDelay = 45  // ticks the ball gets to sit in the net first
	replaySlow  = 2   // real ticks per replayed tick
	lineTicks   = 180 // how long a line of commentary stays up
	overTicks   = 120 // pause on the final whistle before the result
)

type Match struct {
	opts  Options
	world *sim.World
	theme render.Theme
	keys  input.State
	human int // player under the keys, -1 when nobody plays
	ctl   [2]*ai.Controller

	rec      *replay.Recording
	playback *replay.Recording // set when watching a saved match

	// the last few seconds, for the goal replay
	history  []*sim.World
	replayAt int
	frames   []*sim.World
	frame    int

	line      string
	lineUntil int
	over      int // ticks since full time
}

func NewMatch(o Options) *Match {
	m := &Match{opts: o, theme: o.theme(), human: -1, replayAt: -1}
	length := minutes[o.Minutes] * 60 * sim.Hz
	m.rec = replay.New(o.Seed, length)
	m.world = m.rec.World()
	own := ai.Normal
	if o.Demo {
		own = o.Level
	}
	m.ctl = [2]*ai.Controller{ai.New(0, own, o.Seed), ai.New(1, o.Level, o.Seed)}
	m.say(m.world.Events)
	return m
}

// newPlayback shows a saved match instead of playing a new one.
func NewPlayback(o Options, rec *replay.Recording) *Match {
	m := &Match{opts: o, theme: o.theme(), human: -1, replayAt: -1, playback: rec, world: rec.World()}
	m.say(m.world.Events)
	return m
}

func (m *Match) watching() bool { return m.opts.Demo || m.playback != nil }

// done reports that the final whistle has had its moment.
func (m *Match) Done() bool { return m.over >= overTicks }

// press handles a key. it reports false for keys the match has no use for.
func (m *Match) press(k string) {
	if m.frames != nil {
		// any action key skips the replay
		if k == "j" || k == "k" || k == "l" || k == "space" || k == "enter" {
			m.frames = nil
		}
		return
	}
	if !m.watching() {
		m.keys.Press(k, m.world.Tick)
	}
}

// tick advances one sixtieth of a second: either the match or the replay.
func (m *Match) tick() {
	if m.frames != nil {
		if m.frame++; m.frame >= len(m.frames)*replaySlow {
			m.frames = nil
		}
		return
	}
	w := m.world
	if w.Phase == sim.FullTime {
		m.over++
		return
	}

	var acts []sim.Action
	if m.playback != nil {
		if w.Tick < len(m.playback.Actions) {
			acts = m.playback.Actions[w.Tick]
		}
	} else {
		acts = make([]sim.Action, len(w.Players))
		if !m.opts.Demo {
			m.human = pickHuman(w, 0, m.human)
		}
		m.ctl[0].Act(w, acts, m.human)
		m.ctl[1].Act(w, acts, -1)
		if m.human >= 0 {
			acts[m.human] = m.keys.Action(w.Tick)
		}
		m.rec.Add(acts)
	}
	w.Step(acts)
	m.say(w.Events)

	m.history = append(m.history, w.Clone())
	if len(m.history) > replayLen {
		m.history = m.history[1:]
	}
	if w.Tick == m.replayAt {
		m.frames, m.frame = append([]*sim.World(nil), m.history...), 0
	}
}

func (m *Match) say(events []sim.Event) {
	w := m.world
	for _, e := range events {
		if e.Kind == sim.Goal {
			m.replayAt = w.Tick + replayDelay
		}
		name := ""
		if e.Team >= 0 {
			name = m.teamName(e.Team)
		}
		if l := narrate.Line(m.opts.Lang, e.Kind, name, w.Tick+int(m.opts.Seed%97)); l != "" {
			m.line, m.lineUntil = l, w.Tick+lineTicks
		}
	}
}

func (m *Match) teamName(team int) string {
	if team == 0 {
		return Teams[m.opts.Home].Name
	}
	return Teams[m.opts.Away].Name
}

// save writes the recording if the user asked for one.
func (m *Match) Save() error {
	if m.opts.Record == "" || m.playback != nil {
		return nil
	}
	return m.rec.Save(m.opts.Record)
}

var (
	bg   = lipgloss.Color("#101c14")
	hud  = lipgloss.NewStyle().Foreground(lipgloss.Color("#cfe3c8")).Background(bg)
	dim  = hud.Foreground(lipgloss.Color("#6f8a77"))
	bold = hud.Bold(true)
	gold = bold.Foreground(lipgloss.Color("#ffd23f"))
)

func (m *Match) view(cols, rows int, releases bool) string {
	w := m.world
	shown := w
	status := ""
	if m.frames != nil {
		shown = m.frames[min(m.frame/replaySlow, len(m.frames)-1)]
		status = gold.Render("REPLAY ")
	} else if w.Tick < m.lineUntil || w.Phase == sim.FullTime {
		status = bold.Render(m.line + " ")
	}

	secs := shown.Clock / sim.Hz
	name := func(i int) string {
		return bold.Foreground(lipgloss.Color(m.theme.Teams[i].String())).Render(strings.ToUpper(m.teamName(i)))
	}
	score := name(0) + bold.Render(fmt.Sprintf("  %d - %d  ", shown.Score[0], shown.Score[1])) + name(1)
	top := bar(cols, bold.Render(fmt.Sprintf(" %02d:%02d", secs/60, secs%60)), score, status)

	help, mode := " wasd move · j pass · k shoot · l tackle · space sprint · esc menu", "keys: repeat"
	if releases {
		mode = "keys: release"
	}
	if m.watching() {
		help, mode = " esc leave", ""
	}
	bottom := bar(cols, dim.Render(help), "", dim.Render(mode+" "))

	marked := m.human
	if m.frames != nil {
		marked = -1
	}
	return top + "\n" + render.Pitch(shown, render.Fit(cols, rows-2), m.theme, marked) + "\n" + bottom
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
