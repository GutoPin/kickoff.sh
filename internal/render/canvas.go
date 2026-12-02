package render

import (
	"math"
	"strconv"
	"strings"

	"github.com/GutoPin/kickoff.sh/internal/sim"
)

// a grid of pixels, two to a character cell
type canvas struct {
	w, h int
	px   []RGB
}

func newCanvas(w, h int) canvas { return canvas{w, h, make([]RGB, w*h)} }

func (c canvas) rect(x0, y0, w, h int, col RGB) {
	for y := max(y0, 0); y < min(y0+h, c.h); y++ {
		for x := max(x0, 0); x < min(x0+w, c.w); x++ {
			c.px[y*c.w+x] = col
		}
	}
}

// mix a share of col into one pixel
func (c canvas) blend(x, y int, col RGB, share float64) {
	if x >= 0 && y >= 0 && x < c.w && y < c.h {
		c.px[y*c.w+x] = lerp(c.px[y*c.w+x], col, share)
	}
}

func lerp(a, b RGB, t float64) RGB {
	f := func(a, b uint8) uint8 { return uint8(float64(a) + (float64(b)-float64(a))*t) }
	return RGB{f(a.R, b.R), f(a.G, b.G), f(a.B, b.B)}
}

func (c canvas) square(x, y, size float64, col RGB) {
	n := max(1, int(math.Round(size)))
	c.rect(int(math.Round(x-float64(n)/2)), int(math.Round(y-float64(n)/2)), n, n, col)
}

// head, shirt and legs, three pixels wide. u is screen pixels per pixel.
func (c canvas) sprite(x, y float64, u int, p *sim.Player, shirt RGB, t Theme) {
	x0, y0 := int(math.Round(x-1.5*float64(u))), int(math.Round(y-2*float64(u)))
	dot := func(dx, dy, w int, col RGB) { c.rect(x0+dx*u, y0+dy*u, w*u, u, col) }
	for i := range 3 * u {
		c.blend(x0+i, y0+4*u, RGB{}, 0.3)
	}
	if p.Sliding() {
		// on the ground, feet first
		if p.Facing.X < 0 {
			dot(-1, 3, 1, t.Shorts)
			dot(0, 3, 2, shirt)
			dot(2, 3, 1, t.Skin)
		} else {
			dot(0, 3, 1, t.Skin)
			dot(1, 3, 2, shirt)
			dot(3, 3, 1, t.Shorts)
		}
		return
	}
	dot(1, 0, 1, t.Skin)
	dot(0, 1, 3, shirt)
	dot(0, 2, 3, shirt)
	if p.Role == sim.Keeper {
		// gloves
		dot(0, 2, 1, t.Ball)
		dot(2, 2, 1, t.Ball)
	}
	// legs close every other step
	if p.Vel.Len() > 0.08 && int(math.Floor((p.Pos.X+p.Pos.Y)/2))%2 == 0 {
		dot(1, 3, 1, t.Shorts)
		return
	}
	dot(0, 3, 1, t.Shorts)
	dot(2, 3, 1, t.Shorts)
}

// an arrow that starts gap pixels away from a point
func (c canvas) pointer(x, y, gap float64, dir sim.Vec, col RGB) {
	if dir.Len() == 0 {
		return
	}
	// snapped to eight directions, anything between them is a mess of pixels
	turn := math.Round(math.Atan2(dir.Y, dir.X)/(math.Pi/4)) * math.Pi / 4
	dx, dy := int(math.Round(math.Cos(turn))), int(math.Round(math.Sin(turn)))
	px := int(math.Floor(x + math.Cos(turn)*gap))
	py := int(math.Floor(y + math.Sin(turn)*gap))
	dot := func(x, y int) { c.rect(x, y, 1, 1, col) }
	const shaft = 4
	for i := range shaft + 1 {
		dot(px+dx*i, py+dy*i)
	}
	tx, ty := px+dx*shaft, py+dy*shaft
	for i := 1; i <= 2; i++ {
		if dx != 0 && dy != 0 {
			dot(tx-dx*i, ty)
			dot(tx, ty-dy*i)
		} else {
			dot(tx-dx*i+dy*i, ty-dy*i+dx*i)
			dot(tx-dx*i-dy*i, ty-dy*i-dx*i)
		}
	}
}

// Attract is the strip under the title: one player runs off with the ball
// and another never quite catches him.
func Attract(cols, rows, frame int, t Theme) []string {
	c := newCanvas(cols, rows*2)
	for y := range c.h {
		for x := range c.w {
			c.px[y*c.w+x] = t.GrassAlt
			if (x+frame/3)/8%2 == 0 {
				c.px[y*c.w+x] = t.Grass
			}
		}
	}
	c.rect(0, 0, c.w, 1, t.Line)
	c.rect(0, c.h-1, c.w, 1, t.Line)
	lead := float64(frame/2%(cols+60)) - 20
	foot := float64(c.h / 2)
	run := func(x float64, shirt RGB) {
		p := sim.Player{Vel: sim.Vec{X: 1}, Facing: sim.Vec{X: 1}, Pos: sim.Vec{X: x * 0.7}}
		c.sprite(x, foot, 1, &p, shirt, t)
	}
	run(lead-9, t.Teams[1])
	run(lead, t.Teams[0])
	c.square(lead+4, foot+1.5, 1, t.Ball)
	return strings.Split(c.cells(), "\n")
}

// pack pixel pairs into ▀ cells, only writing a colour when it changes
func (c canvas) cells() string {
	var b strings.Builder
	b.Grow(c.w * c.h * 4)
	for y := 0; y+1 < c.h; y += 2 {
		var fg, bg RGB
		first := true
		for x := range c.w {
			top, bot := c.px[y*c.w+x], c.px[(y+1)*c.w+x]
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
		if y+2 < c.h {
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
