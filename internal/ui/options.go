package ui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"charm.land/lipgloss/v2"

	"github.com/GutoPin/kickoff.sh/internal/ai"
	"github.com/GutoPin/kickoff.sh/internal/narrate"
	"github.com/GutoPin/kickoff.sh/internal/render"
)

type Team struct {
	Name   string
	Colour render.RGB
}

var Teams = []Team{
	{"Ember", render.Hex("#f0643a")},
	{"Glacier", render.Hex("#4ea8de")},
	{"Sun", render.Hex("#f2c230")},
	{"Violet", render.Hex("#a678e2")},
	{"Mint", render.Hex("#4fd1a5")},
	{"Chalk", render.Hex("#ececec")},
}

var pitches = []struct {
	Name            string
	Grass, GrassAlt string
}{
	{"grass", "#2e6b3b", "#296135"},
	{"night", "#1f4a55", "#1b424c"},
	{"clay", "#8a5a3c", "#7f5236"},
}

var minutes = []int{2, 3, 5}

// everything the menu can change, plus what the command line set. the
// menu's part is what gets saved between runs.
type Options struct {
	Level   ai.Level `json:"level"`
	Home    int      `json:"home"` // index into Teams
	Away    int      `json:"away"`
	Pitch   int      `json:"pitch"`
	Minutes int      `json:"minutes"` // index into minutes
	Lang    string   `json:"lang"`
	Sound   bool     `json:"sound"` // ring the terminal bell on goals
	Seed    uint64   `json:"-"`
	Demo    bool     `json:"-"` // cpu against cpu, forever
	Record  string   `json:"-"` // file to save the match to
}

func DefaultOptions() Options {
	return Options{Level: ai.Normal, Home: 0, Away: 1, Minutes: 1, Lang: "en", Sound: true}
}

// take the menu's settings from a file written by Store. a missing or
// damaged file changes nothing: it may have been edited by hand.
func (o *Options) Load(path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	n := *o
	if json.Unmarshal(data, &n) != nil {
		return
	}
	in := func(v, size int) bool { return v >= 0 && v < size }
	if !in(int(n.Level), len(ai.Levels)) || !in(n.Home, len(Teams)) || !in(n.Away, len(Teams)) || n.Home == n.Away ||
		!in(n.Pitch, len(pitches)) || !in(n.Minutes, len(minutes)) || !slices.Contains(narrate.Langs, n.Lang) {
		return
	}
	*o = n
}

func (o Options) Store(path string) error {
	data, err := json.MarshalIndent(o, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

var langNames = map[string]string{"en": "english", "es": "español", "pt": "português"}

func cycle(v, by, n int) int { return (v + by + n) % n }

// step one of the menu's settings forwards or backwards
func (o *Options) Change(item string, by int) {
	switch item {
	case "level":
		o.Level = ai.Level(cycle(int(o.Level), by, len(ai.Levels)))
	case "your team":
		// two teams in the same shirt would be unplayable
		if o.Home = cycle(o.Home, by, len(Teams)); o.Home == o.Away {
			o.Home = cycle(o.Home, by, len(Teams))
		}
	case "rival":
		if o.Away = cycle(o.Away, by, len(Teams)); o.Away == o.Home {
			o.Away = cycle(o.Away, by, len(Teams))
		}
	case "pitch":
		o.Pitch = cycle(o.Pitch, by, len(pitches))
	case "minutes":
		o.Minutes = cycle(o.Minutes, by, len(minutes))
	case "language":
		o.Lang = narrate.Langs[cycle(slices.Index(narrate.Langs, o.Lang), by, len(narrate.Langs))]
	case "sound":
		o.Sound = !o.Sound
	}
}

// how a setting reads on screen, "" for items that are not settings
func (o Options) Value(item string) string {
	team := func(i int) string {
		return bold.Foreground(lipgloss.Color(Teams[i].Colour.String())).Render("■ " + Teams[i].Name)
	}
	switch item {
	case "level":
		return bold.Render(Tr(o.Lang, ai.Levels[o.Level]))
	case "your team":
		return team(o.Home)
	case "rival":
		return team(o.Away)
	case "pitch":
		return bold.Foreground(lipgloss.Color(pitches[o.Pitch].Grass)).Render("■ ") + bold.Render(Tr(o.Lang, pitches[o.Pitch].Name))
	case "minutes":
		return bold.Render(fmt.Sprint(minutes[o.Minutes]))
	case "language":
		return bold.Render(langNames[o.Lang])
	case "sound":
		if o.Sound {
			return bold.Render(Tr(o.Lang, "on"))
		}
		return bold.Render(Tr(o.Lang, "off"))
	}
	return ""
}
func (o Options) theme() render.Theme {
	t := render.Default
	t.Grass, t.GrassAlt = render.Hex(pitches[o.Pitch].Grass), render.Hex(pitches[o.Pitch].GrassAlt)
	t.Teams = [2]render.RGB{Teams[o.Home].Colour, Teams[o.Away].Colour}
	return t
}
