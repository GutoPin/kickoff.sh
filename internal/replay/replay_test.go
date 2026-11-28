package replay

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/GutoPin/kickoff.sh/internal/ai"
	"github.com/GutoPin/kickoff.sh/internal/sim"
)

func TestSavedMatchPlaysBackTheSame(t *testing.T) {
	const length = 40 * sim.Hz
	rec := New(9, length)
	w := rec.World()
	a, b := ai.New(0, ai.Hard, 9), ai.New(1, ai.Normal, 9)
	acts := make([]sim.Action, len(w.Players))
	for w.Phase != sim.FullTime {
		a.Act(w, acts, -1)
		b.Act(w, acts, -1)
		rec.Add(acts)
		w.Step(acts)
	}

	path := filepath.Join(t.TempDir(), "match.kickoff")
	if err := rec.Save(path); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	again := got.World()
	for _, row := range got.Actions {
		again.Step(row)
	}
	if again.Hash() != w.Hash() || again.Score != w.Score {
		t.Fatalf("playback diverged: %v vs %v", again.Score, w.Score)
	}
}

func TestLoadRejectsOtherFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes.txt")
	os.WriteFile(path, []byte("not a replay"), 0o644)
	if _, err := Load(path); err == nil {
		t.Fatal("loaded a text file as a replay")
	}
}
