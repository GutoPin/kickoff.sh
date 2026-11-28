package ui

import (
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/GutoPin/kickoff.sh/internal/sim"
)

func press(m *Match, code rune) {
	m.Update(tea.KeyPressMsg{Code: code, Text: string(code)})
}

func run(m *Match, ticks int) {
	t0 := m.last
	if t0.IsZero() {
		t0 = time.Unix(0, 0)
		m.Update(tickMsg(t0))
	}
	for i := 1; i <= ticks; i++ {
		m.Update(tickMsg(t0.Add(time.Duration(i) * step)))
	}
}

func TestShootKey(t *testing.T) {
	m := NewMatch(1)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	press(m, 'd')
	run(m, 30)
	if m.world.Ball.Owner != m.human {
		t.Fatalf("no ball, owner=%d human=%d", m.world.Ball.Owner, m.human)
	}
	press(m, 'k')
	run(m, 5)
	if m.world.Ball.Owner != -1 {
		t.Fatalf("k did not shoot, ball vel %v", m.world.Ball.Vel)
	}
}

func TestControlFollowsTheBall(t *testing.T) {
	w := sim.NewMatch(1)
	fwd := pickHuman(w, 0, -1)
	if w.Players[fwd].Role != sim.Forward {
		t.Fatalf("kickoff should start on the forward, got %v", w.Players[fwd].Role)
	}
	// ball rolls back to a defender: control should move, and not to the keeper
	w.Ball.Pos = w.Players[1].Pos.Add(sim.Vec{X: 3})
	if got := pickHuman(w, 0, fwd); got != 1 {
		t.Fatalf("want defender 1, got %d", got)
	}
	w.Ball.Pos = w.Players[0].Pos.Add(sim.Vec{X: 3})
	if got := pickHuman(w, 0, 1); w.Players[got].Role == sim.Keeper {
		t.Fatal("control jumped to the keeper without the ball")
	}
}
