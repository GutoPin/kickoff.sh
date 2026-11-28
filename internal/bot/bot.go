// package bot runs a team written by somebody else: a webassembly module
// that reads the state of the match and writes back what its players do.
//
// the module exports two functions:
//
//	buffer() i32   address of at least 256 bytes of its memory
//	tick()         called 60 times a second
//
// before each tick the host writes 50 little endian f32 at buffer, and after
// it reads 15 back from the same place. the bot always attacks to the right:
// the host mirrors the pitch for the away side.
//
//	in   0 ticks played     1 match length    2 our goals    3 their goals
//	     4 ball x  5 ball y  6 ball vx  7 ball vy
//	     8 who has the ball: -1 nobody, 0-4 ours, 5-9 theirs      9 unused
//	     10.. ten players, four floats each: x, y, vx, vy.
//	          ours first, keeper in front, then theirs
//	out  five players, three floats each: move x, move y, buttons
//	     buttons: 1 pass, 2 shoot, 4 tackle, 8 sprint, added up
//
// the pitch is 100 by 56, goals at x=0 and x=100 between y=21 and y=35.
package bot

import (
	"context"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"time"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"

	"github.com/GutoPin/kickoff.sh/internal/sim"
)

const (
	memPages  = 512 // 32 MB
	maxFile   = 16 << 20
	loadLimit = 10 * time.Second
	TickLimit = 20 * time.Millisecond

	inFloats  = 50
	outFloats = 15
	bufBytes  = 256
)

// compiled modules are kept, a league loads the same bot for every match
var cache = wazero.NewCompilationCache()

type Bot struct {
	team int
	rt   wazero.Runtime
	mod  api.Module
	tick api.Function
	buf  uint32
	io   [bufBytes]byte
	err  error
}

// load a bot to play for team. the module gets no files, no network and no
// clock: all it can do is compute.
func Load(path string, team int) (*Bot, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if info.Size() > maxFile {
		return nil, fmt.Errorf("%s is larger than %d MB", path, maxFile>>20)
	}
	code, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), loadLimit)
	defer cancel()
	rt := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfig().
		WithMemoryLimitPages(memPages).
		WithCloseOnContextDone(true).
		WithCompilationCache(cache))
	b := &Bot{team: team, rt: rt}
	fail := func(err error) (*Bot, error) {
		b.Close()
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	// toolchains that target wasi import it even if the bot never uses it
	if _, err := wasi_snapshot_preview1.Instantiate(ctx, rt); err != nil {
		return fail(err)
	}
	b.mod, err = rt.InstantiateWithConfig(ctx, code, wazero.NewModuleConfig().WithName("bot").WithStartFunctions("_initialize"))
	if err != nil {
		return fail(err)
	}
	buffer := b.mod.ExportedFunction("buffer")
	b.tick = b.mod.ExportedFunction("tick")
	if buffer == nil || b.tick == nil {
		return fail(fmt.Errorf("the module has to export buffer and tick"))
	}
	if d := buffer.Definition(); len(d.ParamTypes()) != 0 || len(d.ResultTypes()) != 1 || d.ResultTypes()[0] != api.ValueTypeI32 {
		return fail(fmt.Errorf("buffer has to take nothing and return an i32"))
	}
	if d := b.tick.Definition(); len(d.ParamTypes()) != 0 || len(d.ResultTypes()) != 0 {
		return fail(fmt.Errorf("tick has to take nothing and return nothing"))
	}
	res, err := buffer.Call(ctx)
	if err != nil {
		return fail(err)
	}
	b.buf = uint32(res[0])
	if _, ok := b.mod.Memory().Read(b.buf, bufBytes); !ok {
		return fail(fmt.Errorf("buffer points outside the module's memory"))
	}
	return b, nil
}

func (b *Bot) Close() { b.rt.Close(context.Background()) }

// why the bot stopped playing, nil while it is still fine
func (b *Bot) Err() error { return b.err }

// same shape as the cpu's controller. a bot that crashed or ran out of time
// stops for the rest of the match and its players stand still.
func (b *Bot) Act(w *sim.World, acts []sim.Action, _ ...int) {
	mine := b.players(w)
	for _, i := range mine[:5] {
		acts[i] = sim.Action{}
	}
	if b.err != nil {
		return
	}
	b.write(w, mine)
	mem := b.mod.Memory()
	if !mem.Write(b.buf, b.io[:inFloats*4]) {
		b.err = fmt.Errorf("the buffer went away")
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), TickLimit)
	_, err := b.tick.Call(ctx)
	cancel()
	if err != nil {
		b.err = fmt.Errorf("tick %d: %w", w.Tick, err)
		return
	}
	out, ok := mem.Read(b.buf, outFloats*4)
	if !ok {
		b.err = fmt.Errorf("the buffer went away")
		return
	}
	side := float32(sim.Attack(b.team))
	for n, i := range mine[:5] {
		f := func(k int) float32 {
			v := math.Float32frombits(binary.LittleEndian.Uint32(out[(n*3+k)*4:]))
			// never trust a number from outside: nan would poison the whole match
			if v != v || v > 1e6 || v < -1e6 {
				return 0
			}
			return v
		}
		buttons := int(f(2))
		acts[i] = sim.Action{
			Move:   sim.Vec{X: float64(f(0) * side), Y: float64(f(1) * side)}.Limit(1),
			Pass:   buttons&1 != 0,
			Shoot:  buttons&2 != 0,
			Tackle: buttons&4 != 0,
			Sprint: buttons&8 != 0,
		}
	}
}

// player indexes in the order the bot sees them: ours first, keeper in front
func (b *Bot) players(w *sim.World) []int {
	var ours, theirs []int
	for i := range w.Players {
		if w.Players[i].Team == b.team {
			ours = append(ours, i)
		} else {
			theirs = append(theirs, i)
		}
	}
	return append(ours, theirs...)
}

func (b *Bot) write(w *sim.World, order []int) {
	side := sim.Attack(b.team)
	// the away side sees the pitch turned half a circle
	pos := func(v sim.Vec) (float64, float64) {
		if side < 0 {
			return sim.W - v.X, sim.H - v.Y
		}
		return v.X, v.Y
	}
	owner := -1.0
	for n, i := range order {
		if i == w.Ball.Owner {
			owner = float64(n)
		}
	}
	bx, by := pos(w.Ball.Pos)
	in := []float64{
		float64(w.Clock), float64(w.Length), float64(w.Score[b.team]), float64(w.Score[1-b.team]),
		bx, by, w.Ball.Vel.X * side, w.Ball.Vel.Y * side, owner, 0,
	}
	for _, i := range order {
		p := &w.Players[i]
		x, y := pos(p.Pos)
		in = append(in, x, y, p.Vel.X*side, p.Vel.Y*side)
	}
	for k, v := range in {
		binary.LittleEndian.PutUint32(b.io[k*4:], math.Float32bits(float32(v)))
	}
}
