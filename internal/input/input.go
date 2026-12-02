package input

import "github.com/GutoPin/kickoff.sh/internal/sim"

// ticks, the first must outlast the os repeat delay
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

func IsMove(key string) bool {
	_, ok := dirs[key]
	return ok
}

type State struct {
	release bool

	until [4]int  // timer mode
	held  [4]bool // release mode
	order [4]int
	n     int

	pass, shoot, sprint, tackle bool
}

func (s *State) UseReleases() { s.release = true }

func (s *State) Releases() bool { return s.release }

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
	// the os stops repeating when another key goes down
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
	s.until[opposite(d)] = 0
}

// release mode
func (s *State) Release(key string) {
	if d, ok := dirs[key]; ok {
		s.held[d] = false
	}
}

func (s *State) Clear() { *s = State{release: s.release} }

func (s *State) Action(now int) sim.Action {
	var on [4]bool
	for d := range on {
		on[d] = s.held[d] || (!s.release && s.until[d] > now)
	}
	// newest wins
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
