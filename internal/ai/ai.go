package ai

import (
	"math"
	"math/rand/v2"
	"slices"

	"github.com/GutoPin/kickoff.sh/internal/sim"
)

type Level int

const (
	Easy Level = iota
	Normal
	Hard
)

var Levels = []string{"easy", "normal", "hard"}

type skill struct {
	react    int     // ticks
	aim      float64 // radians
	tackle   float64
	shootAt  float64
	pressure float64
	pace     float64
	sprint   bool
	keeper   int
}

var skills = [...]skill{
	Easy:   {react: 22, aim: 0.26, tackle: 0.08, shootAt: 14, pressure: 3, pace: 0.9, keeper: 3},
	Normal: {react: 10, aim: 0.11, tackle: 0.35, shootAt: 18, pressure: 6, pace: 1, sprint: true, keeper: 3},
	Hard:   {react: 6, aim: 0.05, tackle: 0.5, shootAt: 21, pressure: 8, pace: 1, sprint: true, keeper: 3},
}

type Controller struct {
	team int
	skill
	rng  *rand.Rand
	last []sim.Action
	next []int
}

func New(team int, level Level, seed uint64) *Controller {
	return &Controller{team: team, skill: skills[level], rng: rand.New(rand.NewPCG(seed, uint64(team)+1))}
}

func (c *Controller) Act(w *sim.World, acts []sim.Action, skip ...int) {
	if len(c.last) != len(w.Players) {
		c.last = make([]sim.Action, len(w.Players))
		c.next = make([]int, len(w.Players))
	}
	for i := range w.Players {
		if w.Players[i].Team != c.team || slices.Contains(skip, i) {
			continue
		}
		if w.Tick >= c.next[i] {
			// uneven so they don't think in step
			c.next[i] = w.Tick + c.react/2 + c.rng.IntN(c.react+1)
			if w.Players[i].Role == sim.Keeper {
				c.next[i] = w.Tick + c.keeper
			}
			c.last[i] = c.decide(w, i, skip)
			if c.pace < 1 {
				c.last[i].Move = c.last[i].Move.Scale(c.pace)
			}
			c.last[i].Sprint = c.last[i].Sprint && c.sprint
			acts[i] = c.last[i]
			continue
		}
		acts[i] = sim.Action{Move: c.last[i].Move}
	}
}

func (c *Controller) decide(w *sim.World, i int, skip []int) sim.Action {
	me := &w.Players[i]
	owner := w.Ball.Owner
	ours := owner >= 0 && w.Players[owner].Team == c.team
	switch {
	case owner == i && me.Role == sim.Keeper:
		return c.distribute(w, i)
	case owner == i:
		return c.onBall(w, i)
	case me.Role == sim.Keeper:
		return c.keep(w, i)
	case !ours && c.presser(w, skip) == i:
		return c.press(w, i)
	}
	return c.arrive(w, i, c.spot(w, i, ours))
}

// skips humans so somebody still presses
func (c *Controller) presser(w *sim.World, skip []int) int {
	to := ballAhead(w, 12)
	best, bestD := -1, 0.0
	for i := range w.Players {
		p := &w.Players[i]
		if p.Team != c.team || p.Role == sim.Keeper || slices.Contains(skip, i) {
			continue
		}
		if d := p.Pos.Dist(to); best < 0 || d < bestD {
			best, bestD = i, d
		}
	}
	return best
}

func ballAhead(w *sim.World, ticks float64) sim.Vec {
	return w.Ball.Pos.Add(w.Ball.Vel.Scale(ticks))
}

