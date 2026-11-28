package sim

import "math"

var posts = [4]Vec{{0, H/2 - GoalHalf}, {0, H/2 + GoalHalf}, {W, H/2 - GoalHalf}, {W, H/2 + GoalHalf}}

func inMouth(y float64) bool { return math.Abs(y-H/2) < GoalHalf }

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

	// small sub steps so a hard shot can't jump over a post
	n := max(1, int(math.Ceil(b.Vel.Len()/0.4)))
	for range n {
		b.Pos = b.Pos.Add(b.Vel.Scale(1 / float64(n)))
		if w.Phase == Scored || ((b.Pos.X < 0 || b.Pos.X > W) && inMouth(b.Pos.Y)) {
			w.inNet()
		} else {
			w.bounceBall()
		}
	}
	b.Vel = b.Vel.Scale(friction)
	if b.Vel.Len() < 0.01 {
		b.Vel = Vec{}
	}
	if w.Phase != Playing {
		return
	}

	w.touchBall()
}

// the nearest player in reach takes the ball if he can control it. a ball
// too fast for him bounces off his body, or off a keeper's gloves.
func (w *World) touchBall() {
	b := &w.Ball
	best, bestD := -1, 0.0
	for i := range w.Players {
		p := &w.Players[i]
		if p.noKick > 0 || p.Sliding() {
			continue
		}
		if d := p.Pos.Dist(b.Pos); d <= w.reachOf(p) && (best < 0 || d < bestD) {
			best, bestD = i, d
		}
	}
	if best < 0 {
		return
	}
	p := &w.Players[best]
	keeping := w.reachOf(p) == keeperReach
	limit := controlMax
	if keeping {
		limit = keeperControl
	}
	shot := b.Last >= 0 && w.Players[b.Last].Team != p.Team && b.Vel.Len() > 1.0
	rel := b.Vel.Sub(p.Vel)
	if rel.Len() <= limit {
		b.Owner, b.Last = best, best
	} else if n := b.Pos.Sub(p.Pos).Norm(); (keeping || bestD < PlayerRadius+BallRadius) && rel.Dot(n) < 0 {
		b.Vel = b.Vel.Sub(n.Scale(float64(2 * b.Vel.Dot(n)))).Scale(deflect)
		b.Last = best
	} else {
		return
	}
	if keeping && shot {
		w.emit(Event{Kind: Save, Player: best, Team: p.Team})
	}
}

// keepers reach further, but only inside their own box
func (w *World) reachOf(p *Player) float64 {
	if p.Role == Keeper && math.Abs(p.Pos.X-OwnGoal(p.Team).X) < 13 && math.Abs(p.Pos.Y-H/2) < 14 {
		return keeperReach
	}
	return reach
}

// inNet keeps the ball inside the goal and scores it once it is all the way over.
func (w *World) inNet() {
	b := &w.Ball
	left := b.Pos.X < W/2
	back := -GoalDepth + BallRadius
	if !left {
		back = W + GoalDepth - BallRadius
	}
	line := 0.0
	if !left {
		line = W
	}
	bad := (left && b.Pos.X < back) || (!left && b.Pos.X > back)
	// once it's a goal the ball stays in, even off the back of the net
	out := w.Phase == Scored && ((left && b.Pos.X > line) || (!left && b.Pos.X < line))
	if bad || out {
		b.Pos.X = back
		if out {
			b.Pos.X = line
		}
		b.Vel = b.Vel.Scale(netDamp)
		b.Vel.X = -b.Vel.X
	}
	top, bot := H/2-GoalHalf+BallRadius, H/2+GoalHalf-BallRadius
	if b.Pos.Y < top || b.Pos.Y > bot {
		b.Pos.Y = clamp(b.Pos.Y, top, bot)
		b.Vel = b.Vel.Scale(netDamp)
		b.Vel.Y = -b.Vel.Y
	}

	over := b.Pos.X < -BallRadius || b.Pos.X > W+BallRadius
	if w.Phase != Playing || !over {
		return
	}
	scorer := 0
	if left {
		scorer = 1
	}
	w.Score[scorer]++
	w.scorer = scorer
	w.Phase, w.pause = Scored, goalPause
	w.emit(Event{Kind: Goal, Player: b.Last, Team: scorer})
}

func (w *World) team(i int) int {
	if i < 0 {
		return -1
	}
	return w.Players[i].Team
}

func (w *World) bounceBall() {
	b := &w.Ball
	for _, post := range posts {
		d := b.Pos.Sub(post)
		gap := postRadius + BallRadius
		if l := d.Len(); l < gap && l > 0 {
			n := d.Scale(1 / l)
			b.Pos = post.Add(n.Scale(gap))
			if into := b.Vel.Dot(n); into < 0 {
				b.Vel = b.Vel.Sub(n.Scale(float64(into * (1 + bounce))))
				w.emit(Event{Kind: Post, Player: b.Last, Team: w.team(b.Last)})
			}
		}
	}
	// end walls only outside the mouth, the posts guard its edges
	if (b.Pos.X < BallRadius || b.Pos.X > W-BallRadius) && !inMouth(b.Pos.Y) {
		b.Pos.X = clamp(b.Pos.X, BallRadius, W-BallRadius)
		b.Vel.X = -float64(b.Vel.X * bounce)
	}
	if b.Pos.Y < BallRadius || b.Pos.Y > H-BallRadius {
		b.Pos.Y = clamp(b.Pos.Y, BallRadius, H-BallRadius)
		b.Vel.Y = -float64(b.Vel.Y * bounce)
	}
}
