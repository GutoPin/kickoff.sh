package ui

import (
	"fmt"
	"slices"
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

	replayLen   = 150
	replayDelay = 80
	replayTail  = 30
	replaySlow  = 2
	lineTicks   = 180
	overTicks   = 120
	holdTicks   = 110
	goTicks     = 35
	waitTicks   = 180
)

type Match struct {
	opts  Options
	world *sim.World
	theme render.Theme
	seats []*Seat
	ctl   [2]*ai.Controller

	rec      *replay.Recording
	playback *replay.Recording

	history  []*sim.World
	replayAt int
	clip     []*sim.World
	frames   []*sim.World
	frame    int

	line      string
	lineUntil int
	over      int
	hold      int
	wait      int
	kicker    int
	anim      int

	online bool
	paused bool
	scorer int
	bells  int
}

type Seat struct {
	Team   int
	Keys   input.State
	player int
}

func NewMatch(o Options) *Match {
	m := newMatch(o, ai.Normal, o.Level)
	if o.Demo {
		m.ctl[0] = ai.New(0, o.Level, o.Seed)
	} else {
		m.Sit(0)
	}
	return m
}

func newMatch(o Options, home, away ai.Level) *Match {
	m := &Match{opts: o, theme: o.theme(), replayAt: -1}
	length := minutes[o.Minutes] * 60 * sim.Hz
	m.rec = replay.New(o.Seed, length)
	m.world = m.rec.World()
	m.ctl = [2]*ai.Controller{ai.New(0, home, o.Seed), ai.New(1, away, o.Seed)}
	m.say(m.world.Events)
	return m
}

func NewOnline(o Options) *Match {
	m := newMatch(o, ai.Normal, ai.Normal)
	m.online = true
	return m
}

func (m *Match) Bells() int { return m.bells }

func (m *Match) Sit(team int) *Seat {
	s := &Seat{Team: team, player: -1}
	m.seats = append(m.seats, s)
	m.assign()
	return s
}

func (m *Match) Stand(s *Seat) {
	m.seats = slices.DeleteFunc(m.seats, func(o *Seat) bool { return o == s })
}

// sticky or control flickers
func (m *Match) assign() [2][]int {
	w := m.world
	var taken [2][]int
	held := func(i int, by *Seat) bool {
		for _, o := range m.seats {
			if o != by && o.player == i {
				return true
			}
		}
		return false
	}
	for _, s := range m.seats {
		best, bestD := -1, 0.0
		for i := range w.Players {
			p := &w.Players[i]
			if p.Team != s.Team || held(i, s) {
				continue
			}
			d := p.Pos.Dist(w.Ball.Pos)
			switch {
			case w.Ball.Owner == i:
				d = -100
			case p.Role == sim.Keeper:
				continue
			case i == s.player:
				d -= 4
			}
			if best < 0 || d < bestD {
				best, bestD = i, d
			}
		}
		s.player = best
		taken[s.Team] = append(taken[s.Team], best)
	}
	return taken
}

func NewPlayback(o Options, rec *replay.Recording) *Match {
	m := &Match{opts: o, theme: o.theme(), replayAt: -1, playback: rec, world: rec.World()}
	m.say(m.world.Events)
	return m
}

func (m *Match) watching() bool { return len(m.seats) == 0 }

func (m *Match) Done() bool { return m.over >= overTicks }

func (m *Match) Press(s *Seat, k string) {
	if k == "p" && !m.online {
		m.paused = !m.paused
	}
	if m.paused {
		return
	}
	if m.frames != nil {
		if k == "j" || k == "k" || k == "l" || k == "space" || k == "enter" {
			m.endReplay()
		}
		return
	}
	// held directions count once play starts
	if m.hold > 0 && m.hold <= goTicks && s != nil && s.Team == m.kicker {
		m.hold = 0
	}
	if m.hold > 0 && (s == nil || !s.Keys.Releases() || !input.IsMove(k)) {
		return
	}
	if s != nil {
		s.Keys.Press(k, m.world.Tick)
	}
}

func (m *Match) endReplay() {
	m.frames = nil
	for m.world.Phase == sim.Scored {
		m.advance()
	}
}

func (m *Match) Tick() {
	m.anim++
	if m.paused {
		return
	}
	if m.frames != nil {
		if m.frame++; m.frame >= len(m.frames)*replaySlow {
			m.endReplay()
		}
		return
	}
	if m.world.Phase == sim.FullTime {
		m.over++
		return
	}
	if m.hold > 0 {
		// rival waits for the human
		if m.hold == 1 && m.wait < waitTicks && m.waiting() {
			m.wait++
			return
		}
		m.hold--
		return
	}
	m.advance()
}

func (m *Match) waiting() bool {
	ours := false
	for _, s := range m.seats {
		if s.Team == m.kicker {
			ours = true
			if s.Keys.Releases() && s.Keys.Action(m.world.Tick).Move.Len() > 0 {
				return false
			}
		}
	}
	return ours
}

func (m *Match) advance() {
	w := m.world
	var acts []sim.Action
	if m.playback != nil {
		if w.Tick < len(m.playback.Actions) {
			acts = m.playback.Actions[w.Tick]
		}
	} else {
		acts = make([]sim.Action, len(w.Players))
		taken := m.assign()
		m.ctl[0].Act(w, acts, taken[0]...)
		m.ctl[1].Act(w, acts, taken[1]...)
		for _, s := range m.seats {
			acts[s.player] = s.Keys.Action(w.Tick)
		}
		m.rec.Add(acts)
	}
	w.Step(acts)
	m.say(w.Events)

	m.history = append(m.history, w.Clone())
	if len(m.history) > replayLen {
		m.history = m.history[1:]
	}
	if w.Tick == m.replayAt-replayDelay+replayTail {
		m.clip = append([]*sim.World(nil), m.history...)
	}
	if w.Tick == m.replayAt {
		m.frames, m.frame = m.clip, 0
	}
}