func (c *Controller) spot(w *sim.World, i int, ours bool) sim.Vec {
	me := &w.Players[i]
	dir := sim.Attack(c.team)
	ball := w.Ball.Pos
	s := me.Home
	s.X += (ball.X - sim.W/2) * 0.6
	s.Y += (ball.Y - sim.H/2) * 0.35
	if ours {
		s.X += dir * 9
		if me.Role == sim.Forward {
			s.X = ball.X + dir*14
		}
	} else if me.Role == sim.Defender {
		own := sim.OwnGoal(c.team)
		s = s.Lerp(ball.Lerp(own, 0.5), 0.5)
	}
	s.X = math.Max(6, math.Min(sim.W-6, s.X))
	s.Y = math.Max(4, math.Min(sim.H-4, s.Y))
	return s
}

func (c *Controller) arrive(w *sim.World, i int, to sim.Vec) sim.Action {
	me := &w.Players[i]
	d := to.Sub(me.Pos)
	move := d.Limit(3).Scale(1.0 / 3)
	for j := range w.Players {
		o := &w.Players[j]
		if j == i || o.Team != c.team {
			continue
		}
		if away := me.Pos.Sub(o.Pos); away.Len() < 5 && away.Len() > 0 {
			move = move.Add(away.Norm().Scale((5 - away.Len()) / 5 * 0.6))
		}
	}
	return sim.Action{Move: move.Limit(1), Sprint: d.Len() > 18}
}

func (c *Controller) press(w *sim.World, i int) sim.Action {
	me := &w.Players[i]
	dist := me.Pos.Dist(w.Ball.Pos)
	to := ballAhead(w, math.Min(dist/0.5, 25)).Sub(me.Pos)
	a := sim.Action{Move: to.Norm(), Sprint: dist > 8}
	if o := w.Ball.Owner; o >= 0 && dist < 3.4 && c.rng.Float64() < c.tackle {
		a.Move = w.Ball.Pos.Sub(me.Pos).Norm()
		a.Tackle = true
	}
	return a
}

func (c *Controller) onBall(w *sim.World, i int) sim.Action {
	me := &w.Players[i]
	dir := sim.Attack(c.team)
	goal := sim.OwnGoal(1 - c.team)
	toGoal := goal.Sub(me.Pos)
	opp, oppDist := c.nearestOpponent(w, me.Pos)

	if toGoal.Len() < c.shootAt || (toGoal.Len() < c.shootAt+3 && oppDist < c.pressure) {
		return sim.Action{Move: c.wobble(c.corner(w).Sub(me.Pos)), Shoot: true}
	}
	if oppDist < c.pressure {
		if mate := c.bestPass(w, i, 2); mate >= 0 {
			return c.passTo(w, i, mate)
		}
		if dir*(me.Pos.X-sim.W/2) < -20 {
			return sim.Action{Move: sim.Vec{X: dir, Y: c.rng.Float64() - 0.5}, Shoot: true}
		}
	}
	if mate := c.bestPass(w, i, 22); mate >= 0 {
		return c.passTo(w, i, mate)
	}

	move := toGoal.Norm()
	if opp >= 0 && oppDist < 9 {
		away := me.Pos.Sub(w.Players[opp].Pos).Norm()
		side := sim.Vec{X: -move.Y, Y: move.X}
		if side.Dot(away) < 0 {
			side = side.Scale(-1)
		}
		move = move.Add(side.Scale(0.9)).Norm()
	}
	return sim.Action{Move: move, Sprint: oppDist > 6 && oppDist < 14}
}

func (c *Controller) distribute(w *sim.World, i int) sim.Action {
	if mate := c.bestPass(w, i, -100); mate >= 0 {
		return c.passTo(w, i, mate)
	}
	return sim.Action{Move: sim.Vec{X: sim.Attack(c.team), Y: c.rng.Float64() - 0.5}, Shoot: true}
}

