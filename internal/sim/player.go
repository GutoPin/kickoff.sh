package sim

import "math"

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

	switch {
	case p.down > 0:
		p.down--
		p.Vel = p.Vel.Scale(0.8)
	case p.slide > 0:
		p.slide--
		p.Vel = p.Facing.Scale(slideSpeed)
		w.slideInto(i)
		if p.slide == 0 {
			p.down = slideRecover
		}
	default:
		if a.Tackle && w.Ball.Owner != i {
			if a.Move.Len() > 0.1 {
				p.Facing = a.Move.Norm()
			}
			p.slide, p.kickWait = slideTicks, 0
			break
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
	}
	p.Pos = p.Pos.Add(p.Vel)
	p.Pos.X = clamp(p.Pos.X, PlayerRadius, W-PlayerRadius)
	p.Pos.Y = clamp(p.Pos.Y, PlayerRadius, H-PlayerRadius)
	if p.Sliding() {
		return
	}

	if a.Shoot || a.Pass {
		p.kickWait, p.kickShot = kickBuffer, a.Shoot
	}
	if p.kickWait > 0 {
		p.kickWait--
		w.kick(i)
	}
}

// a slide that reaches the ball knocks it on, and off an opponent's feet
func (w *World) slideInto(i int) {
	p, b := &w.Players[i], &w.Ball
	if p.noKick > 0 || b.Owner == i || p.Pos.Dist(b.Pos) > reach+0.3 {
		return
	}
	if b.Owner >= 0 {
		o := &w.Players[b.Owner]
		if o.Team == p.Team {
			return
		}
		o.noKick = stun
		w.emit(Event{Kind: Tackle, Player: i, Team: p.Team})
	}
	b.Vel = p.Facing.Scale(1.0)
	b.Owner, b.Last, b.shot = -1, i, false
	p.noKick = slideTicks
}

func (w *World) kick(i int) {
	p, b := &w.Players[i], &w.Ball
	loose := b.Owner < 0 && p.noKick == 0 && p.Pos.Dist(b.Pos) < looseReach
	if b.Owner != i && !loose {
		return
	}
	var vel Vec
	kind := Pass
	if p.kickShot {
		// a hard kick that isn't at the other goal is a clearance, not a shot
		dir, onGoal := w.aimShot(p)
		kind = Clearance
		if onGoal && dir.X*Attack(p.Team) > 0 {
			kind = Shot
		}
		vel = dir.Scale(shotSpeed)
	} else {
		vel = w.aimPass(i)
	}
	b.Vel = vel.Add(p.Vel.Scale(0.3))
	b.Owner, b.Last, b.shot = -1, i, kind == Shot
	p.noKick, p.kickWait = kickRest, 0
	w.emit(Event{Kind: kind, Player: i, Team: p.Team})
}

// the team mate a pass from player i would go to, -1 when it would go
// straight: the one he is most nearly facing, nearer ones first.
func (w *World) PassTarget(i int) int {
	p := &w.Players[i]
	best, bestScore := -1, 0.0
	for j := range w.Players {
		m := &w.Players[j]
		d := m.Pos.Sub(p.Pos)
		dist := d.Len()
		if j == i || m.Team != p.Team || dist < 4 || dist > 60 {
			continue
		}
		cos := p.Facing.Dot(d) / dist
		if score := cos - dist/200; cos >= passCone && (best < 0 || score > bestScore) {
			best, bestScore = j, score
		}
	}
	return best
}

// a pass bends towards its target and leads him a little
func (w *World) aimPass(i int) Vec {
	p := &w.Players[i]
	best := w.PassTarget(i)
	if best < 0 {
		return p.Facing.Scale(passSpeed)
	}
	m := &w.Players[best]
	dist := m.Pos.Dist(p.Pos)
	speed := clamp(0.75+float64(dist*0.02), 0.95, 1.7)
	target := m.Pos.Add(m.Vel.Scale(float64(dist / speed * 0.8)))
	return target.Sub(w.Ball.Pos).Norm().Scale(speed)
}

// a shot that is heading roughly for a goal gets pulled inside the posts,
// since eight directions are not enough to aim with.
func (w *World) aimShot(p *Player) (Vec, bool) {
	f := p.Facing
	if math.Abs(f.X) < 0.3 {
		return f, false
	}
	gx := 0.0
	if f.X > 0 {
		gx = W
	}
	t := (gx - p.Pos.X) / f.X
	y := p.Pos.Y + float64(f.Y*t)
	if t > aimRange || math.Abs(y-H/2) > GoalHalf+8 {
		return f, false
	}
	y = clamp(y, H/2-GoalHalf+1.5, H/2+GoalHalf-1.5)
	return Vec{gx, y}.Sub(w.Ball.Pos).Norm(), true
}
