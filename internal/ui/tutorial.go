package ui

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/GutoPin/kickoff.sh/internal/input"
	"github.com/GutoPin/kickoff.sh/internal/render"
	"github.com/GutoPin/kickoff.sh/internal/sim"
)

// a lesson plays a small scene over and over on the real sim. player 0 is
// the one being shown, and the person at the keyboard can take him over.
type lesson struct {
	name, text string
	keys       []string
	ticks      int // before the scene starts again
	scene      func() *sim.World
	script     func(w *sim.World, t int) sim.Action
	others     func(w *sim.World, acts []sim.Action)
	done       func(w *sim.World) bool
}

const (
	keyLit  = 14 // ticks a key cap stays lit after a press
	niceFor = 70
	tryFor  = 12 * sim.Hz // then the scene goes back to showing it
)

// players where the lesson wants them. the ball starts at from's feet.
func scene(from int, players ...sim.Player) *sim.World {
	var teams []int
	for _, p := range players {
		teams = append(teams, p.Team)
	}
	w := sim.New(1, teams)
	w.Length = 1 << 30
	for i, p := range players {
		p.Facing = sim.Vec{X: sim.Attack(p.Team)}
		p.Home = p.Pos
		w.Players[i] = p
	}
	p := players[from]
	w.Ball = sim.Ball{Pos: p.Pos.Add(sim.Vec{X: sim.Attack(p.Team) * 1.5}), Owner: from, Last: from}
	return w
}

func at(team int, x, y float64) sim.Player {
	return sim.Player{Team: team, Pos: sim.Vec{X: x, Y: y}}
}

func happened(w *sim.World, kind sim.EventKind) bool {
	for _, e := range w.Events {
		if e.Kind == kind && e.Team == 0 {
			return true
		}
	}
	return false
}

var lessons = []lesson{
	{
		name: "move", text: "run with wasd or the arrows",
		keys: []string{"w", "a", "s", "d"}, ticks: 260,
		scene: func() *sim.World { return scene(0, at(0, 38, 18)) },
		script: func(w *sim.World, t int) sim.Action {
			dirs := []sim.Vec{{X: 1}, {Y: 1}, {X: -1}, {Y: -1}}
			return sim.Action{Move: dirs[t/60%4]}
		},
		done: func(w *sim.World) bool { return w.Tick == 240 },
	},
	{
		name: "sprint", text: "a one second burst, then a rest",
		keys: []string{"space"}, ticks: 200,
		scene: func() *sim.World {
			return scene(2, at(0, 15, 22), at(1, 15, 34), at(0, 92, 28))
		},
		script: func(w *sim.World, t int) sim.Action {
			return sim.Action{Move: sim.Vec{X: 1}, Sprint: t == 50}
		},
		others: func(w *sim.World, acts []sim.Action) { acts[1].Move = sim.Vec{X: 1} },
		done: func(w *sim.World) bool {
			ahead := w.Players[0].Pos.X - w.Players[1].Pos.X
			return ahead > 7 && ahead-w.Players[0].Vel.X+w.Players[1].Vel.X <= 7
		},
	},
	{
		name: "pass", text: "goes to the one under the bar",
		keys: []string{"j"}, ticks: 190,
		scene: func() *sim.World {
			return scene(0, at(0, 35, 28), at(0, 58, 13), at(0, 60, 44), at(1, 50, 28))
		},
		script: func(w *sim.World, t int) sim.Action {
			switch {
			case t < 40:
				return sim.Action{}
			case t < 60:
				return sim.Action{Move: sim.Vec{X: 0.3, Y: -0.3}}
			}
			return sim.Action{Pass: t == 70}
		},
		done: func(w *sim.World) bool { return happened(w, sim.Pass) },
	},
	{
		name: "shoot", text: "face the goal, the aim helps you",
		keys: []string{"k"}, ticks: 190,
		scene: func() *sim.World {
			keeper := at(1, 97, 31)
			keeper.Role = sim.Keeper
			return scene(0, at(0, 58, 22), keeper)
		},
		script: func(w *sim.World, t int) sim.Action {
			if t < 30 {
				return sim.Action{}
			}
			return sim.Action{Move: sim.Vec{X: 1}, Shoot: t == 75}
		},
		done: func(w *sim.World) bool { return happened(w, sim.Goal) },
	},
	{
		name: "tackle", text: "slide in when he is close",
		keys: []string{"l"}, ticks: 190,
		scene: func() *sim.World { return scene(1, at(0, 30, 28), at(1, 75, 28)) },
		script: func(w *sim.World, t int) sim.Action {
			if w.Ball.Owner != 1 {
				return sim.Action{}
			}
			near := w.Players[0].Pos.Dist(w.Ball.Pos) < 5
			return sim.Action{Move: sim.Vec{X: 1}, Tackle: near && !w.Players[0].Sliding()}
		},
		others: func(w *sim.World, acts []sim.Action) {
			if w.Ball.Owner == 1 {
				acts[1].Move = sim.Vec{X: -0.8}
			}
		},
		done: func(w *sim.World) bool { return happened(w, sim.Tackle) },
	},
}

