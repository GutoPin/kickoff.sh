// package sim is the match itself: players, ball and rules on a fixed 60 hz
// step. it knows nothing about terminals or time, so the same seed and the
// same actions always play the same match.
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

	reach      = 1.9 // centre distance at which a player can take the ball
	controlMax = 1.3 // a ball faster than this, relative to the player, gets away
	dribbleGap = 1.5
	kickBuffer = 8   // ticks a kick press waits for the ball
	looseReach = 2.5 // a loose ball this close can be kicked first time

	// both have to clearly outrun a sprinting kicker, or he runs straight
	// back onto the ball and the kick looks like it never happened
	shotSpeed = 2.0
	passSpeed = 1.2
	kickRest  = 24 // ticks before the kicker can touch the ball again

	friction = 0.985
	bounce   = 0.7
)

// action is what one player wants to do this tick.
type Action struct {
	Move   Vec // direction, length 0..1
	Sprint bool
	Pass   bool
	Shoot  bool
}

type Player struct {
	Pos, Vel Vec
	Facing   Vec
	Team     int

	sprint int // ticks of sprint left
	rest   int // ticks until sprint is ready
	noKick int // ticks until the ball can be touched again

	// a kick pressed a moment before reaching the ball still happens
	kickWait int
	kickShot bool
}

// sprinting reports whether the player is mid sprint.
func (p *Player) Sprinting() bool { return p.sprint > 0 }

type Ball struct {
	Pos, Vel Vec
	Owner    int // player index, -1 when loose
}

type World struct {
	Tick    int
	Players []Player
	Ball    Ball

	rng *rand.Rand
}

// new sets up a world with one player per entry in teams.
func New(seed uint64, teams []int) *World {
	w := &World{rng: rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))}
	for _, t := range teams {
		w.Players = append(w.Players, Player{Team: t, Facing: Vec{1, 0}})
	}
	w.Kickoff()
	return w
}

// kickoff puts the ball on the centre spot and the players in their halves.
func (w *World) Kickoff() {
	w.Ball = Ball{Pos: Vec{W / 2, H / 2}, Owner: -1}
	for i := range w.Players {
		p := &w.Players[i]
		x := W/2 - 6
		if p.Team == 1 {
			x = W/2 + 6
		}
		p.Pos, p.Vel = Vec{x, H / 2}, Vec{}
	}
}

// step advances one tick. acts[i] drives player i; missing entries stand still.
func (w *World) Step(acts []Action) {
	w.Tick++
	for i := range w.Players {
		var a Action
		if i < len(acts) {
			a = acts[i]
		}
		w.movePlayer(i, a)
	}
	w.moveBall()
}

func (w *World) movePlayer(i int, a Action) {
	p := &w.Players[i]
	if p.sprint > 0 {
		p.sprint--
		if p.sprint == 0 {
			p.rest = sprintRest
		}
	} else if p.rest > 0 {
		p.rest--
	}
	if p.noKick > 0 {
		p.noKick--
	}
	if a.Sprint && p.sprint == 0 && p.rest == 0 {
		p.sprint = sprintTicks
	}

	dir := a.Move.Limit(1)
	top := runSpeed
	if p.sprint > 0 {
		top = sprintSpeed
	}
	if w.Ball.Owner == i {
		top = float64(top * dribbleSlow)
	}
	p.Vel = p.Vel.Lerp(dir.Scale(top), accel)
	if dir.Len() > 0.1 {
		p.Facing = dir.Norm()
	}
	p.Pos = p.Pos.Add(p.Vel)
	p.Pos.X = clamp(p.Pos.X, PlayerRadius, W-PlayerRadius)
	p.Pos.Y = clamp(p.Pos.Y, PlayerRadius, H-PlayerRadius)

	if a.Shoot || a.Pass {
		p.kickWait, p.kickShot = kickBuffer, a.Shoot
	}
	if p.kickWait == 0 {
		return
	}
	p.kickWait--
	b := &w.Ball
	loose := b.Owner < 0 && p.noKick == 0 && p.Pos.Dist(b.Pos) < looseReach
	if b.Owner != i && !loose {
		return
	}
	speed := passSpeed
	if p.kickShot {
		speed = shotSpeed
	}
	b.Vel = p.Facing.Scale(speed).Add(p.Vel.Scale(0.3))
	b.Owner = -1
	p.noKick = kickRest
	p.kickWait = 0
}

func (w *World) moveBall() {
	b := &w.Ball
	if b.Owner >= 0 {
		p := &w.Players[b.Owner]
		b.Pos = p.Pos.Add(p.Facing.Scale(dribbleGap))
		b.Vel = p.Vel
		b.Pos.X = clamp(b.Pos.X, BallRadius, W-BallRadius)
		b.Pos.Y = clamp(b.Pos.Y, BallRadius, H-BallRadius)
		return
	}

	b.Pos = b.Pos.Add(b.Vel)
	b.Vel = b.Vel.Scale(friction)
	if b.Vel.Len() < 0.01 {
		b.Vel = Vec{}
	}
	if b.Pos.X < BallRadius || b.Pos.X > W-BallRadius {
		b.Pos.X = clamp(b.Pos.X, BallRadius, W-BallRadius)
		b.Vel.X = -float64(b.Vel.X * bounce)
	}
	if b.Pos.Y < BallRadius || b.Pos.Y > H-BallRadius {
		b.Pos.Y = clamp(b.Pos.Y, BallRadius, H-BallRadius)
		b.Vel.Y = -float64(b.Vel.Y * bounce)
	}

	// first player in reach who can keep it under control takes it
	for i := range w.Players {
		p := &w.Players[i]
		if p.noKick > 0 || p.Pos.Dist(b.Pos) > reach || b.Vel.Sub(p.Vel).Len() > controlMax {
			continue
		}
		b.Owner = i
		break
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
		put(p.Pos.X, p.Pos.Y, p.Vel.X, p.Vel.Y)
	}
	put(w.Ball.Pos.X, w.Ball.Pos.Y, w.Ball.Vel.X, w.Ball.Vel.Y, float64(w.Ball.Owner), float64(w.Tick))
	return h.Sum64()
}

func clamp(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }
