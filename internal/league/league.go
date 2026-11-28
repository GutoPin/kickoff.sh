// package league plays bots and cpu teams against each other, everybody
// against everybody at home and away, and keeps the table.
package league

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/GutoPin/kickoff.sh/internal/ai"
	"github.com/GutoPin/kickoff.sh/internal/bot"
	"github.com/GutoPin/kickoff.sh/internal/replay"
	"github.com/GutoPin/kickoff.sh/internal/sim"
)

// either a wasm file or one of the built in cpu levels
type Entry struct {
	Name  string
	Path  string
	Level ai.Level
}

type Row struct {
	Name               string
	Played, Won, Drawn int
	Lost, For, Against int
	Crashed            int // matches the bot did not finish
}

func (r Row) Points() int { return 3*r.Won + r.Drawn }

type Config struct {
	Rounds  int // times each pair meets at each ground
	Minutes int
	Seed    uint64
	Save    string // directory for a replay of every match, "" for none
	Log     io.Writer
}

type team interface {
	Act(*sim.World, []sim.Action, ...int)
}

// cpu:hard is the built in cpu, anything else is a path to a bot
func Parse(arg string) (Entry, error) {
	if lv, ok := strings.CutPrefix(arg, "cpu:"); ok {
		i := slices.Index(ai.Levels, lv)
		if i < 0 {
			return Entry{}, fmt.Errorf("%s: cpu levels are easy, normal and hard", arg)
		}
		return Entry{Name: arg, Level: ai.Level(i)}, nil
	}
	if _, err := os.Stat(arg); err != nil {
		return Entry{}, err
	}
	return Entry{Name: strings.TrimSuffix(filepath.Base(arg), ".wasm"), Path: arg}, nil
}

// run the whole league and return the table, best first
func Run(entries []Entry, c Config) ([]Row, error) {
	if len(entries) < 2 {
		return nil, fmt.Errorf("a league needs at least two teams")
	}
	names := map[string]bool{}
	for _, e := range entries {
		if names[e.Name] {
			return nil, fmt.Errorf("two teams are called %s", e.Name)
		}
		names[e.Name] = true
	}
	if c.Save != "" {
		if err := os.MkdirAll(c.Save, 0o755); err != nil {
			return nil, err
		}
	}
	rows := make([]Row, len(entries))
	for i, e := range entries {
		rows[i].Name = e.Name
	}
	seed := c.Seed
	for round := range c.Rounds {
		for h := range entries {
			for a := range entries {
				if h == a {
					continue
				}
				if err := c.match(entries, rows, h, a, round, seed); err != nil {
					return nil, err
				}
				seed++
			}
		}
	}
	slices.SortStableFunc(rows, func(x, y Row) int {
		if d := y.Points() - x.Points(); d != 0 {
			return d
		}
		if d := (y.For - y.Against) - (x.For - x.Against); d != 0 {
			return d
		}
		if d := y.For - x.For; d != 0 {
			return d
		}
		return strings.Compare(x.Name, y.Name)
	})
	return rows, nil
}

func (c Config) match(entries []Entry, rows []Row, h, a, round int, seed uint64) error {
	rec := replay.New(seed, c.Minutes*60*sim.Hz)
	rec.Names = [2]string{entries[h].Name, entries[a].Name}
	w := rec.World()
	var sides [2]team
	var bots [2]*bot.Bot
	for t, i := range []int{h, a} {
		e := entries[i]
		if e.Path == "" {
			sides[t] = ai.New(t, e.Level, seed)
			continue
		}
		b, err := bot.Load(e.Path, t)
		if err != nil {
			return err
		}
		defer b.Close()
		sides[t], bots[t] = b, b
	}
	acts := make([]sim.Action, len(w.Players))
	for w.Phase != sim.FullTime {
		sides[0].Act(w, acts)
		sides[1].Act(w, acts)
		rec.Add(acts)
		w.Step(acts)
	}

	note := ""
	for t, i := range []int{h, a} {
		r := &rows[i]
		r.Played++
		r.For += w.Score[t]
		r.Against += w.Score[1-t]
		switch {
		case w.Score[t] > w.Score[1-t]:
			r.Won++
		case w.Score[t] == w.Score[1-t]:
			r.Drawn++
		default:
			r.Lost++
		}
		if bots[t] != nil && bots[t].Err() != nil {
			r.Crashed++
			note += fmt.Sprintf("  (%s stopped: %v)", r.Name, bots[t].Err())
		}
	}
	if c.Log != nil {
		fmt.Fprintf(c.Log, "%s %d - %d %s%s\n", entries[h].Name, w.Score[0], w.Score[1], entries[a].Name, note)
	}
	if c.Save == "" {
		return nil
	}
	name := fmt.Sprintf("%d-%s-v-%s.kickoff", round+1, safe(entries[h].Name), safe(entries[a].Name))
	return rec.Save(filepath.Join(c.Save, name))
}

// team names come from file names and from cpu:level, keep them tame on disk
func safe(name string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			return r
		}
		return '-'
	}, name)
}

func Print(out io.Writer, rows []Row) {
	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', tabwriter.AlignRight)
	fmt.Fprintln(tw, "\tteam\tP\tW\tD\tL\tGF\tGA\tPts\t")
	for i, r := range rows {
		note := ""
		if r.Crashed > 0 {
			note = fmt.Sprintf("  stopped in %d", r.Crashed)
		}
		fmt.Fprintf(tw, "%d\t%s\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%s\n", i+1, r.Name, r.Played, r.Won, r.Drawn, r.Lost, r.For, r.Against, r.Points(), note)
	}
	tw.Flush()
}
