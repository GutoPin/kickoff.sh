// command kickoff is arcade five a side football in the terminal.
package main

import (
	"flag"
	"fmt"
	"os"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/GutoPin/kickoff.sh/internal/ai"
	"github.com/GutoPin/kickoff.sh/internal/sim"
	"github.com/GutoPin/kickoff.sh/internal/ui"
)

const version = "0.1.0"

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

func main() {
	if len(os.Args) > 1 && os.Args[1] == "sim" {
		if err := runSim(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "kickoff:", err)
			os.Exit(1)
		}
		return
	}
	seed := flag.Uint64("seed", 0, "match seed, 0 picks one from the clock")
	showVersion := flag.Bool("version", false, "print the version")
	flag.Parse()

	if *showVersion {
		fmt.Println("kickoff", version)
		return
	}
	if *seed == 0 {
		*seed = uint64(time.Now().UnixNano())
	}
	if _, err := tea.NewProgram(ui.NewMatch(*seed)).Run(); err != nil {
		fmt.Fprintln(os.Stderr, "kickoff:", err)
		os.Exit(1)
	}
}
