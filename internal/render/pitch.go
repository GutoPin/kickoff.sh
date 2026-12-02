// package render draws a world with ▀ cells: the foreground is the top pixel
// and the background the bottom one, so rows count twice.
package render

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/GutoPin/kickoff.sh/internal/sim"
)

type RGB struct{ R, G, B uint8 }

func Hex(s string) RGB {
	v, _ := strconv.ParseUint(strings.TrimPrefix(s, "#"), 16, 32)
	return RGB{uint8(v >> 16), uint8(v >> 8), uint8(v)}
}

func (c RGB) String() string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }

type Theme struct {
	Out, Grass, GrassAlt, Line, Net RGB
	Teams                           [2]RGB
	Ball, Marker                    RGB
	Gold, Shade                     RGB // the lower half of big letters, and their shadow
	Skin, Shorts                    RGB
}

var Default = Theme{
	Out:      Hex("#101c14"),
	Grass:    Hex("#2e6b3b"),
	GrassAlt: Hex("#296135"),
	Line:     Hex("#cfe3c8"),
	Net:      Hex("#5f7066"),
	Teams:    [2]RGB{Hex("#f0643a"), Hex("#4ea8de")},
	Ball:     Hex("#ffffff"),
	Marker:   Hex("#ffd23f"),
	Gold:     Hex("#ff8a3d"),
	Shade:    Hex("#7a1f2b"),
	Skin:     Hex("#e0b08a"),
	Shorts:   Hex("#1b2a22"),
}

// room drawn around the pitch, in pitch units, so the goals have depth
const (
	padX = sim.GoalDepth + 0.5
	padY = 1.5

	circle   = 8.0
	boxDepth = 13.0
	boxHalf  = 14.0
)

// where the pitch landed on screen
type Frame struct {
	Cols, Rows int
	scale      float64 // pixels per pitch unit
	offX, offY float64 // pixel offset of the padded pitch
}

// the biggest pitch that fits cols x rows cells
func Fit(cols, rows int) Frame {
	pw, ph := float64(cols), float64(rows*2)
	s := math.Min(pw/(sim.W+2*padX), ph/(sim.H+2*padY))
	return Frame{
		Cols: cols, Rows: rows, scale: s,
		offX: math.Floor((pw - s*(sim.W+2*padX)) / 2),
		offY: math.Floor((ph - s*(sim.H+2*padY)) / 2),
	}
}

func (f Frame) toPixel(v sim.Vec) (float64, float64) {
	return (v.X+padX)*f.scale + f.offX, (v.Y+padY)*f.scale + f.offY
}

func (f Frame) toWorld(px, py int) sim.Vec {
	return sim.Vec{
		X: (float64(px)+0.5-f.offX)/f.scale - padX,
		Y: (float64(py)+0.5-f.offY)/f.scale - padY,
	}
}

// View is everything drawn on top of the world
type View struct {
	Player int    // under human control, -1 for none
	Target int    // the one his pass would find, -1 for none
	Banner string // big letters on a band across the pitch
	Shout  string // big letters with nothing behind them, to keep the players in view
	Replay string // small blinking letters in the corner, over dark scanlines
	Cheer  bool   // the crowd jumps
	Frame  int    // counts up, for whatever moves on its own
}

