package main

import (
	"math"
	"math/rand"
	"testing"
)

func fixture(a, b, dr, res int, deck []int, disc Counts) Game {
	g := Game{H: [2]int{a, b}, Reserve: res, Deck: append([]int{}, deck...), D: disc, Face: true, Winner: -1}
	g.B = [2]Dist{point(b), point(a)}
	g.Public = [2]Dist{point(a), point(b)}
	g.Known = [2]bool{true, true}
	_ = dr
	return g
}
func rng() *rand.Rand { return rand.New(rand.NewSource(806)) }
func TestConservation(t *testing.T) {
	old := endgameMode
	endgameMode = "heuristic"
	defer func() { endgameMode = old }()
	limit := int64(3000)
	if testing.Short() {
		limit = 300
	}
	for i := int64(0); i < limit; i++ {
		r := rand.New(rand.NewSource(i))
		g := newGame(r)
		for p := 0; !g.End; p = 1 - p {
			turn(&g, p, standard, r, 0)
			d := g.D
			for _, n := range g.H {
				if n > 0 {
					d[n]++
				}
			}
			if g.Reserve > 0 {
				d[g.Reserve]++
			}
			for _, n := range g.Deck {
				d[n]++
			}
			if d != full {
				t.Fatalf("seed %d: %v", i, d)
			}
			for j := 0; j < 2; j++ {
				if !g.End {
					b := g.B[j]
					sum := 0.
					for _, x := range b {
						if x < 0 || math.IsNaN(x) {
							t.Fatal("invalid probability")
						}
						sum += x
					}
					if math.Abs(sum-1) > 1e-8 {
						t.Fatalf("belief %v", b)
					}
					if b[g.H[1-j]] <= 0 {
						t.Fatalf("true hand excluded seed %d: %v actual %d", i, b, g.H[1-j])
					}
				}
			}
		}
	}
}
func TestFaceDuel(t *testing.T) {
	g := fixture(9, 3, 6, 1, []int{4, 5}, Counts{})
	play(&g, 0, 6, 6, standard, rng(), false)
	if g.End || !g.Known[0] || !g.Known[1] || g.B[0][3] != 1 {
		t.Fatal("first 6 must reveal without elimination")
	}
	play(&g, 1, 6, 6, standard, rng(), false)
	if !g.End || g.Winner != 0 {
		t.Fatal("second 6 must resolve duel")
	}
}
func TestGuardExchange(t *testing.T) {
	g := fixture(2, 9, 8, 1, []int{4, 5}, Counts{})
	g.Guard[1] = true
	play(&g, 0, 8, 8, standard, rng(), false)
	if g.H != [2]int{2, 9} {
		t.Fatal("guard must block exchange")
	}
}
func TestHeroRebirth(t *testing.T) {
	g := fixture(3, 10, 2, 7, []int{4, 5}, Counts{})
	if lose(&g, 1, 2) || g.Reserve != 0 || g.H[1] != 7 {
		t.Fatal("hero must revive")
	}
	g = fixture(3, 10, 9, 7, []int{4, 5}, Counts{})
	play(&g, 0, 9, 9, standard, rng(), false)
	if !g.End || g.Winner != 0 || g.Reserve != 7 {
		t.Fatal("emperor must prevent revival")
	}
}
func TestEmptyDeck(t *testing.T) {
	g := fixture(3, 10, 9, 7, nil, Counts{})
	play(&g, 0, 9, 9, standard, rng(), false)
	if g.End || g.H[1] != 10 {
		t.Fatal("9 cannot fire without deck")
	}
	finish(&g)
	if g.Winner != 1 {
		t.Fatal("showdown")
	}
}
func TestForcedBoy(t *testing.T) {
	g := fixture(3, 10, 1, 7, []int{4, 5}, Counts{})
	play(&g, 0, 1, 1, standard, rng(), false)
	if len(g.Deck) != 2 {
		t.Fatal("first 1 must not draw")
	}
	play(&g, 0, 1, 1, standard, rng(), false)
	if len(g.Deck) != 1 {
		t.Fatal("second 1 must draw")
	}
}
func TestNoHiddenView(t *testing.T) {
	r := rng()
	g := newGame(r)
	d := draw(&g)
	v := makeView(&g, 0, d, Counts{})
	g.Deck[0], g.H[1] = g.H[1], g.Deck[0]
	g.Deck[1], g.Reserve = g.Reserve, g.Deck[1]
	if v != makeView(&g, 0, d, Counts{}) {
		t.Fatal("hidden ranks changed view")
	}
}
func TestThreatGuardAndFace(t *testing.T) {
	v := View{Pair: [2]int{2, 8}, Left: 10, Reserve: true, Face: true, EnemyGuard: true, Enemy: uniform(pool(Counts{}, 2, 8)), OwnPublic: uniform(full)}
	if nextThreat(4, 2, v, standard).Total() != 0 {
		t.Fatal("guard should prevent threat")
	}
	z := nextThreat(8, 2, v, standard)
	if z.Duel != 0 || z.Total() > 1 {
		t.Fatal("first 6 is not duel; probability invalid")
	}
}
func TestRollout(t *testing.T) {
	old := endgameMode
	endgameMode = "sample"
	defer func() { endgameMode = old }()
	for i := int64(0); i < 50; i++ {
		w := runGame(i, [2]Config{standard, standard}, 0, 4)
		if w < -1 || w > 1 {
			t.Fatal(w)
		}
	}
}

