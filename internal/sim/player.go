package sim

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
	if p.kickWait > 0 {
		p.kickWait--
		w.kick(i)
	}
}

func (w *World) kick(i int) {
	p, b := &w.Players[i], &w.Ball
	loose := b.Owner < 0 && p.noKick == 0 && p.Pos.Dist(b.Pos) < looseReach
	if b.Owner != i && !loose {
		return
	}
	speed, kind := passSpeed, Pass
	if p.kickShot {
		speed, kind = shotSpeed, Shot
	}
	b.Vel = p.Facing.Scale(speed).Add(p.Vel.Scale(0.3))
	b.Owner, b.Last = -1, i
	p.noKick, p.kickWait = kickRest, 0
	w.emit(Event{Kind: kind, Player: i, Team: p.Team})
}
