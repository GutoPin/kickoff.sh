package sim

type EventKind int

const (
	Kickoff EventKind = iota
	Pass
	Shot
	Clearance
	Goal
	Post
	Tackle
	Save
	Whistle // full time
)

// player is -1 when nobody in particular did it.
type Event struct {
	Kind   EventKind
	Player int
	Team   int
}

type Stats struct {
	Possession int // ticks
	Shots      int
	Passes     int
	Tackles    int
	Saves      int
}

func (w *World) emit(e Event) {
	w.Events = append(w.Events, e)
	if e.Team < 0 {
		return
	}
	s := &w.Stats[e.Team]
	switch e.Kind {
	case Pass:
		s.Passes++
	case Shot:
		s.Shots++
	case Tackle:
		s.Tackles++
	case Save:
		s.Saves++
	}
}