func TestAllOpeningPairs(t *testing.T) {
	n := 0
	for a := 1; a <= 9; a++ {
		for b := a + 1; b <= 9; b++ {
			n++
			u := opening[a][b]
			if u != a && u != b {
				t.Fatalf("missing pair %d,%d", a, b)
			}
		}
	}
	if n != 36 {
		t.Fatal(n)
	}
}
func TestProjectedForcedAndGuard(t *testing.T) {
	v := View{Pair: [2]int{2, 9}, Left: 8, Reserve: true, Face: true, Enemy: point(10), OwnPublic: uniform(full)}
	// Emperor against known hero immediately wins: no next enemy turn.
	if nextThreat(9, 2, v, standard).Total() != 0 {
		t.Fatal("emperor should end game")
	}
	v.EnemyGuard = true
	var mass float64
	projectedNext(9, 2, v, standard, func(s projected) {
		mass += s.weight
		if s.other != 10 || s.left != 8 {
			t.Fatal("guard must block forced draw")
		}
	})
	if math.Abs(mass-1) > 1e-9 {
		t.Fatal(mass)
	}
	v.EnemyGuard = false
	v.Enemy = point(3)
	mass = 0
	projectedNext(9, 2, v, standard, func(s projected) {
		mass += s.weight
		if s.left != 7 {
			t.Fatal("forced draw consumes one")
		}
	})
	if mass <= 0 || mass > 1+1e-9 {
		t.Fatal(mass)
	}
}
func TestThreatBounds(t *testing.T) {
	r := rng()
	for i := 0; i < 60; i++ {
		g := newGame(r)
		dr := draw(&g)
		v := makeView(&g, 0, dr, Counts{})
		for _, u := range v.Pair {
			if u == 10 {
				continue
			}
			k := v.Pair[0]
			if u == k {
				k = v.Pair[1]
			}
			z := nextThreat(u, k, v, standard).Total()
			if z < 0 || z > 1+1e-8 {
				t.Fatal(z)
			}
		}
	}
}
func TestGuardedEightPreference(t *testing.T) {
	v := View{Pair: [2]int{2, 8}, Left: 12, Reserve: true, Face: true, EnemyGuard: true, Enemy: uniform(pool(Counts{}, 2, 8)), OwnPublic: uniform(full)}
	if policy(v, standard) != 8 {
		t.Fatal("early safe disposal of 8")
	}
}

func TestAllStageRollouts(t *testing.T) {
	old := allStagesRollout
	allStagesRollout = true
	defer func() { allStagesRollout = old }()
	for i := int64(0); i < 10; i++ {
		w := runGame(i, [2]Config{standard, standard}, 0, 4)
		if w < -1 || w > 1 {
			t.Fatal(w)
		}
	}
}
