package ui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/GutoPin/kickoff.sh/internal/ai"
	"github.com/GutoPin/kickoff.sh/internal/narrate"
	"github.com/GutoPin/kickoff.sh/internal/replay"
	"github.com/GutoPin/kickoff.sh/internal/sim"
)

type screen int

const (
	onMenu screen = iota
	onMatch
	onResult
)

type tickMsg time.Time

func tick() tea.Cmd {
	return tea.Tick(step, func(t time.Time) tea.Msg { return tickMsg(t) })
}

// app is the whole program: a menu, a match and its result.
type App struct {
	opts   Options
	screen screen
	cursor int
	match  *Match
	direct bool // started straight into a match, so leaving it quits

	// err is what went wrong saving a recording, for main to report
	Err error

	cols, rows int
	releases   bool
	last       time.Time
	acc        time.Duration
	idle       int // ticks on the result screen
}

func NewApp(o Options) *App {
	a := &App{opts: o}
	if o.Demo {
		a.direct = true
		a.start()
	}
	return a
}

// newReplay opens straight into a saved match.
func NewReplay(o Options, rec *replay.Recording) *App {
	return &App{opts: o, direct: true, screen: onMatch, match: NewPlayback(o, rec)}
}

func (a *App) start() {
	a.match = NewMatch(a.opts)
	if a.releases {
		a.match.keys.UseReleases()
	}
	a.screen, a.idle = onMatch, 0
}

func (a *App) Init() tea.Cmd { return tick() }

func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.cols, a.rows = msg.Width, msg.Height
	case tea.KeyboardEnhancementsMsg:
		if msg.SupportsEventTypes() {
			a.releases = true
			if a.match != nil {
				a.match.keys.UseReleases()
			}
		}
	case tea.BlurMsg:
		if a.match != nil {
			a.match.keys.Clear()
		}
	case tea.KeyReleaseMsg:
		if a.screen == onMatch {
			a.match.keys.Release(keyName(msg.Key()))
		}
	case tea.KeyPressMsg:
		return a.key(keyName(msg.Key()), msg.Key().IsRepeat)
	case tickMsg:
		now := time.Time(msg)
		if !a.last.IsZero() {
			// a long stall (suspend, slow terminal) shouldn't fast forward the match
			a.acc += min(now.Sub(a.last), 100*time.Millisecond)
		}
		a.last = now
		for ; a.acc >= step; a.acc -= step {
			a.tick()
		}
		return a, tick()
	}
	return a, nil
}

func (a *App) tick() {
	switch a.screen {
	case onMatch:
		a.match.tick()
		if a.match.Done() {
			a.Err = a.match.Save()
			a.screen, a.idle = onResult, 0
		}
	case onResult:
		// a demo keeps going on its own
		if a.idle++; a.opts.Demo && a.idle > 5*sim.Hz {
			a.opts.Seed++
			a.start()
		}
	}
}

func (a *App) key(k string, repeat bool) (tea.Model, tea.Cmd) {
	if k == "ctrl+c" {
		return a, tea.Quit
	}
	switch a.screen {
	case onMatch:
		if k == "esc" || (k == "q" && a.match.watching()) {
			return a.leave()
		}
		a.match.press(k)
	case onResult:
		switch k {
		case "enter", "space", "esc", "q":
			return a.leave()
		case "r":
			if !a.direct {
				a.opts.Seed++
				a.start()
			}
		}
	case onMenu:
		if repeat && (k == "enter" || k == "space") {
			break
		}
		switch k {
		case "q", "esc":
			return a, tea.Quit
		case "up", "w":
			a.cursor = (a.cursor + len(menu) - 1) % len(menu)
		case "down", "s":
			a.cursor = (a.cursor + 1) % len(menu)
		case "left", "a":
			a.change(-1)
		case "right", "d":
			a.change(1)
		case "enter", "space":
			switch menu[a.cursor] {
			case "play":
				a.opts.Demo = false
				a.start()
			case "watch a demo":
				a.opts.Demo = true
				a.start()
			case "quit":
				return a, tea.Quit
			default:
				a.change(1)
			}
		}
	}
	return a, nil
}

// leave goes back to the menu, or out if there never was one.
func (a *App) leave() (tea.Model, tea.Cmd) {
	if a.screen == onMatch && a.match.world.Phase == sim.FullTime {
		a.Err = a.match.Save()
	}
	if a.direct {
		return a, tea.Quit
	}
	a.opts.Demo = false
	a.opts.Seed++
	a.screen = onMenu
	return a, nil
}

var menu = []string{"play", "level", "your team", "rival", "pitch", "minutes", "commentary", "watch a demo", "quit"}

var langNames = map[string]string{"en": "english", "es": "español", "pt": "português"}

func cycle(v, by, n int) int { return (v + by + n) % n }

func (a *App) change(by int) {
	o := &a.opts
	switch menu[a.cursor] {
	case "level":
		o.Level = ai.Level(cycle(int(o.Level), by, len(ai.Levels)))
	case "your team":
		// two teams in the same shirt would be unplayable
		if o.Home = cycle(o.Home, by, len(Teams)); o.Home == o.Away {
			o.Home = cycle(o.Home, by, len(Teams))
		}
	case "rival":
		if o.Away = cycle(o.Away, by, len(Teams)); o.Away == o.Home {
			o.Away = cycle(o.Away, by, len(Teams))
		}
	case "pitch":
		o.Pitch = cycle(o.Pitch, by, len(pitches))
	case "minutes":
		o.Minutes = cycle(o.Minutes, by, len(minutes))
	case "commentary":
		for i, l := range narrate.Langs {
			if l == o.Lang {
				o.Lang = narrate.Langs[cycle(i, by, len(narrate.Langs))]
				break
			}
		}
	}
}

