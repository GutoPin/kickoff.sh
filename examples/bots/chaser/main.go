//go:build wasip1

// a small bot to start from. build it with:
//
//	GOOS=wasip1 GOARCH=wasm go build -buildmode=c-shared -o chaser.wasm ./examples/bots/chaser
package main

import (
	"math"
	"unsafe"
)

// see internal/bot for the layout
var buf [64]float32

//go:wasmexport buffer
func buffer() int32 { return int32(uintptr(unsafe.Pointer(&buf[0]))) }

const (
	pass   = 1
	shoot  = 2
	tackle = 4
	sprint = 8
)

// where each of our five waits when he has nothing better to do
var home = [5][2]float32{{3, 28}, {25, 16}, {25, 40}, {45, 32}, {60, 24}}

//go:wasmexport tick
func tick() {
	ballX, ballY, owner := buf[4], buf[5], int(buf[8])
	var me [5][2]float32
	for i := range me {
		me[i] = [2]float32{buf[10+i*4], buf[11+i*4]}
	}

	// whoever of the outfield four is nearest goes for the ball
	chaser, best := 1, float32(math.MaxFloat32)
	for i := 1; i < 5; i++ {
		if d := dist(me[i][0], me[i][1], ballX, ballY); d < best {
			chaser, best = i, d
		}
	}

	for i := range me {
		x, y := me[i][0], me[i][1]
		var mx, my, buttons float32
		switch {
		case owner == i && (i == 0 || x < 30):
			// keeper or deep defender: get rid of it
			mx, buttons = 1, shoot
		case owner == i && x > 76:
			mx, my, buttons = 100-x, 28-y, shoot
		case owner == i:
			mx, my = 100-x, 28-y
		case i == 0:
			// keeper slides along the line with the ball
			ty := ballY
			if ty < 23 {
				ty = 23
			} else if ty > 33 {
				ty = 33
			}
			mx, my = 3-x, ty-y
		case i == chaser:
			mx, my = ballX-x, ballY-y
			if owner >= 5 && best < 3 {
				buttons = tackle
			} else if best > 12 {
				buttons = sprint
			}
		default:
			mx, my = home[i][0]+(ballX-50)*0.5-x, home[i][1]-y
		}
		if l := float32(math.Hypot(float64(mx), float64(my))); l > 1 {
			mx, my = mx/l, my/l
		}
		buf[i*3], buf[i*3+1], buf[i*3+2] = mx, my, buttons
	}
}

func dist(ax, ay, bx, by float32) float32 {
	return float32(math.Hypot(float64(ax-bx), float64(ay-by)))
}

func main() {}
