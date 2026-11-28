package ui

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/GutoPin/kickoff.sh/internal/replay"
	"github.com/GutoPin/kickoff.sh/internal/sim"
)

func press(a *App, key string) {
	msg := tea.KeyPressMsg{Code: []rune(key)[0], Text: key}
	switch key {
	case "enter":
		msg = tea.KeyPressMsg{Code: tea.KeyEnter}
	case "esc":
		msg = tea.KeyPressMsg{Code: tea.KeyEscape}
	case "down":
		msg = tea.KeyPressMsg{Code: tea.KeyDown}
	case "right":
		msg = tea.KeyPressMsg{Code: tea.KeyRight}
	}
	a.Update(msg)
}

func run(a *App, ticks int) {
	if a.last.IsZero() {
		a.Update(tickMsg(time.Unix(0, 0)))
	}
	for range ticks {
		a.Update(tickMsg(a.last.Add(step)))
	}
}

func newApp(demo bool) *App {
	o := DefaultOptions()
	o.Seed, o.Demo = 1, demo
	a := NewApp(o)
	a.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	return a
}

func TestMenuStartsAMatch(t *testing.T) {
	a := newApp(false)
	if a.screen != onMenu || !strings.Contains(a.View().Content, "kickoff.sh") {
		t.Fatal("should open on the menu")
	}
	press(a, "down") // level
	press(a, "right")
	if a.opts.Level != 2 {
		t.Fatalf("level did not change: %v", a.opts.Level)
	}
	press(a, "down") // your team
	for range len(Teams) {
		press(a, "right")
		if a.opts.Home == a.opts.Away {
			t.Fatal("both teams ended up in the same shirt")
		}
	}
	a.cursor = 0
	press(a, "enter")
	if a.screen != onMatch || a.match.watching() {
		t.Fatal("enter on play should start a match for the human")
	}
	press(a, "esc")
	if a.screen != onMenu {
		t.Fatal("esc should go back to the menu")
	}
}

func TestShootKey(t *testing.T) {
	a := newApp(false)
	press(a, "enter")
	m := a.match
	press(a, "d")
	run(a, 25)
	if m.world.Ball.Owner != a.seat.player {
		t.Fatalf("no ball, owner=%d human=%d", m.world.Ball.Owner, a.seat.player)
	}
	press(a, "k")
	run(a, 5)
	if m.world.Ball.Owner == a.seat.player {
		t.Fatal("k did not shoot")
	}
}

func TestControlFollowsTheBall(t *testing.T) {
	m := NewOnline(DefaultOptions())
	a, b := m.Sit(0), m.Sit(0)
	w := m.world
	m.assign()
	if w.Players[a.player].Role != sim.Forward || a.player == b.player || b.player < 0 {
		t.Fatalf("kickoff: seats got players %d and %d", a.player, b.player)
	}
	// ball rolls back to a defender: one seat should move to him, not to the keeper
	w.Ball.Pos = w.Players[1].Pos.Add(sim.Vec{X: 3})
	m.assign()
	if a.player != 1 && b.player != 1 {
		t.Fatalf("nobody took defender 1: %d %d", a.player, b.player)
	}
	w.Ball.Pos = w.Players[0].Pos.Add(sim.Vec{X: 3})
	m.assign()
	if w.Players[a.player].Role == sim.Keeper || w.Players[b.player].Role == sim.Keeper {
		t.Fatal("control jumped to the keeper without the ball")
	}
	m.Stand(a)
	if len(m.seats) != 1 || m.seats[0] != b {
		t.Fatal("standing up should free the seat")
	}
}

func TestTeamMatesKeepTheirOwnPlayers(t *testing.T) {
	m := NewOnline(DefaultOptions())
	a, b := m.Sit(0), m.Sit(0)
	w := m.world
	m.assign()
	// the ball goes to the player b is driving: a must not take him over
	mine := b.player
	w.Ball.Owner, w.Ball.Pos = mine, w.Players[mine].Pos
	m.assign()
	if b.player != mine || a.player == mine {
		t.Fatalf("b had player %d with the ball, now a=%d b=%d", mine, a.player, b.player)
	}
}

// a whole demo match: goals get replayed, the result shows up, the next one starts
func TestDemoRunsThroughReplayAndResult(t *testing.T) {
	a := newApp(true)
	a.opts.Minutes = 0
	a.opts.Record = filepath.Join(t.TempDir(), "demo.kickoff")
	a.start()
	first := a.match
	sawReplay, sawResult := false, false
	for i := 0; i < 4*60*sim.Hz && a.match == first; i++ {
		run(a, 1)
		if first.frames != nil {
			sawReplay = true
			if !strings.Contains(a.View().Content, "REPLAY") {
				t.Fatal("replay is not labelled")
			}
		}
		if a.screen == onResult {
			sawResult = true
			if !strings.Contains(a.View().Content, "possession") {
				t.Fatal("result has no stats")
			}
		}
	}
	goals := first.world.Score[0] + first.world.Score[1]
	if goals > 0 && !sawReplay {
		t.Fatalf("%d goals and no replay", goals)
	}
	if !sawResult || a.match == first {
		t.Fatalf("demo should show the result and start again: result=%v", sawResult)
	}
	rec, err := replay.Load(a.opts.Record)
	if err != nil || len(rec.Actions) == 0 {
		t.Fatalf("match was not recorded: %v", err)
	}
	// watching it back ends on the same score
	b := NewReplay(DefaultOptions(), rec)
	b.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	for i := 0; i < 4*60*sim.Hz && b.screen == onMatch; i++ {
		run(b, 1)
	}
	if b.match.world.Score != first.world.Score {
		t.Fatalf("playback ended %v, the match ended %v", b.match.world.Score, first.world.Score)
	}
}

func TestViewFitsAnySize(t *testing.T) {
	a := newApp(true)
	run(a, 10)
	for _, size := range [][2]int{{40, 12}, {80, 24}, {200, 60}, {10, 3}} {
		a.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		lines := strings.Split(a.View().Content, "\n")
		if len(lines) > size[1] {
			t.Fatalf("%dx%d: view is %d lines tall", size[0], size[1], len(lines))
		}
	}
}
