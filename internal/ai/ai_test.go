package ai

import (
	"testing"

	"github.com/GutoPin/kickoff.sh/internal/sim"
)

func TestSameSeedSameMatch(t *testing.T) {
	a := Play(3, Normal, Normal, 60*sim.Hz)
	b := Play(3, Normal, Normal, 60*sim.Hz)
	if a.Hash() != b.Hash() {
		t.Fatal("same seed gave two different matches")
	}
}

func TestMatchesHaveFootballInThem(t *testing.T) {
	var goals, shots, passes int
	for seed := uint64(1); seed <= 20; seed++ {
		w := Play(seed, Normal, Normal, sim.DefaultLength)
		goals += w.Score[0] + w.Score[1]
		shots += w.Stats[0].Shots + w.Stats[1].Shots
		passes += w.Stats[0].Passes + w.Stats[1].Passes
	}
	if goals < 10 || goals > 200 || shots < 60 || passes < 100 {
		t.Fatalf("20 matches: %d goals, %d shots, %d passes", goals, shots, passes)
	}
}

func TestHardBeatsEasy(t *testing.T) {
	var hard, easy int
	for seed := uint64(1); seed <= 30; seed++ {
		// swap sides so the kickoff doesn't favour anyone
		w := Play(seed, Hard, Easy, sim.DefaultLength)
		hard, easy = hard+w.Score[0], easy+w.Score[1]
		w = Play(seed, Easy, Hard, sim.DefaultLength)
		hard, easy = hard+w.Score[1], easy+w.Score[0]
	}
	if hard <= easy {
		t.Fatalf("hard scored %d, easy %d", hard, easy)
	}
}

// one tick of a full match: both teams think, then the sim steps
func BenchmarkTick(b *testing.B) {
	w := sim.NewMatch(1)
	w.Length = 1 << 30
	home, away := New(0, Normal, 1), New(1, Normal, 1)
	acts := make([]sim.Action, len(w.Players))
	for b.Loop() {
		home.Act(w, acts, -1)
		away.Act(w, acts, -1)
		w.Step(acts)
	}
}
