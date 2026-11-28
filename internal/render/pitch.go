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

// marked is the player under human control and target the one his pass
// would find, -1 for none. banner is written big across the middle.
func Pitch(w *sim.World, f Frame, t Theme, marked, target int, banner string) string {
	pw, ph := f.Cols, f.Rows*2
	px := make([]RGB, pw*ph)
	m := f.marks()
	for y := range ph {
		for x := range pw {
			px[y*pw+x] = ground(f, m, x, y, t)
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
		c := t.Teams[p.Team]
		if p.Role == sim.Keeper {
			// keepers wear a paler shirt
			c = RGB{c.R/2 + 110, c.G/2 + 110, c.B/2 + 110}
		}
		dot(p.Pos, sim.PlayerRadius, c)
		if i == marked {
			dot(p.Pos.Add(sim.Vec{Y: -sim.PlayerRadius - 1.5}), 0.5, t.Marker)
		}
		if i == target {
			// a bar in the marker's colour: a dot is you, a bar is your pass
			for _, dx := range []float64{-1, 0, 1} {
				dot(p.Pos.Add(sim.Vec{X: dx, Y: -sim.PlayerRadius - 1.5}), 0.5, t.Marker)
			}
		}
	}
	dot(w.Ball.Pos, sim.BallRadius, t.Ball)
	if banner != "" {
		write(px, pw, ph, banner, t)
	}

	return cells(px, pw, ph)
}

// five by five letters, only the ones a goal needs
var glyphs = map[rune][5]string{
	'G': {" ####", "#    ", "#  ##", "#   #", " ### "},
	'O': {" ### ", "#   #", "#   #", "#   #", " ### "},
	'A': {" ### ", "#   #", "#####", "#   #", "#   #"},
	'L': {"#    ", "#    ", "#    ", "#    ", "#####"},
}

// big letters in the middle of the pitch, on a dark plate so they read on
// any grass
func write(px []RGB, pw, ph int, text string, t Theme) {
	n := len([]rune(text))
	k := max(1, pw*2/5/(n*6-1))
	tw, th := (n*6-1)*k, 5*k
	x0, y0 := (pw-tw)/2, (ph-th)/2
	set := func(x, y int, c RGB) {
		if x >= 0 && y >= 0 && x < pw && y < ph {
			px[y*pw+x] = c
		}
	}
	for y := y0 - k; y < y0+th+k; y++ {
		for x := x0 - 2*k; x < x0+tw+2*k; x++ {
			set(x, y, t.Out)
		}
	}
	for i, r := range []rune(text) {
		g := glyphs[r]
		for y := range th {
			for x := range 5 * k {
				if row := g[y/k]; row != "" && row[x/k] == '#' {
					set(x0+i*6*k+x, y0+y, t.Marker)
				}
			}
		}
	}
}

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

func ground(f Frame, m marks, x, y int, t Theme) RGB {
	if x < m.left || x > m.right || y < m.top || y > m.bottom {
		if y > m.goalTop && y < m.goalBot && x >= m.netL && x <= m.netR {
			return t.Net
		}
		return t.Out
	}
	inBox := y >= m.boxTop && y <= m.boxBot
	if x == m.left || x == m.right || y == m.top || y == m.bottom || x == m.half ||
		inBox && (x == m.boxL || x == m.boxR) ||
		(y == m.boxTop || y == m.boxBot) && (x <= m.boxL || x >= m.boxR) {
		return t.Line
	}
	v := f.toWorld(x, y)
	d := v.Dist(sim.Vec{X: sim.W / 2, Y: sim.H / 2})
	if math.Abs(d-circle) < 0.5/f.scale || d < 0.75/f.scale {
		return t.Line
	}
	if int(v.X/10)%2 == 0 {
		return t.Grass
	}
	return t.GrassAlt
}

// pack pixel pairs into ▀ cells, only writing a colour when it changes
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
