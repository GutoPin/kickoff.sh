// package input turns key events into sim actions.
//
// most terminals only send presses: one on the way down, a pause, then
// repeats while the key is held. so without release events a direction stays
// on for a while after each press and every repeat renews it. when the
// terminal can report releases (kitty keyboard protocol) keys are simply held
// until let go.
package input

import "github.com/GutoPin/kickoff.sh/internal/sim"

// in ticks at 60 hz. firstHold has to outlast the os repeat delay, which is
// around 500 ms by default on windows and most linux desktops.
const (
	FirstHold  = 33 // ~550 ms
	RepeatHold = 9  // ~150 ms
)

type dir int

const (
	up dir = iota
	down
	left
	right
)

var dirs = map[string]dir{
	"w": up, "up": up,
	"s": down, "down": down,
	"a": left, "left": left,
	"d": right, "right": right,
}

type State struct {
	// release is true once the terminal said it reports key releases
	release bool

	until [4]int  // timer mode: tick each direction stays on until
	held  [4]bool // release mode
	order [4]int  // when each direction last went down, newest wins on conflict
	n     int

	pass, shoot, sprint bool
}

// usereleases switches to release events. call it when the terminal confirms
// it supports them.
func (s *State) UseReleases() { s.release = true }

// releases reports whether release events are in use.
func (s *State) Releases() bool { return s.release }

// press handles a key going down, or a repeat. now is the current sim tick.
func (s *State) Press(key string, now int) {
	switch key {
	case "j":
		s.pass = true
		return
	case "k":
		s.shoot = true
		return
	case "space", " ":
		s.sprint = true
		return
	}
	d, ok := dirs[key]
	if !ok {
		return
	}
	if s.release {
		if !s.held[d] {
			s.n++
			s.order[d] = s.n
		}
		s.held[d] = true
		return
	}
	if s.until[d] > now {
		s.until[d] = max(s.until[d], now+RepeatHold)
		return
	}
	s.n++
	s.order[d] = s.n
	s.until[d] = now + FirstHold
	// pressing the opposite way should turn at once, not wait for a timeout
	s.until[opposite(d)] = 0
}

// release handles a key coming up. only called in release mode.
func (s *State) Release(key string) {
	if d, ok := dirs[key]; ok {
		s.held[d] = false
	}
}

// clear drops every held key, e.g. when the window loses focus.
func (s *State) Clear() { *s = State{release: s.release} }

// action builds this tick's action and clears one-shot buttons.
func (s *State) Action(now int) sim.Action {
	var on [4]bool
	for d := range on {
		on[d] = s.held[d] || (!s.release && s.until[d] > now)
	}
	// both ways at once: keep the newer one
	for _, d := range []dir{up, left} {
		if o := opposite(d); on[d] && on[o] {
			if s.order[d] > s.order[o] {
				on[o] = false
			} else {
				on[d] = false
			}
		}
	}
	var v sim.Vec
	if on[up] {
		v.Y--
	}
	if on[down] {
		v.Y++
	}
	if on[left] {
		v.X--
	}
	if on[right] {
		v.X++
	}
	a := sim.Action{Move: v.Norm(), Pass: s.pass, Shoot: s.shoot, Sprint: s.sprint}
	s.pass, s.shoot, s.sprint = false, false, false
	return a
}

func opposite(d dir) dir { return d ^ 1 }
