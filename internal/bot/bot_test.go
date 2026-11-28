package bot

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/GutoPin/kickoff.sh/internal/ai"
	"github.com/GutoPin/kickoff.sh/internal/sim"
)

// the example bot, built once for the whole package
func chaser(t *testing.T) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), "chaser.wasm")
	cmd := exec.Command("go", "build", "-buildmode=c-shared", "-o", out, "../../examples/bots/chaser")
	cmd.Env = append(os.Environ(), "GOOS=wasip1", "GOARCH=wasm")
	if msg, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("building the example bot: %v\n%s", err, msg)
	}
	return out
}

func play(w *sim.World, home, away interface {
	Act(*sim.World, []sim.Action, ...int)
}) {
	acts := make([]sim.Action, len(w.Players))
	for w.Phase != sim.FullTime {
		home.Act(w, acts)
		away.Act(w, acts)
		w.Step(acts)
	}
}

func TestExampleBotPlaysBothSides(t *testing.T) {
	// this test is about playing, not about speed: a busy ci runner can stall
	TickLimit = 2 * time.Second
	defer func() { TickLimit = 20 * time.Millisecond }()
	path := chaser(t)
	for team := range 2 {
		b, err := Load(path, team)
		if err != nil {
			t.Fatal(err)
		}
		w := sim.NewMatch(1)
		w.Length = 60 * sim.Hz
		cpu := ai.New(1-team, ai.Easy, 1)
		if team == 0 {
			play(w, b, cpu)
		} else {
			play(w, cpu, b)
		}
		b.Close()
		if b.Err() != nil {
			t.Fatalf("team %d: bot stopped: %v", team, b.Err())
		}
		// a bot that got the mirroring wrong would chase shadows and never shoot
		if s := w.Stats[team]; s.Possession < 5*sim.Hz || s.Shots == 0 {
			t.Fatalf("team %d: bot barely played: %+v", team, s)
		}
	}
}

// buffer() returns 0 and tick() never returns
var spinner = []byte{
	0x00, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00,
	0x01, 0x08, 0x02, 0x60, 0x00, 0x01, 0x7f, 0x60, 0x00, 0x00,
	0x03, 0x03, 0x02, 0x00, 0x01,
	0x05, 0x03, 0x01, 0x00, 0x01,
	0x07, 0x1a, 0x03,
	0x06, 'm', 'e', 'm', 'o', 'r', 'y', 0x02, 0x00,
	0x06, 'b', 'u', 'f', 'f', 'e', 'r', 0x00, 0x00,
	0x04, 't', 'i', 'c', 'k', 0x00, 0x01,
	0x0a, 0x0e, 0x02, 0x04, 0x00, 0x41, 0x00, 0x0b, 0x07, 0x00, 0x03, 0x40, 0x0c, 0x00, 0x0b, 0x0b,
}

func TestBotThatNeverReturnsIsStopped(t *testing.T) {
	path := filepath.Join(t.TempDir(), "spinner.wasm")
	os.WriteFile(path, spinner, 0o644)
	b, err := Load(path, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	w := sim.NewMatch(1)
	w.Length = 2 * sim.Hz
	play(w, b, ai.New(1, ai.Easy, 1))
	if b.Err() == nil {
		t.Fatal("a bot stuck in a loop should be stopped")
	}
	if w.Phase != sim.FullTime {
		t.Fatal("the match should carry on without it")
	}
}

func TestLoadRejectsWhatIsNotABot(t *testing.T) {
	dir := t.TempDir()
	text := filepath.Join(dir, "notes.wasm")
	os.WriteFile(text, []byte("not wasm"), 0o644)
	if _, err := Load(text, 0); err == nil {
		t.Fatal("loaded a text file")
	}
	// a valid module with no exports: just the header
	empty := filepath.Join(dir, "empty.wasm")
	os.WriteFile(empty, spinner[:8], 0o644)
	if _, err := Load(empty, 0); err == nil || !strings.Contains(err.Error(), "export") {
		t.Fatalf("want a missing export error, got %v", err)
	}
	if _, err := Load(filepath.Join(dir, "missing.wasm"), 0); err == nil {
		t.Fatal("loaded a file that isn't there")
	}
}

func TestBotAskingForTooMuchMemoryIsRefused(t *testing.T) {
	// the spinner again, but its memory starts at 600 pages, over the limit
	greedy := slices.Concat(spinner[:23], []byte{0x05, 0x04, 0x01, 0x00, 0xd8, 0x04}, spinner[28:])
	path := filepath.Join(t.TempDir(), "greedy.wasm")
	os.WriteFile(path, greedy, 0o644)
	if _, err := Load(path, 0); err == nil {
		t.Fatal("a bot that wants more than the memory limit should not load")
	}
}
