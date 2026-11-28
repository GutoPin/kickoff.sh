package input

import "testing"

func TestTapHoldsUntilRepeatsCouldStart(t *testing.T) {
	var s State
	s.Press("d", 0)
	if a := s.Action(FirstHold - 1); a.Move.X != 1 {
		t.Fatalf("still inside the first hold, got %v", a.Move)
	}
	if a := s.Action(FirstHold); a.Move.X != 0 {
		t.Fatalf("tap should have run out, got %v", a.Move)
	}
}

func TestRepeatsKeepItGoing(t *testing.T) {
	var s State
	s.Press("d", 0)
	// os repeat starts at ~30 ticks then fires every 2
	last := 30
	for now := 30; now <= 200; now += 2 {
		s.Press("d", now)
		last = now
	}
	if a := s.Action(last + RepeatHold - 1); a.Move.X != 1 {
		t.Fatal("stopped while repeats were coming")
	}
	if a := s.Action(last + RepeatHold); a.Move.X != 0 {
		t.Fatal("kept going after repeats stopped")
	}
}

func TestOppositeTurnsAtOnce(t *testing.T) {
	var s State
	s.Press("d", 0)
	s.Press("a", 5)
	if a := s.Action(6); a.Move.X != -1 {
		t.Fatalf("want left, got %v", a.Move)
	}
}

func TestReleaseMode(t *testing.T) {
	var s State
	s.UseReleases()
	s.Press("w", 0)
	s.Press("d", 0)
	a := s.Action(1000)
	if a.Move.X <= 0 || a.Move.Y >= 0 {
		t.Fatalf("want up-right, got %v", a.Move)
	}
	s.Release("w")
	if a := s.Action(1001); a.Move.Y != 0 || a.Move.X != 1 {
		t.Fatalf("want right, got %v", a.Move)
	}
	s.Release("d")
	if a := s.Action(1002); a.Move.X != 0 {
		t.Fatalf("want still, got %v", a.Move)
	}
}

func TestButtonsFireOnce(t *testing.T) {
	var s State
	s.Press("k", 0)
	if !s.Action(0).Shoot {
		t.Fatal("no shot")
	}
	if s.Action(1).Shoot {
		t.Fatal("shot twice")
	}
}

func TestActionKeyDoesNotStopTheRun(t *testing.T) {
	var s State
	s.Press("d", 0)
	for now := 30; now <= 100; now += 2 {
		s.Press("d", now)
	}
	// space goes down: the terminal stops repeating d from here on
	s.Press("space", 101)
	if a := s.Action(101 + FirstHold - 1); a.Move.X != 1 {
		t.Fatalf("should still be running, got %v", a.Move)
	}
	if a := s.Action(101 + FirstHold); a.Move.X != 0 {
		t.Fatalf("should have stopped, got %v", a.Move)
	}
}
