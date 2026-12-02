package ui

import (
	"charm.land/lipgloss/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/GutoPin/kickoff.sh/internal/render"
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
	if a.screen != onMenu || !strings.Contains(a.View().Content, "HOW TO PLAY") {
		t.Fatal("should open on the menu")
	}
	press(a, "down") // how to play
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
	run(a, holdTicks)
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
	for i := 0; i < 10*60*sim.Hz && a.match == first; i++ {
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
	for i := 0; i < 10*60*sim.Hz && b.screen == onMatch; i++ {
		run(b, 1)
	}
	if b.match.world.Score != first.world.Score {
		t.Fatalf("playback ended %v, the match ended %v", b.match.world.Score, first.world.Score)
	}
}

func TestViewFitsAnySize(t *testing.T) {
	a := newApp(true)
	run(a, 10)
	for _, size := range [][2]int{{40, 18}, {80, 24}, {200, 60}, {10, 3}} {
		a.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		lines := strings.Split(a.View().Content, "\n")
		if len(lines) > size[1] {
			t.Fatalf("%dx%d: view is %d lines tall", size[0], size[1], len(lines))
		}
	}
}

func TestMenuAndControlsFitTheSmallestScreen(t *testing.T) {
	for _, lang := range []string{"en", "es", "pt"} {
		o := DefaultOptions()
		o.Lang = lang
		a := NewApp(o)
		a.Update(tea.WindowSizeMsg{Width: 40, Height: 18})
		a.lesson = newTutorial(0, false)
		for i := range len(lessons) + 2 {
			s := onMenu
			if i > 0 {
				s, a.lesson.page = onTutorial, i-1
				a.lesson.reset()
			}
			a.screen = s
			lines := strings.Split(a.View().Content, "\n")
			if len(lines) != 18 {
				t.Errorf("%s: screen %d is %d lines tall", lang, i, len(lines))
			}
			for _, l := range lines {
				if w := lipgloss.Width(l); w > 40 {
					t.Errorf("%s: screen %d is %d wide: %q", lang, i, w, l)
				}
			}
		}
		for _, c := range controls {
			if lang != "en" && Tr(lang, c[1]) == c[1] {
				t.Errorf("%s: %q is not translated", lang, c[1])
			}
		}
	}
}

// the scenes have to keep showing what they say they show
func TestLessonsDoWhatTheySay(t *testing.T) {
	for i, l := range lessons {
		tu := newTutorial(i, false)
		for range l.ticks - 1 {
			tu.tick()
			if tu.nice > 0 {
				break
			}
		}
		if tu.nice == 0 {
			t.Errorf("%s: the scene ends before it happens", l.name)
		}
		if l.name == "pass" {
			for range 60 {
				tu.tick()
			}
			if o := tu.world.Ball.Owner; o != 1 {
				t.Errorf("the pass did not arrive, owner %d", o)
			}
		}
	}
}

func TestTutorialKeys(t *testing.T) {
	a := NewApp(DefaultOptions())
	a.cursor = slices.Index(menu, "how to play")
	a.key("enter", false)
	if a.screen != onTutorial || a.lesson.yours {
		t.Fatal("should open showing the first lesson")
	}
	// a game key takes the player over
	a.key("d", false)
	x := a.lesson.world.Players[0].Pos.X
	for range 20 {
		a.tick()
	}
	if !a.lesson.yours || a.lesson.world.Players[0].Pos.X <= x {
		t.Fatal("d should run the player to the right")
	}
	for range len(lessons) {
		a.key("enter", false)
	}
	if a.screen != onTutorial || a.lesson.yours {
		t.Fatal("the last page lists the keys")
	}
	a.key("backspace", false)
	if a.lesson.page != len(lessons)-1 {
		t.Fatalf("backspace went to page %d", a.lesson.page)
	}
	a.key("esc", false)
	if a.screen != onMenu {
		t.Fatal("esc should leave")
	}
}

func TestKickoffWaitsInFormation(t *testing.T) {
	m := NewMatch(DefaultOptions())
	if m.seats[0].player < 0 {
		t.Fatal("no player marked while waiting")
	}
	for range holdTicks - goTicks - 1 {
		m.Press(m.seats[0], "k")
		m.Tick()
	}
	w := m.world
	if w.Tick != 0 || w.Clock != 0 {
		t.Fatalf("play started early: tick %d", w.Tick)
	}
	for i, p := range w.Players {
		if side := p.Pos.X - sim.W/2; side*sim.Attack(p.Team) > 0 {
			t.Errorf("player %d starts in the other half", i)
		}
	}
	if w.Ball.Pos != (sim.Vec{X: sim.W / 2, Y: sim.H / 2}) {
		t.Fatalf("ball at %v", w.Ball.Pos)
	}
	// shooting before the whistle must not have queued a shot
	if a := m.seats[0].Keys.Action(0); a.Shoot {
		t.Fatal("a key from before the kickoff got through")
	}
	// nobody moves until the human does, or takes too long
	for range goTicks + waitTicks/2 {
		m.Tick()
	}
	if w.Tick != 0 {
		t.Fatal("the rival did not wait for the kickoff")
	}
	m.Press(m.seats[0], "d")
	if m.Tick(); w.Tick != 1 {
		t.Fatal("a key should take the kickoff")
	}
	idle := NewMatch(DefaultOptions())
	for range holdTicks + waitTicks + 1 {
		idle.Tick()
	}
	if idle.world.Tick == 0 {
		t.Fatal("the match never starts without a key")
	}
	// after a goal everybody waits again
	m.hold, w.Phase = 0, sim.Playing
	for w.Phase != sim.Scored {
		w.Ball = sim.Ball{Pos: sim.Vec{X: 99, Y: 28}, Vel: sim.Vec{X: 2}, Owner: -1, Last: 4}
		m.Tick()
	}
	for m.frames == nil {
		m.Tick()
	}
	m.Press(nil, "enter")
	if m.hold != holdTicks || m.world.Phase != sim.Playing {
		t.Fatalf("after the replay: hold %d phase %v", m.hold, m.world.Phase)
	}
}

func TestHeldDirectionTakesTheKickoff(t *testing.T) {
	m := NewMatch(DefaultOptions())
	m.seats[0].Keys.UseReleases()
	m.Press(m.seats[0], "d")
	for range holdTicks + 1 {
		m.Tick()
	}
	if m.world.Tick == 0 {
		t.Fatal("d was held down all along and the match did not start")
	}
}

func TestResultFits(t *testing.T) {
	for _, lang := range []string{"en", "es", "pt"} {
		o := DefaultOptions()
		o.Lang = lang
		m := NewMatch(o)
		m.world.Score = [2]int{12, 10}
		for _, size := range [][2]int{{40, 18}, {80, 24}} {
			help := []string{"", Dim("enter back to the room · esc leave")}
			out := strings.Split(Blocks(size[0], size[1], append(m.Result(size[0]), help)...), "\n")
			if len(out) != size[1] {
				t.Errorf("%s at %v: %d lines", lang, size, len(out))
			}
			for _, l := range out {
				if w := lipgloss.Width(l); w != size[0] {
					t.Errorf("%s at %v: %d wide: %q", lang, size, w, l)
				}
			}
		}
	}
}

func TestBannersCanBeWritten(t *testing.T) {
	for _, lang := range []string{"en", "es", "pt"} {
		for _, s := range []string{"GOAL", "REPLAY", "READY", "GO!", "PAUSED", "FULL TIME", "NICE!"} {
			b := Tr(lang, s)
			if !render.CanWrite(b) || render.TextWidth(b) > 80 {
				t.Errorf("%s: %q can't be written in 80 columns", lang, b)
			}
		}
	}
}

func TestPauseStopsTheClock(t *testing.T) {
	m := NewMatch(DefaultOptions())
	m.hold = 0
	m.Press(m.seats[0], "p")
	for range 30 {
		m.Tick()
	}
	if m.world.Tick != 0 {
		t.Fatal("a paused match kept going")
	}
	m.Press(m.seats[0], "p")
	m.Tick()
	if m.world.Tick != 1 {
		t.Fatal("the match did not resume")
	}
	// with other people in it there is nothing to pause
	on := NewOnline(DefaultOptions())
	on.hold = 0
	on.Press(on.Sit(0), "p")
	on.Tick()
	if on.world.Tick != 1 {
		t.Fatal("an online match paused")
	}
}

func TestGoalIsCelebrated(t *testing.T) {
	o := DefaultOptions()
	o.Demo, o.Seed, o.Lang = true, 1, "es"
	m := NewMatch(o)
	for m.world.Phase != sim.Scored {
		m.Tick()
		if m.world.Phase == sim.FullTime {
			t.Skip("no goal with this seed")
		}
	}
	if m.Bells() != 1 {
		t.Fatalf("a goal should ring once, got %d", m.Bells())
	}
	scored := m.world.Tick
	// the banner paints gold pixels the plain pitch doesn't have
	gold := "255;210;63"
	with := strings.Count(m.View(120, 40, nil, false), gold)
	m.replayAt = -1
	if without := strings.Count(m.View(120, 40, nil, false), gold); with <= without {
		t.Fatalf("no banner: %d gold cells with, %d without", with, without)
	}
	// the replay is the build up, not the ball lying in the net
	m.replayAt = scored + replayDelay
	for m.frames == nil {
		m.Tick()
	}
	at := 0
	for i, f := range m.frames {
		if f.Tick == scored {
			at = i
		}
	}
	if at < len(m.frames)*2/3 {
		t.Fatalf("the goal is frame %d of %d, too early in the replay", at, len(m.frames))
	}
}

func TestNarrowScreenKeepsTheKeyMode(t *testing.T) {
	for _, lang := range []string{"en", "es", "pt"} {
		o := DefaultOptions()
		o.Lang = lang
		m := NewMatch(o)
		lines := strings.Split(m.View(80, 24, m.seats[0], false), "\n")
		if last := lines[len(lines)-1]; !strings.Contains(last, "keys: repeat") {
			t.Errorf("%s: the mode fell off an 80 column screen: %q", lang, last)
		}
	}
}

func TestSettingsSurviveARestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "kickoff", "config.json")
	a := NewApp(DefaultOptions())
	a.Config = path
	a.opts.Change("language", 1)
	a.opts.Change("your team", 2)
	a.opts.Change("sound", 1)
	a.opts.Seed, a.opts.Record = 9, "x.kickoff"
	a.store()

	got := DefaultOptions()
	got.Load(path)
	if got.Lang != "es" || got.Home != 2 || got.Sound || got.Seed != 0 || got.Record != "" {
		t.Fatalf("loaded %+v", got)
	}
	// a file somebody broke by hand is ignored, not obeyed
	os.WriteFile(path, []byte(`{"home": 99, "away": 1, "lang": "es"}`), 0o644)
	bad := DefaultOptions()
	bad.Load(path)
	if bad != DefaultOptions() {
		t.Fatalf("took settings from a broken file: %+v", bad)
	}
}

func TestEveryScreenIsTranslated(t *testing.T) {
	var keys []string
	for k := range text["es"] {
		keys = append(keys, k)
	}
	for _, lang := range []string{"es", "pt"} {
		if len(text[lang]) != len(keys) {
			t.Errorf("%s has %d strings, es has %d", lang, len(text[lang]), len(keys))
		}
		for _, k := range keys {
			if _, ok := text[lang][k]; !ok {
				t.Errorf("%s is missing %q", lang, k)
			}
		}
	}
	// every menu item and every string the code asks for has to be a key
	for _, item := range menu {
		if _, ok := text["es"][item]; !ok {
			t.Errorf("menu item %q has no translation", item)
		}
	}
	o := DefaultOptions()
	o.Lang = "es"
	a := NewApp(o)
	a.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	if !strings.Contains(a.View().Content, "JUGAR") {
		t.Fatal("the menu is not in spanish")
	}
}
