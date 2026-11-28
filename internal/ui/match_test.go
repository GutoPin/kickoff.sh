package ui

import (
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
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
	if m.world.Ball.Owner != 0 {
		t.Fatalf("no ball, owner=%d", m.world.Ball.Owner)
	}
	t.Logf("key name %q", keyName(tea.KeyPressMsg{Code: 'k', Text: "k"}.Key()))
	press(m, 'k')
	run(m, 5)
	if m.world.Ball.Owner != -1 {
		t.Fatalf("k did not shoot, ball vel %v", m.world.Ball.Vel)
	}
}
