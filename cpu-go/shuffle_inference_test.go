package main

import (
	"math"
	"testing"
)

// Both possibilities (old rank was discarded or newly drawn rank was discarded)
// are required. With equal preferences, the conditional posterior is 2:1.
func TestShuffledOriginsMarginalized(t *testing.T) {
	var p Counts
	p[2], p[3], p[4] = 1, 1, 1
	prior := Dist{2: .5, 3: .5}
	c := standard
	c.Rational = .5
	v := View{Left: 8, Face: true, Enemy: uniform(full), OwnPublic: uniform(full)}
	got := infer(prior, p, 2, v, 0, c, false)
	if math.Abs(got[3]-2.0/3) > 1e-9 || math.Abs(got[4]-1.0/3) > 1e-9 {
		t.Fatalf("posterior %v", got)
	}
	// Actual pair order in the caller's view must not affect this update.
	v.Pair = [2]int{10, 9}
	if infer(prior, p, 2, v, 0, c, false) != got {
		t.Fatal("actual pair leaked")
	}
}

func TestShuffledKnownRankDeduction(t *testing.T) {
	g := fixture(8, 3, 4, 1, []int{5, 6}, Counts{})
	play(&g, 0, 4, 4, standard, rng(), false)
	if !g.Known[0] || g.B[1][8] != 1 {
		t.Fatal("known 8 survives different discard")
	}
	g = fixture(8, 3, 4, 1, []int{5, 6}, Counts{})
	g.Guard[1] = true
	play(&g, 0, 4, 8, standard, rng(), false)
	if g.Known[0] || g.B[1][4] <= 0 {
		t.Fatal("known old rank discarded; new rank not revealed")
	}
}

func TestPublicKnownCounterpartExcluded(t *testing.T) {
	g := fixture(3, 9, 4, 1, []int{5, 6}, Counts{})
	g.Known[0] = false
	g.Public[0] = uniform(full)
	g.B[1] = uniform(pool(g.D, 9))
	play(&g, 0, 4, 4, standard, rng(), false)
	if g.Public[0][9] != 0 {
		t.Fatal("public mirror assigned unique 9 to both players")
	}
}
