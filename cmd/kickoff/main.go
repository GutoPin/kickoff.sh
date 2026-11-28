// command kickoff is arcade five a side football in the terminal.
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/GutoPin/kickoff.sh/internal/ai"
	"github.com/GutoPin/kickoff.sh/internal/league"
	"github.com/GutoPin/kickoff.sh/internal/narrate"
	"github.com/GutoPin/kickoff.sh/internal/replay"
	"github.com/GutoPin/kickoff.sh/internal/server"
	"github.com/GutoPin/kickoff.sh/internal/sim"
	"github.com/GutoPin/kickoff.sh/internal/ui"
)

const version = "0.1.0"

const usage = `kickoff is five a side football in the terminal.

Usage:
  kickoff                 menu, then a match against the cpu
  kickoff --demo          cpu against cpu, until you leave
  kickoff replay FILE     watch a match saved with --record
  kickoff sim             play matches without a screen and print the stats
  kickoff serve           host matches over ssh (--addr HOST:PORT, --key FILE)
  kickoff league TEAM...  a league between bots (file.wasm) and cpu:easy|normal|hard
  kickoff update          install the latest version from the main branch

Flags:
  --level L      easy, normal or hard
  --lang L       en, es or pt
                 both default to what the menu was left on
  --seed N       play this exact match again
  --record FILE  save the match when it ends
  --version

sim flags: --matches N --seed N --home L --away L --minutes N
league flags: --rounds N --minutes N --seed N --save DIR
`

// headless matches, cpu against cpu, to tune the ai with numbers
func runSim(args []string) error {
	fs := flag.NewFlagSet("sim", flag.ExitOnError)
	n := fs.Int("matches", 100, "how many matches to play")
	seed := fs.Uint64("seed", 1, "seed of the first match")
	home := fs.String("home", "normal", "home level: easy, normal or hard")
	away := fs.String("away", "normal", "away level")
	mins := fs.Int("minutes", 3, "match length")
	fs.Parse(args)
	h, a := slices.Index(ai.Levels, *home), slices.Index(ai.Levels, *away)
	if h < 0 || a < 0 || *n < 1 || *mins < 1 {
		return fmt.Errorf("levels are easy, normal or hard; matches and minutes at least 1")
	}

	start := time.Now()
	var wins [3]int // home, draw, away
	var total [2]sim.Stats
	var goals [2]int
	for i := range *n {
		w := ai.Play(*seed+uint64(i), ai.Level(h), ai.Level(a), *mins*60*sim.Hz)
		switch {
		case w.Score[0] > w.Score[1]:
			wins[0]++
		case w.Score[0] == w.Score[1]:
			wins[1]++
		default:
			wins[2]++
		}
		for t := range 2 {
			goals[t] += w.Score[t]
			total[t].Possession += w.Stats[t].Possession
			total[t].Shots += w.Stats[t].Shots
			total[t].Passes += w.Stats[t].Passes
			total[t].Tackles += w.Stats[t].Tackles
			total[t].Saves += w.Stats[t].Saves
		}
	}
	per := func(v int) float64 { return float64(v) / float64(*n) }
	fmt.Printf("%d matches of %d min, %s v %s, seeds %d-%d (%.1fs)\n\n", *n, *mins, *home, *away, *seed, *seed+uint64(*n)-1, time.Since(start).Seconds())
	fmt.Printf("home wins %d   draws %d   away wins %d\n\n", wins[0], wins[1], wins[2])
	fmt.Printf("%-12s %8s %8s\n", "per match", "home", "away")
	fmt.Printf("%-12s %8.2f %8.2f\n", "goals", per(goals[0]), per(goals[1]))
	fmt.Printf("%-12s %8.1f %8.1f\n", "shots", per(total[0].Shots), per(total[1].Shots))
	fmt.Printf("%-12s %8.1f %8.1f\n", "passes", per(total[0].Passes), per(total[1].Passes))
	fmt.Printf("%-12s %8.1f %8.1f\n", "tackles", per(total[0].Tackles), per(total[1].Tackles))
	fmt.Printf("%-12s %8.1f %8.1f\n", "saves", per(total[0].Saves), per(total[1].Saves))
	poss := total[0].Possession + total[1].Possession
	fmt.Printf("%-12s %7.0f%% %7.0f%%\n", "possession", 100*float64(total[0].Possession)/float64(poss), 100*float64(total[1].Possession)/float64(poss))
	return nil
}

