// package render draws a world as terminal text.
//
// each cell is a ▀ with its own foreground (top half) and background (bottom
// half), so a cell holds two square-ish pixels and the pitch gets twice the
// vertical resolution of plain characters.
package render

import (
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

type Theme struct {
	Out, Grass, GrassAlt, Line, Net RGB
	Teams                           [2]RGB
	Ball, Marker                    RGB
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
}

// room drawn around the pitch, in pitch units, so the goals have depth
const (
	padX = 3.0
	padY = 1.5

	goalHalf = 7.0
	circle   = 8.0
	boxDepth = 13.0
	boxHalf  = 14.0
)

// frame says where the pitch landed on screen.
type Frame struct {
	Cols, Rows int
	scale      float64 // pixels per pitch unit
	offX, offY float64 // pixel offset of the padded pitch
}

// fit works out the biggest pitch that fits cols x rows cells.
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

// pitch draws the world. marked is the player under human control, -1 for none.
func Pitch(w *sim.World, f Frame, t Theme, marked int) string {
	pw, ph := f.Cols, f.Rows*2
	px := make([]RGB, pw*ph)
	tol := 0.5 / f.scale // half a pixel, so lines come out one pixel thick
	for y := range ph {
		for x := range pw {
			px[y*pw+x] = ground(f.toWorld(x, y), tol, t)
		}
	}

	// square sprites snapped to the pixel grid read better than tiny discs
	dot := func(v sim.Vec, r float64, c RGB) {
		cx, cy := f.toPixel(v)
		n := max(1, int(math.Round(2*r*f.scale)))
		x0, y0 := int(math.Round(cx-float64(n)/2)), int(math.Round(cy-float64(n)/2))
		for y := y0; y < y0+n; y++ {
			for x := x0; x < x0+n; x++ {
				if x >= 0 && y >= 0 && x < pw && y < ph {
					px[y*pw+x] = c
				}
			}
		}
	}
	for i, p := range w.Players {
		dot(p.Pos, sim.PlayerRadius, t.Teams[p.Team])
		if i == marked {
			dot(p.Pos.Add(sim.Vec{Y: -sim.PlayerRadius - 1.5}), 0.5, t.Marker)
		}
	}
	dot(w.Ball.Pos, sim.BallRadius, t.Ball)

	return cells(px, pw, ph)
}

func ground(v sim.Vec, tol float64, t Theme) RGB {
	in := v.X >= 0 && v.X <= sim.W && v.Y >= 0 && v.Y <= sim.H
	if !in {
		if math.Abs(v.Y-sim.H/2) < goalHalf && (v.X < 0 || v.X > sim.W) {
			return t.Net
		}
		return t.Out
	}
	near := func(a, b float64) bool { return math.Abs(a-b) < tol }
	mid := sim.Vec{X: sim.W / 2, Y: sim.H / 2}
	inBoxY := math.Abs(v.Y-sim.H/2) <= boxHalf
	switch {
	case near(v.X, 0), near(v.X, sim.W), near(v.Y, 0), near(v.Y, sim.H),
		near(v.X, sim.W/2),
		near(v.Dist(mid), circle),
		v.Dist(mid) < tol*1.5,
		inBoxY && (near(v.X, boxDepth) || near(v.X, sim.W-boxDepth)),
		(v.X <= boxDepth || v.X >= sim.W-boxDepth) && near(math.Abs(v.Y-sim.H/2), boxHalf):
		return t.Line
	}
	if int(v.X/10)%2 == 0 {
		return t.Grass
	}
	return t.GrassAlt
}

// cells packs pixel pairs into ▀ cells, only writing a colour when it changes.
func cells(px []RGB, pw, ph int) string {
	var b strings.Builder
	b.Grow(pw * ph * 4)
	for y := 0; y+1 < ph; y += 2 {
		var fg, bg RGB
		first := true
		for x := range pw {
			top, bot := px[y*pw+x], px[(y+1)*pw+x]
			if first || top != fg {
				b.WriteString("\x1b[38;2;")
				writeRGB(&b, top)
				b.WriteByte('m')
				fg = top
			}
			if first || bot != bg {
				b.WriteString("\x1b[48;2;")
				writeRGB(&b, bot)
				b.WriteByte('m')
				bg = bot
			}
			first = false
			b.WriteString("▀")
		}
		b.WriteString("\x1b[0m")
		if y+2 < ph {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func writeRGB(b *strings.Builder, c RGB) {
	b.WriteString(strconv.Itoa(int(c.R)))
	b.WriteByte(';')
	b.WriteString(strconv.Itoa(int(c.G)))
	b.WriteByte(';')
	b.WriteString(strconv.Itoa(int(c.B)))
}
