// package replay stores a match as its seed plus every action, which is
// all the sim needs to play it again exactly.
package replay

import (
	"compress/gzip"
	"encoding/gob"
	"fmt"
	"os"

	"github.com/GutoPin/kickoff.sh/internal/sim"
)

const format = 1

type Recording struct {
	Format  int
	Seed    uint64
	Length  int
	Names   [2]string      // home and away, empty for the default teams
	Actions [][]sim.Action // one row per tick
}

func New(seed uint64, length int) *Recording {
	return &Recording{Format: format, Seed: seed, Length: length}
}

// copies the row, callers reuse their slice
func (r *Recording) Add(acts []sim.Action) {
	r.Actions = append(r.Actions, append([]sim.Action(nil), acts...))
}

// the match at kickoff, ready to be stepped through the actions
func (r *Recording) World() *sim.World {
	w := sim.NewMatch(r.Seed)
	w.Length = r.Length
	return w
}

func (r *Recording) Save(path string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	z := gzip.NewWriter(f)
	if err := gob.NewEncoder(z).Encode(r); err != nil {
		f.Close()
		return err
	}
	if err := z.Close(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func Load(path string) (*Recording, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		return nil, fmt.Errorf("%s is not a kickoff replay: %w", path, err)
	}
	var r Recording
	if err := gob.NewDecoder(z).Decode(&r); err != nil {
		return nil, fmt.Errorf("%s is not a kickoff replay: %w", path, err)
	}
	if r.Format != format || r.Length <= 0 {
		return nil, fmt.Errorf("%s was saved by another version of kickoff", path)
	}
	return &r, nil
}
