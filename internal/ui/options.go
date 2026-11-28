package ui

import (
	"github.com/GutoPin/kickoff.sh/internal/ai"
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

// options is everything the menu can change, plus what the command line set.
type Options struct {
	Level      ai.Level
	Home, Away int // index into Teams
	Pitch      int
	Minutes    int // index into minutes
	Lang       string
	Seed       uint64
	Demo       bool   // cpu against cpu, forever
	Record     string // file to save the match to
}

func DefaultOptions() Options {
	return Options{Level: ai.Normal, Home: 0, Away: 1, Minutes: 1, Lang: "en"}
}

func (o Options) theme() render.Theme {
	t := render.Default
	t.Grass, t.GrassAlt = render.Hex(pitches[o.Pitch].Grass), render.Hex(pitches[o.Pitch].GrassAlt)
	t.Teams = [2]render.RGB{Teams[o.Home].Colour, Teams[o.Away].Colour}
	return t
}