func (c *Controller) keep(w *sim.World, i int) sim.Action {
	me := &w.Players[i]
	own := sim.OwnGoal(c.team)
	dir := sim.Attack(c.team)
	ball := w.Ball.Pos
	if w.Ball.Owner < 0 && ball.Dist(own) < 13 && w.Ball.Vel.Len() < 1.2 {
		if _, d := c.nearestOpponent(w, ball); d > me.Pos.Dist(ball) {
			return sim.Action{Move: ball.Sub(me.Pos).Norm()}
		}
	}
	to := own.Add(ball.Sub(own).Limit(4.5))
	if v := w.Ball.Vel; v.X*dir < -0.5 {
		t := (to.X - ball.X) / v.X
		to.Y = ball.Y + v.Y*t
	}
	to.X = own.X + dir*math.Max(1.5, math.Abs(to.X-own.X))
	to.Y = math.Max(own.Y-sim.GoalHalf+1, math.Min(own.Y+sim.GoalHalf-1, to.Y))
	d := to.Sub(me.Pos)
	return sim.Action{Move: d.Limit(1.5).Scale(1 / 1.5), Sprint: d.Len() > 3}
}

func (c *Controller) bestPass(w *sim.World, i int, gain float64) int {
	me := &w.Players[i]
	dir := sim.Attack(c.team)
	best, bestScore := -1, 0.0
	for j := range w.Players {
		m := &w.Players[j]
		d := m.Pos.Dist(me.Pos)
		if j == i || m.Team != c.team || m.Role == sim.Keeper || d < 8 || d > 45 {
			continue
		}
		ahead := dir * (m.Pos.X - me.Pos.X)
		_, space := c.nearestOpponent(w, m.Pos)
		if ahead < gain || space < 5 || c.blocked(w, me.Pos, m.Pos) {
			continue
		}
		if score := ahead + space*1.5; best < 0 || score > bestScore {
			best, bestScore = j, score
		}
	}
	return best
}

func (c *Controller) blocked(w *sim.World, a, b sim.Vec) bool {
	ab := b.Sub(a)
	for j := range w.Players {
		o := &w.Players[j]
		if o.Team == c.team {
			continue
		}
		t := o.Pos.Sub(a).Dot(ab) / ab.Dot(ab)
		if t > 0.1 && t < 1 && o.Pos.Dist(a.Add(ab.Scale(t))) < 3 {
			return true
		}
	}
	return false
}

func (c *Controller) passTo(w *sim.World, i, mate int) sim.Action {
	return sim.Action{Move: c.wobble(w.Players[mate].Pos.Sub(w.Players[i].Pos)), Pass: true}
}

func (c *Controller) corner(w *sim.World) sim.Vec {
	goal := sim.OwnGoal(1 - c.team)
	keeperY := goal.Y
	for j := range w.Players {
		if p := &w.Players[j]; p.Team != c.team && p.Role == sim.Keeper {
			keeperY = p.Pos.Y
		}
	}
	y := goal.Y - sim.GoalHalf + 2
	if keeperY < goal.Y {
		y = goal.Y + sim.GoalHalf - 2
	}
	return sim.Vec{X: goal.X, Y: y}
}

func (c *Controller) wobble(v sim.Vec) sim.Vec {
	a := c.rng.NormFloat64() * c.aim
	sin, cos := math.Sin(a), math.Cos(a)
	v = v.Norm()
	return sim.Vec{X: v.X*cos - v.Y*sin, Y: v.X*sin + v.Y*cos}
}

func (c *Controller) nearestOpponent(w *sim.World, pos sim.Vec) (int, float64) {
	i := w.Nearest(1-c.team, pos, false)
	if i < 0 {
		return -1, math.Inf(1)
	}
	return i, w.Players[i].Pos.Dist(pos)
}

func Play(seed uint64, home, away Level, length int) *sim.World {
	w := sim.NewMatch(seed)
	w.Length = length
	a, b := New(0, home, seed), New(1, away, seed)
	acts := make([]sim.Action, len(w.Players))
	for w.Phase != sim.FullTime {
		a.Act(w, acts)
		b.Act(w, acts)
		w.Step(acts)
	}
	return w
}
