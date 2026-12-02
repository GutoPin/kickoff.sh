// same seed and actions, same match
package sim

import (
	"encoding/binary"
	"hash/fnv"
	"math"
	"math/rand/v2"
)

const (
	Hz = 60
	W  = 100.0
	H  = 56.0

	GoalHalf  = 7.0
	GoalDepth = 3.0
)

const (
	PlayerRadius = 1.0
	BallRadius   = 0.5

	runSpeed    = 0.42
	sprintSpeed = 0.62
	dribbleSlow = 0.88
	accel       = 0.2

	sprintTicks = 60
	sprintRest  = 180

	reach         = 1.9
	controlMax    = 1.6
	keeperReach   = 3.0
	keeperControl = 2.4
	deflect       = 0.45
	dribbleGap    = 1.5
	kickBuffer    = 8
	looseReach    = 2.5

	// must outrun a sprinting kicker
	shotSpeed = 2.0
	passSpeed = 1.2
	passCone  = 0.6 // cosine
	aimRange  = 45

	slideTicks   = 14
	slideSpeed   = 0.85
	slideRecover = 22
	stun         = 25
	kickRest     = 24

	friction   = 0.985
	bounce     = 0.7
	postRadius = 0.4
	netDamp    = 0.8

	goalPause     = 150
	DefaultLength = 3 * 60 * Hz
)

type Phase int

const (
	Playing Phase = iota
	Scored
	FullTime
)

type Action struct {
	Move   Vec
	Sprint bool
	Pass   bool
	Shoot  bool
	Tackle bool
}

type Player struct {
	Pos, Vel Vec
	Facing   Vec
	Team     int
	Role     Role
	Home     Vec

	sprint int
	rest   int
	noKick int

	// buffered kick
	kickWait int
	kickShot bool

	slide int
	down  int
}

func (p *Player) Sliding() bool { return p.slide > 0 || p.down > 0 }

type Ball struct {
	Pos, Vel Vec
	Owner    int // -1 when loose
	Last     int // -1 at kickoff

	shot bool
}

type World struct {
	Tick    int
	Clock   int
	Length  int
	Phase   Phase
	Score   [2]int
	Stats   [2]Stats
	Players []Player
	Ball    Ball

	Events []Event

	pause  int
	scorer int
	rng    *rand.Rand
}

func New(seed uint64, teams []int) *World {
	w := &World{Length: DefaultLength, rng: rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))}
	for _, t := range teams {
		w.Players = append(w.Players, Player{Team: t})
	}
	w.kickoff(0)
	return w
}

func (w *World) kickoff(team int) {
	w.Ball = Ball{Pos: Vec{W / 2, H / 2}, Owner: -1, Last: -1}
	for i := range w.Players {
		p := &w.Players[i]
		side := 1.0
		if p.Team == 1 {
			side = -1
		}
		pos := p.Home
		if p.Role == Free {
			pos = Vec{W/2 - float64(side*6), H / 2}
		}
		if p.Team == team && (p.Role == Free || p.Role == Forward) {
			pos = Vec{W/2 - float64(side*2.5), H / 2}
		}
		*p = Player{Pos: pos, Facing: Vec{side, 0}, Team: p.Team, Role: p.Role, Home: p.Home}
	}
	w.Phase = Playing
	w.emit(Event{Kind: Kickoff, Team: team, Player: -1})
}

// shares the rng, don't step it
func (w *World) Clone() *World {
	c := *w
	c.Players = append([]Player(nil), w.Players...)
	c.Events = nil
	return &c
}

func (w *World) Step(acts []Action) {
	w.Tick++
	w.Events = w.Events[:0]
	if w.Phase == FullTime {
		return
	}
	if w.Phase == Scored {
		acts = nil
		if w.pause--; w.pause == 0 {
			w.kickoff(1 - w.scorer)
			return
		}
	} else {
		w.Clock++
	}
	for i := range w.Players {
		var a Action
		if i < len(acts) {
			a = acts[i]
		}
		w.movePlayer(i, a)
	}
	w.separate()
	w.moveBall()
	if t := w.team(w.Ball.Last); w.Phase == Playing && t >= 0 {
		w.Stats[t].Possession++
	}
	if w.Phase == Playing && w.Clock >= w.Length {
		w.Phase = FullTime
		w.emit(Event{Kind: Whistle, Player: -1, Team: -1})
	}
}

func (w *World) Hash() uint64 {
	h := fnv.New64a()
	put := func(fs ...float64) {
		for _, f := range fs {
			binary.Write(h, binary.LittleEndian, math.Float64bits(f))
		}
	}
	for _, p := range w.Players {
		put(p.Pos.X, p.Pos.Y, p.Vel.X, p.Vel.Y, float64(p.slide), float64(p.down))
	}
	put(w.Ball.Pos.X, w.Ball.Pos.Y, w.Ball.Vel.X, w.Ball.Vel.Y, float64(w.Ball.Owner))
	put(float64(w.Tick), float64(w.Clock), float64(w.Score[0]), float64(w.Score[1]))
	return h.Sum64()
}

func clamp(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }
