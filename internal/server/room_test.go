package server

import (
	"testing"
)

func TestRoomFillsUpAndEmpties(t *testing.T) {
	h := NewHub()
	ana, ben, cat := &Member{Name: "ana"}, &Member{Name: "ben"}, &Member{Name: "cat"}
	r, err := h.Create(ana, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.Join(ben, "ZZZZ"); err != errNoRoom && r.Code != "ZZZZ" {
		t.Fatalf("joined a room that does not exist: %v", err)
	}
	for _, m := range []*Member{ben, cat} {
		if _, err := h.Join(m, r.Code); err != nil {
			t.Fatal(err)
		}
	}
	// one a side: the first two play each other, the third watches
	if ana.Team != 0 || ben.Team != 1 || cat.Team != Watching {
		t.Fatalf("teams: %d %d %d", ana.Team, ben.Team, cat.Team)
	}
	r.mu.Lock()
	if r.sit(cat, 0) {
		t.Fatal("a full team took another player")
	}
	r.start()
	if ana.Seat == nil || ben.Seat == nil || cat.Seat != nil {
		t.Fatal("players should be seated and the spectator not")
	}
	// ana runs onto the ball, which only works if her keys reach the match
	ana.Seat.Keys.Press("d", 0)
	for r.match.World().Tick < 30 {
		r.match.Tick()
	}
	w := r.match.World()
	if o := w.Ball.Owner; o < 0 || w.Players[o].Team != 0 {
		t.Fatalf("ana should be on the ball, owner=%d", o)
	}
	r.mu.Unlock()

	// ana drops: her seat frees up mid match and cat can take it
	h.Leave(ana)
	h.Leave(ana)
	r.mu.Lock()
	if !r.sit(cat, 0) || cat.Seat == nil {
		t.Fatal("the free seat should be takeable during a match")
	}
	r.mu.Unlock()
	h.Leave(ben)
	h.Leave(cat)
	if len(h.rooms) != 0 || !r.closed {
		t.Fatal("an empty room should close")
	}
}

func TestNames(t *testing.T) {
	for in, want := range map[string]string{
		"ana":                   "ana",
		"\x1b[31mred\x1b[0m":    "31mred0m",
		"":                      "guest",
		"a-very-long-user-name": "a-very-long-",
		"名前":                    "guest",
	} {
		if got := cleanName(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

func TestServerCapsRooms(t *testing.T) {
	h := NewHub()
	for range maxRooms {
		if _, err := h.Create(&Member{}, 2); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := h.Create(&Member{}, 2); err != errFull {
		t.Fatalf("want errFull, got %v", err)
	}
}
