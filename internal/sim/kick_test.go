package sim

import "testing"

// a kick on the run has to get clearly away from the kicker
func TestKickOnTheRunGetsAway(t *testing.T) {
	for _, shoot := range []bool{false, true} {
		w := New(1, []int{0})
		run := Action{Move: Vec{1, 0}}
		for range 40 {
			w.Step([]Action{run})
		}
		kick := run
		kick.Pass, kick.Shoot = !shoot, shoot
		w.Step([]Action{kick})
		x0 := w.Ball.Pos.X
		for range 30 {
			w.Step([]Action{run})
		}
		if w.Ball.Owner == 0 || w.Ball.Pos.X-x0 < 15 {
			t.Fatalf("shoot=%v: ball went %.1f units, owner=%d", shoot, w.Ball.Pos.X-x0, w.Ball.Owner)
		}
	}
}

func TestEarlyPressStillKicks(t *testing.T) {
	w := New(1, []int{0})
	run := Action{Move: Vec{1, 0}}
	// step until just before the pick up, then press shoot
	for w.Players[0].Pos.Dist(w.Ball.Pos) > reach+0.5 {
		w.Step([]Action{run})
	}
	w.Step([]Action{{Move: Vec{1, 0}, Shoot: true}})
	for range kickBuffer {
		w.Step([]Action{run})
	}
	if w.Ball.Owner == 0 || w.Ball.Vel.X < 1 {
		t.Fatalf("early press was lost: owner=%d vel=%v", w.Ball.Owner, w.Ball.Vel)
	}
}

func TestKickLooseBall(t *testing.T) {
	w := New(1, []int{0})
	w.Players[0].Pos = w.Ball.Pos.Sub(Vec{2.2, 0})
	w.Step([]Action{{Shoot: true}})
	if w.Ball.Vel.X < 1 {
		t.Fatalf("loose ball at the feet was not kicked: %v", w.Ball.Vel)
	}
}

func TestPassTargetIsWhoThePassGoesTo(t *testing.T) {
	w := NewMatch(1)
	// a midfielder on the ball, facing up the pitch at his forward
	var mid, fwd int
	for i, p := range w.Players {
		if p.Team == 0 && p.Role == Midfielder {
			mid = i
		}
		if p.Team == 0 && p.Role == Forward {
			fwd = i
		}
	}
	p := &w.Players[mid]
	p.Facing = w.Players[fwd].Pos.Sub(p.Pos).Norm()
	if got := w.PassTarget(mid); got != fwd {
		t.Fatalf("facing the forward, target is %d, want %d", got, fwd)
	}
	// facing his own corner there is nobody to find
	p.Pos, p.Facing = Vec{5, 5}, Vec{-1, 0}
	if got := w.PassTarget(mid); got != -1 {
		t.Fatalf("facing the wall, target is %d", got)
	}
}
