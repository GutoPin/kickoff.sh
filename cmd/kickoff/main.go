// command kickoff is arcade five a side football in the terminal.
package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/GutoPin/kickoff.sh/internal/ui"
)

const version = "0.1.0"

func main() {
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
