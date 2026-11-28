package sim

import "math"

// every product goes through float64() so the compiler can't fuse it into an
// fma, which would give different results on arm64 and break replays.

type Vec struct{ X, Y float64 }

func (a Vec) Add(b Vec) Vec             { return Vec{a.X + b.X, a.Y + b.Y} }
func (a Vec) Sub(b Vec) Vec             { return Vec{a.X - b.X, a.Y - b.Y} }
func (a Vec) Scale(s float64) Vec       { return Vec{float64(a.X * s), float64(a.Y * s)} }
func (a Vec) Dot(b Vec) float64         { return float64(a.X*b.X) + float64(a.Y*b.Y) }
func (a Vec) Len() float64              { return math.Sqrt(a.Dot(a)) }
func (a Vec) Dist(b Vec) float64        { return a.Sub(b).Len() }
func (a Vec) Lerp(b Vec, t float64) Vec { return a.Add(b.Sub(a).Scale(t)) }

func (a Vec) Norm() Vec {
	l := a.Len()
	if l == 0 {
		return Vec{}
	}
	return a.Scale(1 / l)
}

// clamp the length to max
func (a Vec) Limit(max float64) Vec {
	if l := a.Len(); l > max {
		return a.Scale(max / l)
	}
	return a
}
