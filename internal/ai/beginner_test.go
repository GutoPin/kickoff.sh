package ai

import (
	"testing"

	"github.com/GutoPin/kickoff.sh/internal/sim"
)

// somebody who has just started: drives one player with eight directions and
// slow reactions, runs at the ball, then at the goal, and shoots when close.
// never passes, tackles or sprints. the rest of the team is the normal cpu,
// as in a real match.
func beginner(seed uint64, level Level) (us, them int) {
	const react = 33 // as long as one key press lasts without release events
	w := sim.NewMatch(seed)
	mates, rival := New(0, Normal, seed), New(1, level, seed)
	acts := make([]sim.Action, len(w.Players))
	me := -1
	var mine sim.Action
	for w.Phase != sim.FullTime {
		if o := w.Ball.Owner; o >= 0 && w.Players[o].Team == 0 {
			me = o
		} else if n := w.Nearest(0, w.Ball.Pos, true); me < 0 || w.Players[me].Role == sim.Keeper ||
			w.Players[n].Pos.Dist(w.Ball.Pos)+4 < w.Players[me].Pos.Dist(w.Ball.Pos) {
			me = n
		}
		mates.Act(w, acts, me)
		rival.Act(w, acts)
		if w.Tick%react == 0 {
			p := &w.Players[me]
			to := w.Ball.Pos
			if w.Ball.Owner == me {
				to = sim.OwnGoal(1)
			}
			d := to.Sub(p.Pos)
			var v sim.Vec
			for _, x := range []float64{-1, 0, 1} {
				for _, y := range []float64{-1, 0, 1} {
					if c := (sim.Vec{X: x, Y: y}).Norm(); c.Dot(d) > v.Dot(d) {
						v = c
					}
				}
			}
			mine = sim.Action{Move: v, Shoot: w.Ball.Owner == me && d.Len() < 22}
		}
		acts[me] = mine
		mine.Shoot = false
		w.Step(acts)
	}
	return w.Score[0], w.Score[1]
}

func record(level Level, n int) (won, drawn, lost, us, them int) {
	for seed := range n {
		a, b := beginner(uint64(seed), level)
		us, them = us+a, them+b
		switch {
		case a > b:
			won++
		case a == b:
			drawn++
		default:
			lost++
		}
	}
	return
}

func TestABeginnerCanBeatEasy(t *testing.T) {
	const n = 100
	for l, name := range Levels {
		won, drawn, lost, us, them := record(Level(l), n)
		t.Logf("beginner v %s: won %d drawn %d lost %d, goals %d-%d", name, won, drawn, lost, us, them)
		if Level(l) == Easy && won < n*6/10 {
			t.Errorf("a beginner should beat easy most of the time, won %d of %d", won, n)
		}
	}
}
