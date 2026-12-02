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
	maxMembers  = 12
	codeLen     = 4
	Watching    = -1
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

type Member struct {
	Name string
	Team int
	Seat *ui.Seat

	releases bool
	room     *Room
}

type Room struct {
	Code string
	Size int

	// guards everything below
	mu      sync.Mutex
	members []*Member
	match   *ui.Match
	opts    ui.Options
	closed  bool
}

// no lookalikes
const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ"

func newCode() string {
	b := make([]byte, codeLen)
	rand.Read(b)
	for i := range b {
		b[i] = alphabet[int(b[i])%len(alphabet)]
	}
	return string(b)
}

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

// safe to call twice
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

// needs r.mu
func (r *Room) add(m *Member) {
	m.room, m.Team, m.Seat = r, Watching, nil
	r.members = append(r.members, m)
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

func (r *Room) stop() {
	r.match = nil
	for _, m := range r.members {
		m.Seat = nil
	}
}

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