func (m *Match) World() *sim.World { return m.world }

func (m *Match) say(events []sim.Event) {
	w := m.world
	for _, e := range events {
		if e.Kind == sim.Kickoff {
			m.hold, m.wait, m.kicker = holdTicks, 0, e.Team
			m.assign()
		}
		if e.Kind == sim.Goal {
			m.replayAt, m.scorer = w.Tick+replayDelay, e.Team
		}
		if e.Kind == sim.Goal || e.Kind == sim.Whistle {
			m.bells++
		}
		name := ""
		if e.Team >= 0 {
			name = m.TeamName(e.Team)
		}
		if l := narrate.Line(m.opts.Lang, e.Kind, name, w.Tick+int(m.opts.Seed%97)); l != "" {
			m.line, m.lineUntil = l, w.Tick+lineTicks
		}
	}
}

func (m *Match) TeamName(team int) string {
	if m.playback != nil && m.playback.Names[team] != "" {
		return m.playback.Names[team]
	}
	if team == 0 {
		return Teams[m.opts.Home].Name
	}
	return Teams[m.opts.Away].Name
}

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

func (m *Match) View(cols, rows int, s *Seat, releases bool) string {
	w := m.world
	tr := func(s string) string { return Tr(m.opts.Lang, s) }
	shown := w
	status := ""
	if m.frames != nil {
		shown = m.frames[min(m.frame/replaySlow, len(m.frames)-1)]
		status = gold.Render(tr("REPLAY") + " ")
	} else if w.Tick < m.lineUntil || w.Phase == sim.FullTime {
		status = bold.Render(m.line + " ")
	}

	if m.paused {
		status = gold.Render(tr("PAUSED") + " ")
	}

	secs := shown.Clock / sim.Hz
	name := func(i int) string {
		return plate(m.theme.Teams[i], strings.ToUpper(m.TeamName(i)))
	}
	score := name(0) + bold.Render(fmt.Sprintf(" %d - %d ", shown.Score[0], shown.Score[1])) + name(1)
	top := bar(cols, bold.Render(fmt.Sprintf(" %02d:%02d", secs/60, secs%60)), score, status)

	help, mode := " wasd move · j pass · k shoot · l tackle · space sprint · p pause · esc menu", "keys: repeat"
	if releases {
		mode = "keys: release"
	}
	switch {
	case s == nil && m.online:
		help, mode = " esc leave", ""
	case s == nil:
		help, mode = " p pause · esc leave", ""
	case m.online:
		help = " wasd move · j pass · k shoot · l tackle · space sprint · esc leave"
	}
	help = tr(help)
	for lipgloss.Width(help)+lipgloss.Width(mode)+2 > cols && strings.Contains(help, " · ") {
		help = help[:strings.LastIndex(help, " · ")]
	}
	bottom := bar(cols, dim.Render(help), "", dim.Render(mode+" "))

	marked, target := -1, -1
	if s != nil && m.frames == nil {
		marked = s.player
		if marked >= 0 && w.Ball.Owner == marked {
			target = w.PassTarget(marked)
		}
	}
	theme, banner, shout, film := m.theme, "", "", ""
	if left := m.replayAt - w.Tick; m.frames == nil && left > 0 && w.Phase == sim.Scored {
		banner = tr("GOAL")
		if left > replayDelay-48 && left/8%2 == 0 {
			c := theme.Teams[m.scorer]
			mix := func(g render.RGB) render.RGB {
				part := func(a, b uint8) uint8 { return uint8(int(a) + (int(b)-int(a))/4) }
				return render.RGB{R: part(g.R, c.R), G: part(g.G, c.G), B: part(g.B, c.B)}
			}
			theme.Grass, theme.GrassAlt = mix(theme.Grass), mix(theme.GrassAlt)
		}
	}
	switch {
	case m.paused:
		banner = tr("PAUSED")
	case m.frames != nil:
		film = tr("REPLAY")
	case w.Phase == sim.FullTime:
		banner = tr("FULL TIME")
	case m.hold > goTicks:
		shout = tr("READY")
	case m.hold > 0:
		shout = tr("GO!")
	}
	view := render.View{Player: marked, Target: target, Banner: banner, Shout: shout, Replay: film, Cheer: w.Phase == sim.Scored, Frame: m.anim}
	return top + "\n" + render.Pitch(shown, render.Fit(cols, rows-2), theme, view) + "\n" + bottom
}

func plate(c render.RGB, s string) string {
	return bold.Foreground(bg).Background(lipgloss.Color(c.String())).Render(" " + s + " ")
}

func bar(width int, left, mid, right string) string {
	lw, mw, rw := lipgloss.Width(left), lipgloss.Width(mid), lipgloss.Width(right)
	a := max((width-mw)/2-lw, 1)
	b := max(width-lw-a-mw-rw, 1)
	line := left + hud.Render(strings.Repeat(" ", a)) + mid + hud.Render(strings.Repeat(" ", b)) + right
	// wrapping pushes the pitch down
	return lipgloss.NewStyle().MaxWidth(width).Render(line)
}

// fold shift and caps lock
func KeyName(k tea.Key) string {
	return strings.ToLower(strings.TrimPrefix(k.String(), "shift+"))
}
