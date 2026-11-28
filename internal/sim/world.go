// package sim is the match itself on a fixed 60 hz step. no clock, no
// terminal, own rng: same seed and same actions, same match.
package sim

import (
	"encoding/binary"
	"hash/fnv"
	"math"
	"math/rand/v2"
)

const (
	Hz = 60
	W  = 100.0 // pitch length
	H  = 56.0  // pitch width

	GoalHalf  = 7.0 // half the goal mouth
	GoalDepth = 3.0
)

// tuning, in pitch units and ticks
const (
	PlayerRadius = 1.0
	BallRadius   = 0.5

	runSpeed    = 0.42
	sprintSpeed = 0.62
	dribbleSlow = 0.88 // speed factor while on the ball
	accel       = 0.2  // share of the speed gap closed each tick

	sprintTicks = 60
	sprintRest  = 180

	reach         = 1.9 // centre distance at which a player can take the ball
	controlMax    = 1.6 // a ball faster than this, relative to the player, bounces off
	keeperReach   = 2.4
	keeperControl = 2.0
	deflect       = 0.45 // speed kept by a ball that hits a body
	dribbleGap    = 1.5
	kickBuffer    = 8   // ticks a kick press waits for the ball
	looseReach    = 2.5 // a loose ball this close can be kicked first time

	// both have to clearly outrun a sprinting kicker, or he runs straight
	// back onto the ball and the kick looks like it never happened
	shotSpeed = 2.0
	passSpeed = 1.2 // with nobody to aim at
	passCone  = 0.6 // cosine of the widest angle a pass will bend to find a mate
	aimRange  = 45  // shots from further out get no help finding the goal

	slideTicks   = 14
	slideSpeed   = 0.85
	slideRecover = 22 // ticks on the ground after a slide
	stun         = 25 // ticks a tackled player can't touch the ball
	kickRest     = 24 // ticks before the kicker can touch the ball again

	friction   = 0.985
	bounce     = 0.7
	postRadius = 0.4
	netDamp    = 0.8

	goalPause     = 150 // ticks between a goal and the restart
	DefaultLength = 3 * 60 * Hz
)

type Phase int

const (
	Playing Phase = iota
	Scored        // ball in the net, waiting for the restart
	FullTime
)

// action is what one player wants to do this tick.
type Action struct {
	Move   Vec // direction, length 0..1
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
	Home     Vec // formation spot, where the player lines up for kickoff

	sprint int // ticks of sprint left
	rest   int // ticks until sprint is ready
	noKick int // ticks until the ball can be touched again

	// a kick pressed a moment before reaching the ball still happens
	kickWait int
	kickShot bool

	slide int // ticks of slide left
	down  int // ticks until back on his feet
}

// sliding reports whether the player is mid tackle or still on the ground.
func (p *Player) Sliding() bool { return p.slide > 0 || p.down > 0 }

type Ball struct {
	Pos, Vel Vec
	Owner    int // player index, -1 when loose
	Last     int // last player to touch it, -1 at kickoff
}

type World struct {
	Tick    int // every step, including pauses
	Clock   int // match time in ticks
	Length  int // match length in ticks
	Phase   Phase
	Score   [2]int
	Stats   [2]Stats
	Players []Player
	Ball    Ball

	// what happened during the last step
	Events []Event

	pause  int
	scorer int
	rng    *rand.Rand
}

// new sets up a world with one free player per entry in teams. team 0
// attacks the right hand goal.
func New(seed uint64, teams []int) *World {
	w := &World{Length: DefaultLength, rng: rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))}
	for _, t := range teams {
		w.Players = append(w.Players, Player{Team: t})
	}
	w.kickoff(0)
	return w
}

// kickoff restarts from the centre spot with team on the ball.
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
		// one player of the side kicking off stands over the ball
		if p.Team == team && (p.Role == Free || p.Role == Forward) {
			pos = Vec{W/2 - float64(side*2.5), H / 2}
		}
		*p = Player{Pos: pos, Facing: Vec{side, 0}, Team: p.Team, Role: p.Role, Home: p.Home}
	}
	w.Phase = Playing
	w.emit(Event{Kind: Kickoff, Team: team, Player: -1})
}

// clone copies the world for drawing later. it shares the rng, so don't step it.
func (w *World) Clone() *World {
	c := *w
	c.Players = append([]Player(nil), w.Players...)
	c.Events = nil
	return &c
}

// step advances one tick. acts[i] drives player i; missing entries stand still.
func (w *World) Step(acts []Action) {
	w.Tick++
	w.Events = w.Events[:0]
	if w.Phase == FullTime {
		return
	}
	if w.Phase == Scored {
		// players drift to a stop and the ball settles in the net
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

// hash sums up the whole state, for checking that two runs match.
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