func Pitch(w *sim.World, f Frame, t Theme, v View) string {
	c := newCanvas(f.Cols, f.Rows*2)
	m := f.marks()
	for y := range c.h {
		for x := range c.w {
			c.px[y*c.w+x] = ground(f, m, x, y, t, v)
		}
	}

	if b := w.Ball; b.Owner < 0 && b.Vel.Len() > 0.3 {
		// a tail that fades out behind a moving ball
		for i := 8; i > 0; i-- {
			x, y := f.toPixel(b.Pos.Sub(b.Vel.Scale(float64(i) * 0.9)))
			c.blend(int(x), int(y), t.Ball, 0.6-float64(i)*0.06)
		}
	}
	for i := range w.Players {
		p := &w.Players[i]
		shirt := t.Teams[p.Team]
		if p.Role == sim.Keeper {
			// keepers wear a paler shirt
			shirt = RGB{shirt.R/2 + 110, shirt.G/2 + 110, shirt.B/2 + 110}
		}
		x, y := f.toPixel(p.Pos)
		if f.scale < 0.55 {
			c.square(x, y, 2*sim.PlayerRadius*f.scale, shirt)
		} else {
			c.sprite(x, y, f.unit(), p, shirt, t)
		}
	}
	bx, by := f.toPixel(w.Ball.Pos)
	c.square(bx, by, 1.6*f.scale, t.Ball)

	if v.Player >= 0 {
		p := &w.Players[v.Player]
		x, y := f.toPixel(p.Pos)
		c.pointer(x, y, 2.8*f.scale+1, p.Facing, t.Marker)
		// straight up, the arrow is over his head already
		if p.Facing.Norm().Y > -0.9 {
			c.rect(int(x)-1, int(y)-2-3*f.unit(), 3, 1, t.Marker)
			c.rect(int(x), int(y)-1-3*f.unit(), 1, 1, t.Marker)
		}
	}
	if v.Target >= 0 {
		x, y := f.toPixel(w.Players[v.Target].Pos)
		c.rect(int(x)-2, int(y)-1-3*f.unit(), 5, 1, t.Marker)
	}

	if v.Replay != "" {
		for y := 1; y < c.h; y += 2 {
			for x := range c.w {
				c.blend(x, y, RGB{}, 0.22)
			}
		}
		if v.Frame/24%3 < 2 && TextWidth(v.Replay)+4 < c.w {
			letters(c, 3, 3, 1, v.Replay, t.Ball, t.Marker, t.Shade)
		}
	}
	if v.Banner != "" {
		c.banner(v.Banner, true, t)
	}
	if v.Shout != "" {
		c.banner(v.Shout, false, t)
	}
	return c.cells()
}

// screen pixels per sprite pixel
func (f Frame) unit() int { return max(1, int(math.Round(f.scale*0.85))) }

// straight lines are placed by pixel, not by distance, so each comes out
// exactly one pixel thick whatever the scale
type marks struct {
	left, right, top, bottom, half int
	boxL, boxR, boxTop, boxBot     int
	goalTop, goalBot, netL, netR   int
}

func (f Frame) marks() marks {
	col := func(x float64) int { return int(math.Floor((x+padX)*f.scale + f.offX)) }
	row := func(y float64) int { return int(math.Floor((y+padY)*f.scale + f.offY)) }
	return marks{
		left: col(0), right: col(sim.W), top: row(0), bottom: row(sim.H), half: col(sim.W / 2),
		boxL: col(boxDepth), boxR: col(sim.W - boxDepth), boxTop: row(sim.H/2 - boxHalf), boxBot: row(sim.H/2 + boxHalf),
		goalTop: row(sim.H/2 - sim.GoalHalf), goalBot: row(sim.H/2 + sim.GoalHalf),
		netL: col(-sim.GoalDepth), netR: col(sim.W + sim.GoalDepth),
	}
}

func ground(f Frame, m marks, x, y int, t Theme, v View) RGB {
	if x < m.left || x > m.right || y < m.top || y > m.bottom {
		if y > m.goalTop && y < m.goalBot && x >= m.netL && x <= m.netR {
			if (x+y)%2 == 0 {
				return t.Net
			}
			return t.Out
		}
		if (y == m.goalTop || y == m.goalBot) && x >= m.netL && x <= m.netR {
			return t.Ball
		}
		return crowd(x, y, t, v)
	}
	inBox := y >= m.boxTop && y <= m.boxBot
	if x == m.left || x == m.right || y == m.top || y == m.bottom || x == m.half ||
		inBox && (x == m.boxL || x == m.boxR) ||
		(y == m.boxTop || y == m.boxBot) && (x <= m.boxL || x >= m.boxR) {
		return t.Line
	}
	at := f.toWorld(x, y)
	d := at.Dist(sim.Vec{X: sim.W / 2, Y: sim.H / 2})
	if math.Abs(d-circle) < 0.5/f.scale || d < 0.75/f.scale {
		return t.Line
	}
	if int(at.X/10)%2 == 0 {
		return t.Grass
	}
	return t.GrassAlt
}

// people in the stands: a few dim dots, which jump about after a goal
func crowd(x, y int, t Theme, v View) RGB {
	jump := 0
	if v.Cheer {
		jump = v.Frame / 6
	}
	h := uint32(x)*374761393 + uint32(y+jump*(x%3))*668265263
	h = (h ^ h>>13) * 1274126177
	h ^= h >> 16
	if h%4 != 0 {
		return t.Out
	}
	c, mix := t.Teams[h>>3%2], 0.22
	if v.Cheer {
		mix = 0.6
	}
	return lerp(t.Out, c, mix)
}
