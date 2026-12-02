package render

import "strings"

// pixel capitals with two pixel stems, most significant bit on the left
type glyph struct {
	width int
	rows  [7]uint
}

var glyphs = map[rune]glyph{
	'A': {6, [7]uint{30, 51, 51, 63, 51, 51, 51}},
	'B': {6, [7]uint{62, 51, 51, 62, 51, 51, 62}},
	'C': {6, [7]uint{30, 51, 48, 48, 48, 51, 30}},
	'D': {6, [7]uint{62, 51, 51, 51, 51, 51, 62}},
	'E': {6, [7]uint{63, 48, 48, 62, 48, 48, 63}},
	'F': {6, [7]uint{63, 48, 48, 62, 48, 48, 48}},
	'G': {6, [7]uint{30, 51, 48, 55, 51, 51, 30}},
	'H': {6, [7]uint{51, 51, 51, 63, 51, 51, 51}},
	'I': {2, [7]uint{3, 3, 3, 3, 3, 3, 3}},
	'J': {6, [7]uint{3, 3, 3, 3, 3, 51, 30}},
	'K': {6, [7]uint{51, 54, 60, 56, 60, 54, 51}},
	'L': {6, [7]uint{48, 48, 48, 48, 48, 48, 63}},
	'M': {7, [7]uint{99, 119, 127, 107, 99, 99, 99}},
	'N': {6, [7]uint{51, 59, 63, 55, 51, 51, 51}},
	'O': {6, [7]uint{30, 51, 51, 51, 51, 51, 30}},
	'P': {6, [7]uint{62, 51, 51, 62, 48, 48, 48}},
	'Q': {6, [7]uint{30, 51, 51, 51, 51, 54, 27}},
	'R': {6, [7]uint{62, 51, 51, 62, 60, 54, 51}},
	'S': {6, [7]uint{31, 48, 48, 30, 3, 3, 62}},
	'T': {6, [7]uint{63, 12, 12, 12, 12, 12, 12}},
	'U': {6, [7]uint{51, 51, 51, 51, 51, 51, 30}},
	'V': {6, [7]uint{51, 51, 51, 51, 51, 30, 12}},
	'W': {7, [7]uint{99, 99, 99, 107, 127, 119, 99}},
	'X': {6, [7]uint{51, 51, 30, 12, 30, 51, 51}},
	'Y': {6, [7]uint{51, 51, 30, 12, 12, 12, 12}},
	'Z': {6, [7]uint{63, 3, 6, 12, 24, 48, 63}},
	'0': {6, [7]uint{30, 51, 55, 63, 59, 51, 30}},
	'1': {4, [7]uint{6, 14, 6, 6, 6, 6, 15}},
	'2': {6, [7]uint{30, 51, 3, 14, 24, 48, 63}},
	'3': {6, [7]uint{62, 3, 3, 30, 3, 3, 62}},
	'4': {6, [7]uint{51, 51, 51, 63, 3, 3, 3}},
	'5': {6, [7]uint{63, 48, 62, 3, 3, 51, 30}},
	'6': {6, [7]uint{30, 48, 48, 62, 51, 51, 30}},
	'7': {6, [7]uint{63, 3, 6, 12, 12, 12, 12}},
	'8': {6, [7]uint{30, 51, 51, 30, 51, 51, 30}},
	'9': {6, [7]uint{30, 51, 51, 31, 3, 3, 30}},
	'-': {4, [7]uint{0, 0, 0, 15, 0, 0, 0}},
	'!': {2, [7]uint{3, 3, 3, 3, 3, 0, 3}},
	' ': {3, [7]uint{}},
}

// seven rows of letter and one of shadow
const letterRows = 8

// CanWrite says whether every letter of text has a shape
func CanWrite(text string) bool {
	for _, r := range text {
		if _, ok := glyphs[r]; !ok {
			return false
		}
	}
	return true
}

// TextWidth is how many pixels wide text is, with its lean and its shadow
func TextWidth(text string) int {
	n := 2
	for _, r := range text {
		n += glyphs[r].width + 1
	}
	return n
}

// leaning letters with a hard shadow, the top half in one colour and the
// bottom half in the other. a letter pixel is k screen pixels.
func letters(c canvas, x0, y0, k int, text string, top, bottom, shadow RGB) {
	each := func(dx, dy int, colour func(row int) RGB) {
		left := x0
		for _, r := range text {
			g := glyphs[r]
			for row, bits := range g.rows {
				for i := range g.width {
					if bits>>(g.width-1-i)&1 == 1 {
						c.rect(left+((7-row)/3+i+dx)*k, y0+(row+dy)*k, k, k, colour(row))
					}
				}
			}
			left += (g.width + 1) * k
		}
	}
	each(1, 1, func(int) RGB { return shadow })
	each(0, 0, func(row int) RGB {
		if row < 4 {
			return top
		}
		return bottom
	})
}

// Title is a line of big letters as text rows, on a plain background
func Title(text string, k int, top, bottom, shadow, bg RGB) []string {
	c := newCanvas(TextWidth(text)*k, letterRows*k)
	c.rect(0, 0, c.w, c.h, bg)
	letters(c, 0, 0, k, text, top, bottom, shadow)
	return strings.Split(c.cells(), "\n")
}

// big letters at the top, where they cover the least play, on a dark band or not
func (c canvas) banner(text string, band bool, t Theme) {
	w := TextWidth(text)
	if w > c.w {
		return
	}
	k := max(1, min(c.w*3/5/w, c.h/4/letterRows))
	h := letterRows * k
	y0 := k + 2
	if band {
		c.rect(0, y0-k-1, c.w, 1, t.Marker)
		c.rect(0, y0-k, c.w, h+2*k, t.Out)
		c.rect(0, y0+h+k, c.w, 1, t.Marker)
	}
	letters(c, (c.w-w*k)/2, y0, k, text, t.Marker, t.Gold, t.Shade)
}
