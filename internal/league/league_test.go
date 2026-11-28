package league

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/GutoPin/kickoff.sh/internal/replay"
)

func TestLeagueTable(t *testing.T) {
	var entries []Entry
	for _, arg := range []string{"cpu:easy", "cpu:normal", "cpu:hard"} {
		e, err := Parse(arg)
		if err != nil {
			t.Fatal(err)
		}
		entries = append(entries, e)
	}
	dir := t.TempDir()
	rows, err := Run(entries, Config{Rounds: 2, Minutes: 1, Seed: 1, Save: dir})
	if err != nil {
		t.Fatal(err)
	}
	var games, goalsFor, goalsAgainst int
	for i, r := range rows {
		// three teams, home and away, twice: eight matches each
		if r.Played != 8 || r.Won+r.Drawn+r.Lost != 8 {
			t.Fatalf("%s: %+v", r.Name, r)
		}
		if i > 0 && r.Points() > rows[i-1].Points() {
			t.Fatalf("table is not sorted: %+v", rows)
		}
		games += r.Played
		goalsFor += r.For
		goalsAgainst += r.Against
	}
	if games != 24 || goalsFor != goalsAgainst {
		t.Fatalf("books don't balance: %d games, %d for, %d against", games, goalsFor, goalsAgainst)
	}
	if rows[2].Name != "cpu:easy" {
		t.Fatalf("easy should finish last: %+v", rows)
	}
	saved, _ := filepath.Glob(filepath.Join(dir, "*.kickoff"))
	if len(saved) != 12 {
		t.Fatalf("want 12 replays, got %d", len(saved))
	}
	rec, err := replay.Load(saved[0])
	if err != nil || rec.Names[0] == "" || rec.Names[0] == rec.Names[1] {
		t.Fatalf("replay should carry both team names: %+v, %v", rec.Names, err)
	}
}

func TestParseAndBadLeagues(t *testing.T) {
	if _, err := Parse("cpu:godlike"); err == nil {
		t.Fatal("accepted a level that does not exist")
	}
	if _, err := Parse(filepath.Join(t.TempDir(), "nope.wasm")); err == nil {
		t.Fatal("accepted a missing file")
	}
	path := filepath.Join(t.TempDir(), "my bot.wasm")
	os.WriteFile(path, nil, 0o644)
	e, err := Parse(path)
	if err != nil || e.Name != "my bot" || safe(e.Name) != "my-bot" {
		t.Fatalf("got %+v, %v", e, err)
	}
	if _, err := Run([]Entry{e}, Config{Rounds: 1, Minutes: 1}); err == nil {
		t.Fatal("a league of one should be refused")
	}
	if _, err := Run([]Entry{e, e}, Config{Rounds: 1, Minutes: 1}); err == nil {
		t.Fatal("two teams with one name should be refused")
	}
}
