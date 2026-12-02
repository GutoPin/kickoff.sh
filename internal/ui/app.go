package ui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/GutoPin/kickoff.sh/internal/render"
	"github.com/GutoPin/kickoff.sh/internal/replay"
	"github.com/GutoPin/kickoff.sh/internal/sim"
)

type screen int

const (
	onMenu screen = iota
	onMatch
	onResult
	onTutorial
)

type tickMsg time.Time

func tick() tea.Cmd {
	return tea.Tick(step, func(t time.Time) tea.Msg { return tickMsg(t) })
}

// the whole program: a menu, a match and its result
type App struct {
	opts   Options
	screen screen
	cursor int
	match  *Match
	seat   *Seat // nil while only watching
	direct bool  // started straight into a match, so leaving it quits

	// err is what went wrong saving a recording, for main to report
	Err error
	// where the menu's settings are kept, "" to not keep them
	Config string

	cols, rows int
	releases   bool
	last       time.Time
	acc        time.Duration
	idle       int // ticks on the result screen
	anim       int // ticks on any screen
	lesson     *tutorial
	bells      int // how many of the match's bells have been rung
}

func NewApp(o Options) *App {
	a := &App{opts: o}
	if o.Demo {
		a.direct = true
		a.start()
	}
	return a
}

// open straight into a saved match
func NewReplay(o Options, rec *replay.Recording) *App {
	return &App{opts: o, direct: true, screen: onMatch, match: NewPlayback(o, rec)}
}

// remembering the settings is a nicety, so failing to is not an error
func (a *App) store() {
	if a.Config != "" {
		a.opts.Store(a.Config)
	}
}

func (a *App) start() {
	a.store()
	a.bells = 0
	a.match = NewMatch(a.opts)
	a.seat = nil
	if len(a.match.seats) > 0 {
		a.seat = a.match.seats[0]
		if a.releases {
			a.seat.Keys.UseReleases()
		}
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
			if a.seat != nil {
				a.seat.Keys.UseReleases()
			}
			if a.lesson != nil {
				a.lesson.keys.UseReleases()
			}
		}
	case tea.BlurMsg:
		if a.seat != nil {
			a.seat.Keys.Clear()
		}
		if a.lesson != nil {
			a.lesson.keys.Clear()
		}
	case tea.KeyReleaseMsg:
		if a.screen == onMatch && a.seat != nil {
			a.seat.Keys.Release(KeyName(msg.Key()))
		}
		if a.screen == onTutorial {
			a.lesson.keys.Release(KeyName(msg.Key()))
		}
	case tea.KeyPressMsg:
		return a.key(KeyName(msg.Key()), msg.Key().IsRepeat)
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
		if a.match != nil && a.match.Bells() != a.bells {
			a.bells = a.match.Bells()
			if a.opts.Sound {
				return a, tea.Batch(tick(), tea.Raw("\a"))
			}
		}
		return a, tick()
	}
	return a, nil
}

func (a *App) tick() {
	a.anim++
	switch a.screen {
	case onTutorial:
		a.lesson.tick()
	case onMatch:
		a.match.Tick()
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
		// a held p would flick the pause on and off
		if k == "p" && repeat {
			break
		}
		a.match.Press(a.seat, k)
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
	case onTutorial:
		if a.lesson.press(k, repeat) {
			a.screen = onMenu
		}
	case onMenu:
		if repeat && (k == "enter" || k == "space") {
			break
		}
		switch k {
		case "q", "esc":
			a.store()
			return a, tea.Quit
		case "up", "w":
			a.cursor = (a.cursor + len(menu) - 1) % len(menu)
		case "down", "s":
			a.cursor = (a.cursor + 1) % len(menu)
		case "left", "a":
			a.opts.Change(menu[a.cursor], -1)
		case "right", "d":
			a.opts.Change(menu[a.cursor], 1)
		case "enter", "space":
			switch menu[a.cursor] {
			case "play":
				a.opts.Demo = false
				a.start()
			case "watch a demo":
				a.opts.Demo = true
				a.start()
			case "how to play":
				a.lesson = newTutorial(0, a.releases)
				a.screen = onTutorial
			case "quit":
				a.store()
				return a, tea.Quit
			default:
				a.opts.Change(menu[a.cursor], 1)
			}
		}
	}
	return a, nil
}

// back to the menu, or out if there never was one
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

var menu = []string{"play", "how to play", "level", "your team", "rival", "pitch", "minutes", "language", "sound", "watch a demo", "quit"}

func (a *App) View() tea.View {
	switch {
	case a.cols == 0:
		return Screen("")
	case TooSmall(a.cols, a.rows):
		return Screen(hud.Render(Tr(a.opts.Lang, "terminal too small")))
	case a.screen == onMatch:
		return Screen(a.match.View(a.cols, a.rows, a.seat, a.releases))
	case a.screen == onResult:
		help := "r rematch · enter menu"
		if a.direct {
			help = "enter leave"
		}
		return Screen(Blocks(a.cols, a.rows, append(a.match.Result(a.cols), []string{"", Dim(Tr(a.opts.Lang, help))})...))
	}
	if a.screen == onTutorial {
		return Screen(a.lesson.view(a.cols, a.rows, a.opts))
	}
	return Screen(Blocks(a.cols, a.rows, a.menu()...))
}

func TooSmall(cols, rows int) bool { return cols < 40 || rows < 18 }

