package sim

type Role int

const (
	Free Role = iota
	Keeper
	Defender
	Midfielder
	Forward
)

var squad = []struct {
	Role Role
	Home Vec
}{
	{Keeper, Vec{3, 28}},
	{Defender, Vec{22, 15}},
	{Defender, Vec{22, 41}},
	{Midfielder, Vec{35, 31}},
	{Forward, Vec{41, 23}},
}

func NewMatch(seed uint64) *World {
	w := New(seed, nil)
	for team := range 2 {
		for _, s := range squad {
			home := s.Home
			if team == 1 {
				home = Vec{W - home.X, H - home.Y}
			}
			w.Players = append(w.Players, Player{Team: team, Role: s.Role, Home: home})
		}
	}
	w.Events = nil
	w.kickoff(0)
	return w
}

func (w *World) Nearest(team int, pos Vec, outfield bool) int {
	best, bestD := -1, 0.0
	for i := range w.Players {
		p := &w.Players[i]
		if p.Team != team || (outfield && p.Role == Keeper) {
			continue
		}
		if d := p.Pos.Dist(pos); best < 0 || d < bestD {
			best, bestD = i, d
		}
	}
	return best
}

func Attack(team int) float64 {
	if team == 0 {
		return 1
	}
	return -1
}

func OwnGoal(team int) Vec {
	if team == 0 {
		return Vec{0, H / 2}
	}
	return Vec{W, H / 2}
}

func (w *World) separate() {
	const gap = 2 * PlayerRadius * 0.9
	for i := range w.Players {
		for j := i + 1; j < len(w.Players); j++ {
			a, b := &w.Players[i], &w.Players[j]
			d := b.Pos.Sub(a.Pos)
			l := d.Len()
			if l >= gap || l == 0 {
				continue
			}
			push := d.Scale((gap - l) / l / 2)
			a.Pos, b.Pos = a.Pos.Sub(push), b.Pos.Add(push)
		}
	}
}
