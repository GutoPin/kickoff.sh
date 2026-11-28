package sim

type EventKind int

const (
	Kickoff EventKind = iota
	Pass
	Shot
	Goal
	Post
	Whistle // full time
)

// event is something the narrator or the stats might care about. player is
// -1 when nobody in particular did it.
type Event struct {
	Kind   EventKind
	Player int
	Team   int
}

func (w *World) emit(e Event) { w.Events = append(w.Events, e) }
