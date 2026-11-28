package sim

import "testing"

func TestMatchLineUp(t *testing.T) {
	w := NewMatch(1)
	if len(w.Players) != 10 {
		t.Fatalf("want 10 players, got %d", len(w.Players))
	}
	for i, p := range w.Players {
		own := p.Pos.X < W/2
		if p.Team == 1 {
			own = p.Pos.X > W/2
		}
		if !own {
			t.Fatalf("player %d lines up in the wrong half: %v", i, p.Pos)
		}
	}
	if n := w.Nearest(0, w.Ball.Pos, true); w.Players[n].Role != Forward {
		t.Fatalf("a forward should kick off, got role %v", w.Players[n].Role)
	}
}

func TestPassFindsTheTeamMate(t *testing.T) {
	w := New(1, []int{0, 0})
	w.Players[0].Pos, w.Players[1].Pos = Vec{30, 28}, Vec{50, 36}
	w.Ball = Ball{Pos: Vec{31.5, 28}, Owner: 0, Last: 0}
	// facing straight right, the mate is ~22 degrees off
	w.Step([]Action{{Move: Vec{1, 0}, Pass: true}})
	for range 60 {
		w.Step(nil)
		if w.Ball.Owner == 1 {
			return
		}
	}
	t.Fatalf("pass never arrived: ball %v", w.Ball.Pos)
}

func TestTackleWinsTheBall(t *testing.T) {
	w := New(1, []int{0, 1})
	w.Players[0].Pos, w.Players[1].Pos = Vec{30, 28}, Vec{36, 28}
	w.Players[1].Facing = Vec{-1, 0}
	w.Ball = Ball{Pos: Vec{34.5, 28}, Owner: 1, Last: 1}
	w.Step([]Action{{Move: Vec{1, 0}, Tackle: true}})
	won := false
	for range slideTicks {
		w.Step(nil)
		won = won || has(w.Events, Tackle)
	}
	if !won || w.Ball.Owner == 1 || w.Stats[0].Tackles != 1 {
		t.Fatalf("tackle failed: won=%v owner=%d", won, w.Ball.Owner)
	}
	if !w.Players[0].Sliding() {
		t.Fatal("tackler should still be on the ground")
	}
}

func TestKeeperStopsAStraightShot(t *testing.T) {
	w := NewMatch(1)
	// team 0 forward shoots from 25 out, straight at the keeper
	w.Players[4].Pos = Vec{75, H / 2}
	w.Players[4].Facing = Vec{1, 0}
	w.Ball = Ball{Pos: Vec{76.5, H / 2}, Owner: 4, Last: 4}
	acts := make([]Action, 10)
	acts[4] = Action{Shoot: true}
	w.Step(acts)
	saved := false
	for range 60 {
		w.Step(nil)
		saved = saved || has(w.Events, Save)
	}
	if !saved || w.Score != [2]int{} {
		t.Fatalf("keeper should have saved it: saved=%v score=%v", saved, w.Score)
	}
}

func TestShotIsPulledInsideThePosts(t *testing.T) {
	w := New(1, []int{0})
	// diagonal from the edge of the box would miss without help
	shootFrom(w, Vec{80, H/2 - 12}, Vec{1, 1})
	for range 60 {
		w.Step(nil)
	}
	if w.Score != [2]int{1, 0} {
		t.Fatalf("assisted shot missed: ball %v", w.Ball.Pos)
	}
}