// bots and cpu teams, everybody against everybody
func runLeague(args []string) error {
	fs := flag.NewFlagSet("league", flag.ExitOnError)
	c := league.Config{Log: os.Stdout}
	fs.IntVar(&c.Rounds, "rounds", 1, "times each pair meets at each ground")
	fs.IntVar(&c.Minutes, "minutes", 3, "match length")
	fs.Uint64Var(&c.Seed, "seed", 1, "seed of the first match")
	fs.StringVar(&c.Save, "save", "", "directory for a replay of every match")
	fs.Parse(args)
	if c.Rounds < 1 || c.Minutes < 1 {
		return fmt.Errorf("rounds and minutes at least 1")
	}
	var entries []league.Entry
	for _, arg := range fs.Args() {
		e, err := league.Parse(arg)
		if err != nil {
			return err
		}
		entries = append(entries, e)
	}
	rows, err := league.Run(entries, c)
	if err != nil {
		return err
	}
	fmt.Println()
	league.Print(os.Stdout, rows)
	return nil
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "help" {
		fmt.Print(usage)
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "sim" {
		if err := runSim(os.Args[2:]); err != nil {
			fail(err)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "update" {
		if err := update(); err != nil {
			fail(err)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "league" {
		if err := runLeague(os.Args[2:]); err != nil {
			fail(err)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "serve" {
		fs := flag.NewFlagSet("serve", flag.ExitOnError)
		addr := fs.String("addr", "localhost:2222", "address to listen on")
		key := fs.String("key", "", "host key file, made on first run")
		fs.Parse(os.Args[2:])
		if *key == "" {
			dir, err := os.UserConfigDir()
			if err != nil {
				fail(err)
			}
			*key = filepath.Join(dir, "kickoff", "host_key")
		}
		if err := server.Serve(*addr, *key); err != nil {
			fail(err)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "replay" {
		if len(os.Args) != 3 {
			fail(fmt.Errorf("usage: kickoff replay FILE"))
		}
		rec, err := replay.Load(os.Args[2])
		if err != nil {
			fail(err)
		}
		o, _ := settings()
		run(ui.NewReplay(o, rec))
		return
	}

	o, config := settings()
	flag.Usage = func() { fmt.Fprint(os.Stderr, usage) }
	flag.Uint64Var(&o.Seed, "seed", 0, "")
	flag.BoolVar(&o.Demo, "demo", false, "")
	flag.StringVar(&o.Record, "record", "", "")
	lang := flag.String("lang", o.Lang, "")
	level := flag.String("level", ai.Levels[o.Level], "")
	showVersion := flag.Bool("version", false, "")
	flag.Parse()

	if *showVersion {
		fmt.Println("kickoff", fullVersion())
		return
	}
	lv := slices.Index(ai.Levels, *level)
	if lv < 0 || !slices.Contains(narrate.Langs, *lang) || flag.NArg() > 0 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	o.Level, o.Lang = ai.Level(lv), *lang
	if o.Seed == 0 {
		o.Seed = uint64(time.Now().UnixNano())
	}
	app := ui.NewApp(o)
	app.Config = config
	run(app)
}

// what the menu was left on last time, and the file it is kept in
func settings() (ui.Options, string) {
	o := ui.DefaultOptions()
	o.Lang = narrate.SystemLang()
	dir, err := os.UserConfigDir()
	if err != nil {
		return o, ""
	}
	path := filepath.Join(dir, "kickoff", "config.json")
	o.Load(path)
	return o, path
}

// installs come straight from the main branch, so the number alone doesn't
// say which build this is: add the commit.
func fullVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return version
	}
	for _, s := range info.Settings {
		if s.Key == "vcs.revision" && len(s.Value) >= 7 {
			return version + " (" + s.Value[:7] + ")"
		}
	}
	// go install records the module version, which names the commit
	if v := info.Main.Version; v != "" && v != "(devel)" {
		return version + " (" + v + ")"
	}
	return version
}

// go's proxy and checksum database can lag behind a fresh push, so skip
// them for this module only.
func update() error {
	fmt.Println("kickoff", fullVersion())
	cmd := exec.Command("go", "install", "github.com/GutoPin/kickoff.sh/cmd/kickoff@main")
	cmd.Env = append(os.Environ(), "GOPRIVATE=github.com/GutoPin/kickoff.sh")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("go install failed (%v); updating needs Go 1.26 or newer and git", err)
	}
	fmt.Println("updated to the latest main")
	return nil
}

func run(app *ui.App) {
	if _, err := tea.NewProgram(app).Run(); err != nil {
		fail(err)
	}
	if app.Err != nil {
		fail(app.Err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "kickoff:", err)
	os.Exit(1)
}
