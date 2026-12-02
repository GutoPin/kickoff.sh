package server

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/GutoPin/kickoff.sh/internal/ui"
)

type frameMsg struct{}

// sessions only redraw. the match itself runs in the room.
func frame() tea.Cmd {
	return tea.Tick(time.Second/30, func(time.Time) tea.Msg { return frameMsg{} })
}

var lobby = []string{"new room, 1 v 1", "new room, 2 v 2", "join a room", "leave"}

// one person's screen: the lobby, then a room
type session struct {
	hub  *Hub
	me   *Member
	room *Room

	cursor     int
	typing     bool // entering a room code
	code       string
	note       string // why the last thing didn't work
	mute       bool
	bells      int // how many of the match's bells have been rung
	heard      *ui.Match
	cols, rows int
}

func newSession(h *Hub, name string) *session {
	return &session{hub: h, me: &Member{Name: cleanName(name), Team: Watching}}
}

// names come from strangers and end up on other people's terminals
func cleanName(s string) string {
	var b strings.Builder
	for _, r := range s {
		ok := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_'
		if ok && b.Len() < 12 {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "guest"
	}
	return b.String()
}

func (s *session) Init() tea.Cmd { return frame() }

func (s *session) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case frameMsg:
		// ring for goals the room's match scored since the last frame
		ring := false
		s.locked(func() {
			n := 0
			var m *ui.Match
			if s.room != nil && s.room.match != nil {
				m, n = s.room.match, s.room.match.Bells()
			}
			// somebody who walks in mid match doesn't get the goals he missed
			if m != s.heard {
				s.heard, s.bells = m, n
			}
			ring, s.bells = n > s.bells && !s.mute, n
		})
		if ring {
			return s, tea.Batch(frame(), tea.Raw("\a"))
		}
		return s, frame()
	case tea.WindowSizeMsg:
		s.cols, s.rows = msg.Width, msg.Height
	case tea.KeyboardEnhancementsMsg:
		if msg.SupportsEventTypes() {
			s.locked(func() {
				s.me.releases = true
				if s.me.Seat != nil {
					s.me.Seat.Keys.UseReleases()
				}
			})
		}
	case tea.BlurMsg:
		s.locked(func() {
			if s.me.Seat != nil {
				s.me.Seat.Keys.Clear()
			}
		})
	case tea.KeyReleaseMsg:
		s.locked(func() {
			if s.me.Seat != nil {
				s.me.Seat.Keys.Release(ui.KeyName(msg.Key()))
			}
		})
	case tea.KeyPressMsg:
		k := ui.KeyName(msg.Key())
		if k == "ctrl+c" {
			s.hub.Leave(s.me)
			return s, tea.Quit
		}
		if s.room == nil {
			return s.lobbyKey(k, msg.Key().IsRepeat)
		}
		s.roomKey(k, msg.Key().IsRepeat)
	}
	return s, nil
}

// run f holding the room's lock, or just run it when there is no room
func (s *session) locked(f func()) {
	if s.room != nil {
		s.room.mu.Lock()
		defer s.room.mu.Unlock()
	}
	f()
}

func (s *session) lobbyKey(k string, repeat bool) (tea.Model, tea.Cmd) {
	if s.typing {
		switch {
		case k == "esc":
			s.typing, s.code = false, ""
		case k == "backspace" && s.code != "":
			s.code = s.code[:len(s.code)-1]
		case len(k) == 1 && k[0] >= 'a' && k[0] <= 'z' && len(s.code) < codeLen:
			s.code += strings.ToUpper(k)
			if len(s.code) == codeLen {
				s.enter(s.hub.Join(s.me, s.code))
				s.typing, s.code = false, ""
			}
		}
		return s, nil
	}
	switch k {
	case "up", "w":
		s.cursor = (s.cursor + len(lobby) - 1) % len(lobby)
	case "down", "s":
		s.cursor = (s.cursor + 1) % len(lobby)
	case "q", "esc":
		return s, tea.Quit
	case "enter", "space":
		if repeat {
			break
		}
		switch s.cursor {
		case 0, 1:
			s.enter(s.hub.Create(s.me, s.cursor+1))
		case 2:
			s.typing, s.note = true, ""
		case 3:
			return s, tea.Quit
		}
	}
	return s, nil
}

func (s *session) enter(r *Room, err error) {
	s.room, s.note = r, ""
	if err != nil {
		s.note = err.Error()
	}
}

