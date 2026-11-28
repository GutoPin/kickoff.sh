// package server lets people play each other over ssh. every room runs its
// own match here and players only send keys, so nobody can cheat by
// changing their client: there is no client.
package server

import (
	"crypto/rand"
	"errors"
	"sync"
	"time"

	"github.com/GutoPin/kickoff.sh/internal/sim"
	"github.com/GutoPin/kickoff.sh/internal/ui"
)

const (
	maxRooms    = 64
	maxSessions = 256
	maxMembers  = 12 // players and spectators in one room
	codeLen     = 4
	Watching    = -1 // a member's team while spectating
)

var (
	errFull    = errors.New("the server is full, try again later")
	errNoRoom  = errors.New("no room with that code")
	errCrowded = errors.New("that room is full")
)

type Hub struct {
	mu    sync.Mutex
	rooms map[string]*Room
}

func NewHub() *Hub { return &Hub{rooms: map[string]*Room{}} }

// one connected person
type Member struct {
	Name string
	Team int      // 0, 1 or Watching
	Seat *ui.Seat // set while playing in a running match

	releases bool
	room     *Room
}

type Room struct {
	Code string
	Size int // humans per team: 1 or 2

	// guards everything below. sessions draw and send keys under it while
	// the room's own goroutine steps the match.
	mu      sync.Mutex
	members []*Member
	match   *ui.Match // nil in the lobby
	opts    ui.Options
	closed  bool
}

// letters that are hard to mix up when read out loud
const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ"

func newCode() string {
	b := make([]byte, codeLen)
	rand.Read(b)
	for i := range b {
		b[i] = alphabet[int(b[i])%len(alphabet)]
	}
	return string(b)
}

// open a room and put m in it
func (h *Hub) Create(m *Member, size int) (*Room, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.rooms) >= maxRooms {
		return nil, errFull
	}
	code := newCode()
	for h.rooms[code] != nil {
		code = newCode()
	}
	r := &Room{Code: code, Size: size, opts: ui.DefaultOptions()}
	h.rooms[code] = r
	r.add(m)
	go r.run()
	return r, nil
}

func (h *Hub) Join(m *Member, code string) (*Room, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	r := h.rooms[code]
	if r == nil {
		return nil, errNoRoom
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.members) >= maxMembers {
		return nil, errCrowded
	}
	r.add(m)
	return r, nil
}

// take m out of its room. the last one out closes it. safe to call twice.
func (h *Hub) Leave(m *Member) {
	h.mu.Lock()
	defer h.mu.Unlock()
	r := m.room
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sit(m, Watching)
	for i, o := range r.members {
		if o == m {
			r.members = append(r.members[:i], r.members[i+1:]...)
		}
	}
	m.room = nil
	if len(r.members) == 0 {
		r.closed = true
		delete(h.rooms, r.Code)
	}
}

// callers hold r.mu, or own a room nobody else has seen yet
func (r *Room) add(m *Member) {
	m.room, m.Team, m.Seat = r, Watching, nil
	r.members = append(r.members, m)
	// first come, first seated
	for team := range 2 {
		if m.Team == Watching && r.count(team) < r.Size && r.count(team) <= r.count(1-team) {
			r.sit(m, team)
		}
	}
}

func (r *Room) count(team int) int {
	n := 0
	for _, m := range r.members {
		if m.Team == team {
			n++
		}
	}
	return n
}

// move m to a team or to the stands. reports whether there was room.
func (r *Room) sit(m *Member, team int) bool {
	if team == m.Team {
		return true
	}
	if team != Watching && r.count(team) >= r.Size {
		return false
	}
	if m.Seat != nil {
		r.match.Stand(m.Seat)
		m.Seat = nil
	}
	m.Team = team
	if r.match != nil && team != Watching {
		r.seat(m)
	}
	return true
}

func (r *Room) seat(m *Member) {
	m.Seat = r.match.Sit(m.Team)
	if m.releases {
		m.Seat.Keys.UseReleases()
	}
}

// kick off with whoever is seated. empty shirts go to the cpu.
func (r *Room) start() {
	o := r.opts
	o.Seed = 0
	var seed [8]byte
	rand.Read(seed[:])
	for _, b := range seed {
		o.Seed = o.Seed<<8 | uint64(b)
	}
	r.match = ui.NewOnline(o)
	for _, m := range r.members {
		if m.Team != Watching {
			r.seat(m)
		}
	}
}

// back to the lobby
func (r *Room) stop() {
	r.match = nil
	for _, m := range r.members {
		m.Seat = nil
	}
}

// the room's clock. it steps the match for everybody until the room closes.
func (r *Room) run() {
	t := time.NewTicker(time.Second / sim.Hz)
	defer t.Stop()
	for range t.C {
		r.mu.Lock()
		if r.closed {
			r.mu.Unlock()
			return
		}
		if r.match != nil {
			r.match.Tick()
		}
		r.mu.Unlock()
	}
}