type tutorial struct {
	page  int // the one after the last lesson lists every key
	world *sim.World
	keys  input.State
	yours bool
	t     int // ticks into this run of the scene
	nice  int
	lit   map[string]int // ticks each key cap stays lit
}

func newTutorial(page int, releases bool) *tutorial {
	t := &tutorial{page: page}
	if releases {
		t.keys.UseReleases()
	}
	t.reset()
	return t
}

func (t *tutorial) reset() {
	t.t, t.nice, t.lit = 0, 0, map[string]int{}
	if !t.keys.Releases() {
		// timers count the old scene's ticks
		t.keys.Clear()
	}
	if t.page < len(lessons) {
		t.world = lessons[t.page].scene()
	}
}

func (t *tutorial) tick() {
	if t.page >= len(lessons) {
		return
	}
	l := lessons[t.page]
	w := t.world
	acts := make([]sim.Action, len(w.Players))
	if l.others != nil {
		l.others(w, acts)
	}
	if t.yours {
		acts[0] = t.keys.Action(w.Tick)
	} else {
		acts[0] = l.script(w, t.t)
	}
	t.light(acts[0])
	w.Step(acts)
	t.t++
	if l.done(w) {
		t.nice = niceFor
	} else if t.nice > 0 {
		t.nice--
	}
	switch {
	case t.yours && t.t >= tryFor:
		t.yours = false
		t.reset()
	case !t.yours && t.t >= l.ticks, w.Phase == sim.Scored && t.nice == 1:
		t.reset()
	}
}

// keep the caps of the keys this action needs lit for a moment
func (t *tutorial) light(a sim.Action) {
	for k := range t.lit {
		t.lit[k]--
	}
	for k, on := range map[string]bool{
		"w": a.Move.Y < -0.1, "s": a.Move.Y > 0.1, "a": a.Move.X < -0.1, "d": a.Move.X > 0.1,
		"space": a.Sprint, "j": a.Pass, "k": a.Shoot, "l": a.Tackle,
	} {
		if on {
			t.lit[k] = keyLit
		}
		if on && (k == "w" || k == "a" || k == "s" || k == "d") {
			t.lit[k] = 1
		}
	}
}

// reports whether the tutorial is over
func (t *tutorial) press(k string, repeat bool) bool {
	switch k {
	case "esc", "q":
		return true
	case "enter", "backspace":
		if repeat {
			return false
		}
		by := 1
		if k == "backspace" {
			by = -1
		}
		if t.page += by; t.page < 0 || t.page > len(lessons) {
			return true
		}
		t.keys.Clear()
		t.yours = false
		t.reset()
	case "j", "k", "l", "space", "w", "a", "s", "d", "up", "down", "left", "right":
		if t.page < len(lessons) {
			if !t.yours {
				t.yours = true
				t.reset()
			}
			t.keys.Press(k, t.world.Tick)
		}
	}
	return false
}

func (t *tutorial) view(cols, rows int, o Options) string {
	tr := func(s string) string { return Tr(o.Lang, s) }
	foot := dim.Render(tr("enter next · backspace back · esc menu"))
	if t.page >= len(lessons) {
		lines := []string{gold.Render(strings.ToUpper(tr("controls"))), ""}
		for _, l := range Controls(o.Lang) {
			lines = append(lines, hud.Render(l))
		}
		return Centre(cols, rows, append(lines, "", foot)...)
	}
	l := lessons[t.page]
	who := tr("press the keys to try it")
	if t.yours {
		who = tr("your turn!")
	}
	top := bar(cols, gold.Render(fmt.Sprintf(" %d/%d ", t.page+1, len(lessons)+1)+strings.ToUpper(tr(l.name))), "", hud.Render(who+" "))
	v := render.View{Player: 0, Target: -1}
	if w := t.world; w.Ball.Owner == 0 {
		v.Target = w.PassTarget(0)
	} else if o := w.Ball.Owner; o > 0 && w.Players[o].Team == 0 && l.name == "pass" {
		v.Player = o
	}
	if t.nice > 0 {
		v.Shout, v.Cheer, v.Frame = tr("NICE!"), true, t.t
	}
	pitch := render.Pitch(t.world, render.Fit(cols, rows-6), o.theme(), v)

	caps := make([]string, 0, len(l.keys))
	for _, k := range l.keys {
		style := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderBackground(bg).Background(bg).
			Foreground(lipgloss.Color("#cfe3c8")).BorderForeground(lipgloss.Color("#6f8a77")).Padding(0, 1).Bold(true)
		if t.lit[k] > 0 {
			style = style.Foreground(bg).Background(lipgloss.Color("#ffd23f")).BorderForeground(lipgloss.Color("#ffd23f"))
		}
		caps = append(caps, style.Render(strings.ToUpper(tr(k))))
	}
	row := lipgloss.JoinHorizontal(lipgloss.Top, caps...)
	block := append(strings.Split(row, "\n"), "")
	return top + "\n" + pitch + "\n" + Blocks(cols, 5, block[:3], []string{hud.Render(tr(l.text))}, []string{foot})
}
