package sim

import "testing"

func shootFrom(w *World, from, dir Vec) {
	w.Players[0].Pos = from
	w.Ball = Ball{Pos: from.Add(dir.Norm().Scale(dribbleGap)), Owner: 0, Last: 0}
	w.Players[0].Facing = dir.Norm()
	w.Step([]Action{{Move: dir, Shoot: true}})
}

func has(evs []Event, k EventKind) bool {
	for _, e := range evs {
		if e.Kind == k {
			return true
		}
	}
	return false
}

func TestGoalAndRestart(t *testing.T) {
	w := New(1, []int{0, 1})
	shootFrom(w, Vec{80, H / 2}, Vec{1, 0})
	scored := false
	for range 60 {
		w.Step(nil)
		scored = scored || has(w.Events, Goal)
	}
	if !scored || w.Score != [2]int{1, 0} || w.Phase != Scored {
		t.Fatalf("no goal: score=%v phase=%v ball=%v", w.Score, w.Phase, w.Ball.Pos)
	}
	for range 60 {
		w.Step(nil)
	}
	if b := w.Ball.Pos; b.X < W || b.X > W+GoalDepth || b.Y < H/2-GoalHalf {
		t.Fatalf("ball escaped the net: %v", w.Ball.Pos)
	}
	clock := w.Clock
	for i := 0; w.Phase == Scored && i < goalPause; i++ {
		w.Step(nil)
	}
	if w.Phase != Playing || w.Ball.Pos != (Vec{W / 2, H / 2}) || w.Clock != clock {
		t.Fatalf("bad restart: phase=%v ball=%v clock %d->%d", w.Phase, w.Ball.Pos, clock, w.Clock)
	}
	// the side that conceded kicks off, so its player is nearest the ball
	if w.Players[1].Pos.Dist(w.Ball.Pos) > w.Players[0].Pos.Dist(w.Ball.Pos) {
		t.Fatal("conceding team should kick off")
	}
}

func TestWideShotBouncesOffTheWall(t *testing.T) {
	w := New(1, []int{0})
	shootFrom(w, Vec{80, 10}, Vec{1, 0})
	for range 60 {
		w.Step(nil)
	}
	if w.Score != [2]int{} || (w.Ball.Owner != 0 && w.Ball.Pos.X > W-10) {
		t.Fatalf("wide shot should come back: score=%v ball=%v", w.Score, w.Ball.Pos)
	}
}

func TestPost(t *testing.T) {
	w := New(1, []int{0})
	// set the ball rolling by hand, a real shot would be pulled inside
	w.Ball = Ball{Pos: Vec{80, H/2 - GoalHalf}, Vel: Vec{2, 0}, Owner: -1, Last: 0}
	hit := false
	for range 40 {
		w.Step(nil)
		hit = hit || has(w.Events, Post)
	}
	if !hit || w.Score != [2]int{} {
		t.Fatalf("expected the post: hit=%v score=%v", hit, w.Score)
	}
}

func TestFullTime(t *testing.T) {
	w := New(1, []int{0, 1})
	w.Length = 120
	for range 200 {
		w.Step(nil)
	}
	if w.Phase != FullTime || w.Clock != 120 {
		t.Fatalf("phase=%v clock=%d", w.Phase, w.Clock)
	}
}
