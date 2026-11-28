package sim

import (
	"math/rand/v2"
	"testing"
)

// random but repeatable inputs for two players
func script(seed uint64, n int) [][]Action {
	r := rand.New(rand.NewPCG(seed, 1))
	out := make([][]Action, n)
	for t := range out {
		for range 2 {
			out[t] = append(out[t], Action{
				Move:   Vec{r.Float64()*2 - 1, r.Float64()*2 - 1},
				Sprint: r.IntN(50) == 0,
				Pass:   r.IntN(40) == 0,
				Shoot:  r.IntN(60) == 0,
			})
		}
	}
	return out
}

func play(seed uint64, acts [][]Action) *World {
	w := New(seed, []int{0, 1})
	for _, a := range acts {
		w.Step(a)
	}
	return w
}

func TestSameInputsSameMatch(t *testing.T) {
	acts := script(7, 3000)
	a, b := play(1, acts), play(1, acts)
	if a.Hash() != b.Hash() {
		t.Fatalf("two runs diverged: %x vs %x", a.Hash(), b.Hash())
	}
	if c := play(1, script(8, 3000)); c.Hash() == a.Hash() {
		t.Fatal("different inputs gave the same state")
	}
}

func TestEverythingStaysOnThePitch(t *testing.T) {
	w := New(1, []int{0, 1})
	for _, a := range script(3, 5000) {
		w.Step(a)
		for i, p := range w.Players {
			if p.Pos.X < 0 || p.Pos.X > W || p.Pos.Y < 0 || p.Pos.Y > H {
				t.Fatalf("tick %d: player %d left the pitch at %v", w.Tick, i, p.Pos)
			}
		}
		if b := w.Ball.Pos; b.X < -GoalDepth || b.X > W+GoalDepth || b.Y < 0 || b.Y > H {
			t.Fatalf("tick %d: ball left the pitch at %v", w.Tick, b)
		}
	}
}

func TestDribbleAndShoot(t *testing.T) {
	w := New(1, []int{0})
	right := Action{Move: Vec{1, 0}}
	for range 60 {
		w.Step([]Action{right})
	}
	if w.Ball.Owner != 0 {
		t.Fatalf("player should have picked up the ball, owner=%d", w.Ball.Owner)
	}
	w.Step([]Action{{Move: Vec{1, 0}, Shoot: true}})
	if w.Ball.Owner != -1 || w.Ball.Vel.X < 1 {
		t.Fatalf("shot did not leave the foot: owner=%d vel=%v", w.Ball.Owner, w.Ball.Vel)
	}
	for range 10 {
		w.Step(nil)
	}
	if w.Ball.Owner != -1 {
		t.Fatal("kicker took the ball straight back")
	}
}

func TestBallSlowsDownAndBounces(t *testing.T) {
	w := New(1, nil)
	w.Ball.Vel = Vec{2, 0}
	for range 600 {
		w.Step(nil)
	}
	if w.Ball.Vel.Len() != 0 {
		t.Fatalf("ball still rolling after 10s: %v", w.Ball.Vel)
	}
	if w.Ball.Pos.X > W-BallRadius || w.Ball.Pos.X < BallRadius {
		t.Fatalf("ball outside the walls: %v", w.Ball.Pos)
	}
}
