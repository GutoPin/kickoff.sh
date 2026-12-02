package render

import (
	"regexp"
	"strings"
	"testing"

	"github.com/GutoPin/kickoff.sh/internal/sim"
)

var sgr = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func TestPitchFillsTheGivenCells(t *testing.T) {
	w := sim.New(1, []int{0, 1})
	for _, size := range [][2]int{{80, 22}, {110, 30}, {200, 60}, {20, 5}} {
		cols, rows := size[0], size[1]
		lines := strings.Split(Pitch(w, Fit(cols, rows), Default, View{Player: 0, Target: 1, Banner: "GOAL", Replay: "REPLAY", Cheer: true}), "\n")
		if len(lines) != rows {
			t.Fatalf("%dx%d: got %d lines", cols, rows, len(lines))
		}
		for i, l := range lines {
			if n := len([]rune(sgr.ReplaceAllString(l, ""))); n != cols {
				t.Fatalf("%dx%d: line %d has %d cells", cols, rows, i, n)
			}
		}
	}
}

func TestPitchKeepsItsShape(t *testing.T) {
	// a tall narrow terminal should letterbox, not stretch
	f := Fit(60, 60)
	wide := f.scale * (sim.W + 2*padX)
	if wide > 60 || f.offY <= 0 {
		t.Fatalf("pitch should be centred vertically: scale=%v offY=%v", f.scale, f.offY)
	}
}

func BenchmarkPitch(b *testing.B) {
	w := sim.NewMatch(1)
	f := Fit(120, 40)
	for b.Loop() {
		Pitch(w, f, Default, View{Player: 0, Target: -1})
	}
}