func (s *session) roomKey(k string, repeat bool) {
	r := s.room
	r.mu.Lock()
	if k == "esc" {
		r.mu.Unlock()
		s.hub.Leave(s.me)
		s.room = nil
		return
	}
	defer r.mu.Unlock()
	if k == "m" {
		s.mute = !s.mute
		return
	}
	switch {
	case r.match == nil:
		// in the lobby of the room: pick a side, then anyone can kick off
		switch k {
		case "a", "left":
			r.sit(s.me, 0)
		case "d", "right":
			r.sit(s.me, 1)
		case "s", "down":
			r.sit(s.me, Watching)
		case "1":
			r.opts.Change("your team", 1)
		case "2":
			r.opts.Change("rival", 1)
		case "3":
			r.opts.Change("pitch", 1)
		case "4":
			r.opts.Change("minutes", 1)
		case "5":
			r.opts.Change("language", 1)
		case "enter":
			if !repeat && r.count(0)+r.count(1) > 0 {
				r.start()
			}
		}
	case r.match.Done():
		if k == "enter" && !repeat {
			r.stop()
		}
	default:
		r.match.Press(s.me.Seat, k)
	}
}

func (s *session) View() tea.View {
	switch {
	case s.cols == 0:
		return ui.Screen("")
	case ui.TooSmall(s.cols, s.rows):
		return ui.Screen(ui.Plain("terminal too small"))
	case s.room == nil:
		return ui.Screen(ui.Blocks(s.cols, s.rows, ui.Logo(s.cols, s.rows), s.lobbyLines()))
	}
	r := s.room
	r.mu.Lock()
	defer r.mu.Unlock()
	switch {
	case r.match == nil:
		return ui.Screen(ui.Centre(s.cols, s.rows, s.roomLines()...))
	case r.match.Done():
		return ui.Screen(ui.Blocks(s.cols, s.rows, append(r.match.Result(s.cols), []string{"", ui.Dim("enter back to the room · esc leave")})...))
	}
	return ui.Screen(r.match.View(s.cols, s.rows, s.me.Seat, s.me.releases))
}

func (s *session) lobbyLines() []string {
	lines := []string{
		"",
		ui.Dim("hello " + s.me.Name + ", play someone over ssh"),
		"",
	}
	for i, item := range lobby {
		if i == s.cursor && !s.typing {
			lines = append(lines, ui.Gold("> ")+ui.Bold(item))
		} else {
			lines = append(lines, ui.Plain("  "+item))
		}
	}
	lines = append(lines, "")
	switch {
	case s.typing:
		lines = append(lines, ui.Plain("room code: ")+ui.Gold(s.code+strings.Repeat("_", codeLen-len(s.code))))
	case s.note != "":
		lines = append(lines, ui.Gold(s.note))
	default:
		lines = append(lines, ui.Dim("↑↓ move · enter pick"))
	}
	return lines
}

func (s *session) roomLines() []string {
	r := s.room
	lines := []string{
		ui.Plain("room ") + ui.Gold(r.Code) + ui.Dim(fmt.Sprintf(" · %d v %d", r.Size, r.Size)),
		ui.Dim("friends join with this code"),
		"",
	}
	side := func(title string, team int) {
		lines = append(lines, ui.Bold(title))
		n := 0
		for _, m := range r.members {
			if m.Team != team {
				continue
			}
			n++
			name := ui.Plain("  " + m.Name)
			if m == s.me {
				name = ui.Gold("> ") + ui.Bold(m.Name)
			}
			lines = append(lines, name)
		}
		if team != Watching {
			for ; n < r.Size; n++ {
				lines = append(lines, ui.Dim("  cpu"))
			}
		}
		lines = append(lines, "")
	}
	side("home "+r.opts.Value("your team"), 0)
	side("away "+r.opts.Value("rival"), 1)
	if r.count(Watching) > 0 {
		side("watching", Watching)
	}
	sound := "on"
	if s.mute {
		sound = "off"
	}
	return append(lines,
		ui.Dim("3 pitch ")+r.opts.Value("pitch")+ui.Dim(" · 4 minutes ")+r.opts.Value("minutes")+ui.Dim(" · 5 ")+r.opts.Value("language"),
		"",
		ui.Dim("a home · d away · s watch · 1 2 shirts · m sound "+sound),
		ui.Dim("enter kick off · esc leave"))
}