// a full screen view with everything the game asks of the terminal
func Screen(content string) tea.View {
	v := tea.NewView(content)
	v.AltScreen = true
	v.ReportFocus = true
	v.WindowTitle = "kickoff"
	v.KeyboardEnhancements.ReportEventTypes = true
	v.BackgroundColor = bg
	return v
}

func Dim(s string) string   { return dim.Render(s) }
func Bold(s string) string  { return bold.Render(s) }
func Gold(s string) string  { return gold.Render(s) }
func Plain(s string) string { return hud.Render(s) }

// a block of lines in the middle of the screen
func Centre(cols, rows int, lines ...string) string { return Blocks(cols, rows, lines) }

// blocks of lines, one under the other, each centred as a whole. it paints
// every cell itself, since not every terminal lets a program set the
// background colour.
func Blocks(cols, rows int, blocks ...[]string) string {
	var out []string
	pad := func(n int) string { return hud.Render(strings.Repeat(" ", max(n, 0))) }
	total := 0
	for _, b := range blocks {
		total += len(b)
	}
	for range max((rows-total)/2, 0) {
		out = append(out, pad(cols))
	}
	for _, b := range blocks {
		width := 0
		for _, l := range b {
			width = max(width, lipgloss.Width(l))
		}
		left := pad((cols - width) / 2)
		for _, l := range b {
			l = left + l
			out = append(out, l+pad(cols-lipgloss.Width(l)))
		}
	}
	for len(out) < rows {
		out = append(out, pad(cols))
	}
	return strings.Join(out, "\n")
}

// the name of the game as big as cols allows, or plain where it doesn't fit
func Logo(cols, rows int) []string {
	const name = "KICKOFF"
	t := render.Default
	k := 1
	if cols >= 2*render.TextWidth(name)+4 && rows >= 32 {
		k = 2
	}
	if render.TextWidth(name) > cols {
		return []string{gold.Render(name)}
	}
	return render.Title(name, k, t.Marker, t.Gold, t.Shade, t.Out)
}

func (a *App) menu() [][]string {
	tr := func(s string) string { return Tr(a.opts.Lang, s) }
	logo := Logo(a.cols, a.rows)
	var items []string
	for i, item := range menu {
		// padded by hand: %-12s counts bytes and the translations have accents
		name := strings.ToUpper(tr(item))
		name += strings.Repeat(" ", max(16-lipgloss.Width(name), 1))
		l := hud.Render("  " + name)
		if i == a.cursor {
			l = plate(render.Default.Marker, ">"+name)
		}
		if val := a.opts.Value(item); val != "" {
			l += dim.Render(" ‹ ") + val + dim.Render(" ›")
		}
		items = append(items, l)
	}
	foot := []string{dim.Render(tr("↑↓ move · ←→ change · enter pick"))}
	blocks := [][]string{logo}
	// the runners only where there is room to spare
	if spare := a.rows - len(logo) - len(items) - 1; spare >= 6 {
		wide := min(a.cols, 2*render.TextWidth("KICKOFF"))
		blocks = append(blocks, []string{""}, render.Attract(wide, 3, a.anim, a.opts.theme()), []string{""})
	}
	blocks = append(blocks, items)
	if a.rows-len(logo)-len(items) >= 8 {
		blocks = append(blocks, []string{""})
	}
	// in an arcade the machine always asks you to press something
	if a.anim/30%2 == 0 || a.cursor != 0 {
		return append(blocks, foot)
	}
	return append(blocks, []string{gold.Render(tr("press enter to play"))})
}

var controls = [][2]string{
	{"wasd / arrows", "move"},
	{"j", "pass where you face"},
	{"k", "shoot"},
	{"l", "slide tackle"},
	{"space", "sprint for a second"},
	{"p", "pause"},
	{"enter", "skip a goal replay"},
	{"esc", "back to the menu"},
	{"ctrl+c", "quit"},
}

// the keys, one per line
func Controls(lang string) []string {
	var lines []string
	for _, c := range controls {
		key := Tr(lang, c[0])
		lines = append(lines, key+strings.Repeat(" ", max(15-lipgloss.Width(key), 1))+Tr(lang, c[1]))
	}
	return lines
}

// the final score and the stats table
func (m *Match) Result(cols int) [][]string {
	w := m.world
	name := func(i int) string { return plate(m.theme.Teams[i], strings.ToUpper(m.TeamName(i))) }
	tr := func(s string) string { return Tr(m.opts.Lang, s) }
	verdict := tr("draw")
	if w.Score[0] != w.Score[1] {
		win := 0
		if w.Score[1] > w.Score[0] {
			win = 1
		}
		verdict = m.TeamName(win) + tr(" win")
	}
	score := fmt.Sprintf("%d - %d", w.Score[0], w.Score[1])
	big := []string{bold.Render(score)}
	if t := render.Default; render.TextWidth(score) <= cols {
		big = render.Title(score, 1, t.Marker, t.Gold, t.Shade, t.Out)
	}
	var lines []string
	stat := func(label string, h, aw any) {
		lines = append(lines, bold.Render(fmt.Sprintf("%5v", h))+dim.Render("  "+tr(label)+strings.Repeat(" ", max(12-lipgloss.Width(tr(label)), 1)))+bold.Render(fmt.Sprintf("%-5v", aw)))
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
	return [][]string{
		{gold.Render(strings.ToUpper(tr("full time"))) + dim.Render(" · "+verdict)},
		{""},
		big,
		{name(0) + hud.Render("  ") + name(1)},
		{""},
		lines,
	}
}
