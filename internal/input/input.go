// package input turns key events into sim actions. most terminals never send
// key releases, so a press keeps a direction on for a while and repeats renew it.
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

// IsMove says whether key is one of the directions
func IsMove(key string) bool {
	_, ok := dirs[key]
	return ok
}

type State struct {
	// release is true once the terminal said it reports key releases
	release bool

	until [4]int  // timer mode: tick each direction stays on until
	held  [4]bool // release mode
	order [4]int  // when each direction last went down, newest wins on conflict
	n     int

	pass, shoot, sprint, tackle bool
}

// switch to real releases once the terminal confirms it sends them
func (s *State) UseReleases() { s.release = true }

func (s *State) Releases() bool { return s.release }

// now is the current sim tick
func (s *State) Press(key string, now int) {
	switch key {
	case "j":
		s.pass = true
	case "k":
		s.shoot = true
	case "l":
		s.tackle = true
	case "space", " ":
		s.sprint = true
	default:
		s.move(key, now)
		return
	}
	// the os stops repeating a held key once another goes down, so keep
	// running a little longer instead of stopping mid sprint
	if !s.release {
		for d, u := range s.until {
			if u > now {
				s.until[d] = max(u, now+FirstHold)
			}
		}
	}
}

func (s *State) move(key string, now int) {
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

// only called in release mode
func (s *State) Release(key string) {
	if d, ok := dirs[key]; ok {
		s.held[d] = false
	}
}

// drop every held key, e.g. when the window loses focus
func (s *State) Clear() { *s = State{release: s.release} }

// this tick's action. one-shot buttons are cleared.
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
	a := sim.Action{Move: v.Norm(), Pass: s.pass, Shoot: s.shoot, Sprint: s.sprint, Tackle: s.tackle}
	s.pass, s.shoot, s.sprint, s.tackle = false, false, false, false
	return a
}

func opposite(d dir) dir { return d ^ 1 }
