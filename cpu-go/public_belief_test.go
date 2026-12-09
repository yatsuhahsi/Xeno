package main

import "testing"

func TestPublicBeliefFitExhaustedRank(t *testing.T) {
	g := Game{H: [2]int{3, 4}, D: Counts{9: 1}, Public: [2]Dist{uniform(full), uniform(full)}}
	fitPublicAfterAction(&g)
	for p := 0; p < 2; p++ {
		if g.Public[p][9] != 0 || g.Public[p][3] <= 0 {
			t.Fatal(g.Public)
		}
	}
}
func TestPublicBeliefFitKnownCounterpart(t *testing.T) {
	g := Game{H: [2]int{9, 4}, Known: [2]bool{true, false}, Public: [2]Dist{point(9), uniform(full)}}
	fitPublicAfterAction(&g)
	if g.Public[1][9] != 0 || g.Public[0][9] != 1 {
		t.Fatal(g.Public)
	}
	z := g
	z.H[1] = 7
	z.Reserve = 8
	z.Deck = []int{4, 6}
	fitPublicAfterAction(&z)
	for p := 0; p < 2; p++ {
		for i := 1; i <= 10; i++ {
			if absFloat(z.Public[p][i]-g.Public[p][i]) > 1e-12 {
				t.Fatal("private state leak")
			}
		}
	}
}
func absFloat(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}
func TestPublicBeliefFitPlay(t *testing.T) {
	// A guarded opponent is not revealed by a discarded Emperor. All 18 cards accounted for.
	g := Game{H: [2]int{3, 4}, Reserve: 1, Deck: []int{2, 5, 6}, Face: true, Winner: -1, Guard: [2]bool{false, true}}
	g.D = pool(Counts{}, 3, 4, 1, 2, 5, 6, 9)
	g.B = [2]Dist{uniform(pool(g.D, 3)), uniform(pool(g.D, 4))}
	g.Public = [2]Dist{uniform(pool(g.D)), uniform(pool(g.D))}
	z := clone(g)
	publicBeliefFit = false
	play(&z, 0, 9, 9, standard, rng(), false)
	publicBeliefFit = true
	if z.Public[1][9] <= 0 {
		t.Fatal("baseline did not reproduce stale rank")
	}
	play(&g, 0, 9, 9, standard, rng(), false)
	if g.End {
		t.Fatal("unexpected terminal")
	}
	if g.Public[1][9] != 0 {
		t.Fatal(g.Public)
	}
}