func (a *App) value(item string) string {
	o := a.opts
	team := func(i int) string {
		return bold.Foreground(lipgloss.Color(Teams[i].Colour.String())).Render("■ " + Teams[i].Name)
	}
	switch item {
	case "level":
		return bold.Render(ai.Levels[o.Level])
	case "your team":
		return team(o.Home)
	case "rival":
		return team(o.Away)
	case "pitch":
		return bold.Foreground(lipgloss.Color(pitches[o.Pitch].Grass)).Render("■ ") + bold.Render(pitches[o.Pitch].Name)
	case "minutes":
		return bold.Render(fmt.Sprint(minutes[o.Minutes]))
	case "commentary":
		return bold.Render(langNames[o.Lang])
	}
	return ""
}

func (a *App) View() tea.View {
	v := tea.NewView("")
	v.AltScreen = true
	v.ReportFocus = true
	v.WindowTitle = "kickoff"
	v.KeyboardEnhancements.ReportEventTypes = true
	v.BackgroundColor = bg
	switch {
	case a.cols == 0:
	case a.cols < 40 || a.rows < 12:
		v.SetContent(hud.Render("terminal too small"))
	case a.screen == onMatch:
		v.SetContent(a.match.view(a.cols, a.rows, a.releases))
	case a.screen == onResult:
		v.SetContent(a.centre(a.result()))
	default:
		v.SetContent(a.centre(a.menu()))
	}
	return v
}

// centre paints the whole screen itself, since not every terminal lets a
// program set the background colour.
func (a *App) centre(s string) string {
	lines := strings.Split(s, "\n")
	blank := hud.Render(strings.Repeat(" ", a.cols))
	left := hud.Render(strings.Repeat(" ", max((a.cols-lipgloss.Width(lines[0]))/2, 0)))
	top := max((a.rows-len(lines))/2, 0)
	out := make([]string, 0, a.rows)
	for range top {
		out = append(out, blank)
	}
	for _, l := range lines {
		l = left + l
		out = append(out, l+hud.Render(strings.Repeat(" ", max(a.cols-lipgloss.Width(l), 0))))
	}
	for len(out) < a.rows {
		out = append(out, blank)
	}
	return strings.Join(out, "\n")
}

// rows pads every line to the same width so the block has one background.
func rows(width int, lines ...string) string {
	for i, l := range lines {
		lines[i] = l + hud.Render(strings.Repeat(" ", max(width-lipgloss.Width(l), 0)))
	}
	return strings.Join(lines, "\n")
}

func (a *App) menu() string {
	const width = 34
	lines := []string{
		gold.Render("▄▀ ") + bold.Render("kickoff.sh"),
		dim.Render("five a side in your terminal"),
		"",
	}
	for i, item := range menu {
		mark, label := hud.Render("  "), hud.Render(fmt.Sprintf("%-12s", item))
		if i == a.cursor {
			mark, label = gold.Render("> "), bold.Render(fmt.Sprintf("%-12s", item))
		}
		l := mark + label
		if val := a.value(item); val != "" {
			l += dim.Render("‹ ") + val + dim.Render(" ›")
		}
		lines = append(lines, l)
	}
	lines = append(lines, "", dim.Render("↑↓ move · ←→ change · enter pick"))
	return rows(width, lines...)
}

func (a *App) result() string {
	const width = 34
	m := a.match
	w := m.world
	name := func(i int) string {
		return bold.Foreground(lipgloss.Color(m.theme.Teams[i].String())).Render(m.teamName(i))
	}
	verdict := "draw"
	if w.Score[0] != w.Score[1] {
		win := 0
		if w.Score[1] > w.Score[0] {
			win = 1
		}
		verdict = m.teamName(win) + " win"
	}
	lines := []string{
		gold.Render("full time") + dim.Render(" · "+verdict),
		"",
		name(0) + bold.Render(fmt.Sprintf("  %d - %d  ", w.Score[0], w.Score[1])) + name(1),
		"",
	}
	stat := func(label string, h, aw any) {
		lines = append(lines, bold.Render(fmt.Sprintf("%5v", h))+dim.Render(fmt.Sprintf("  %-12s", label))+bold.Render(fmt.Sprintf("%-5v", aw)))
	}
	s := w.Stats
	poss := 50
	if t := s[0].Possession + s[1].Possession; t > 0 {
		poss = (100*s[0].Possession + t/2) / t
	}
	stat("possession", fmt.Sprint(poss, "%"), fmt.Sprint(100-poss, "%"))
	stat("shots", s[0].Shots, s[1].Shots)
	stat("passes", s[0].Passes, s[1].Passes)
	stat("tackles", s[0].Tackles, s[1].Tackles)
	stat("saves", s[0].Saves, s[1].Saves)
	help := "r rematch · enter menu"
	if a.direct {
		help = "enter leave"
	}
	lines = append(lines, "", dim.Render(help))
	return rows(width, lines...)
}
