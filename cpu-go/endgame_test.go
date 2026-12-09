package main

import (
	"fmt"
	"math"
	"math/rand"
	"testing"
	"time"
)

func endView(a, b, opp, res int, deck []int) View {
	d := full
	for _, x := range append([]int{a, b, opp, res}, deck...) {
		if x > 0 {
			d[x]--
		}
	}
	return View{Pair: [2]int{a, b}, D: d, Left: len(deck), Reserve: res > 0, Face: true, Enemy: point(opp), EnemyKnown: true, OwnPublic: uniform(pool(d))}
}
func closeFloat(a, b float64) bool { return math.Abs(a-b) < 1e-8 }
func TestExactLastExchange(t *testing.T) {
	v := endView(8, 9, 10, 1, nil)
	z := exactOutcomes(v, standard)
	if !closeFloat(z[0].Win, 1) || !closeFloat(z[1].Loss, 1) {
		t.Fatal(z)
	}
	if exactChoice(v, standard) != 8 {
		t.Fatal("exchange must win")
	}
	v.EnemyGuard = true
	if !closeFloat(exactOutcomes(v, standard)[0].Loss, 1) || !closeFloat(exactOutcomes(v, standard)[1].Loss, 1) {
		t.Fatal("guard")
	}
}
func TestExactEmperor(t *testing.T) {
	v := endView(2, 9, 10, 1, []int{4})
	z := exactOutcomes(v, standard)
	if !closeFloat(z[1].Win, 1) || exactChoice(v, standard) != 9 {
		t.Fatal(z)
	}
}
func TestExactDeathCoin(t *testing.T) {
	v := endView(5, 6, 9, 1, []int{2})
	v.Reserve = false
	v.D[1]++
	z := exactOutcomes(v, standard)
	if !closeFloat(z[0].Win, .5) || !closeFloat(z[0].Loss, .5) {
		t.Fatal(z)
	}
}
func TestExactWorldWeights(t *testing.T) {
	v := endView(2, 8, 4, 3, []int{4, 5, 5, 7, 8})
	v.EnemyKnown = false
	v.Enemy = uniform(pool(v.D, 2, 8))
	m := 0.
	n := 0
	exactWorlds(v, func(g Game, w float64) {
		m += w
		n++
		q := g.D
		for _, x := range append([]int{g.H[0], g.H[1], v.Pair[1], g.Reserve}, g.Deck...) {
			if x > 0 {
				q[x]++
			}
		}
		if q != full {
			t.Fatal(q)
		}
	})
	if !closeFloat(m, 1) || n < 2 {
		t.Fatal(m, n)
	}
}
func TestExactRandomStates(t *testing.T) {
	old := endgameMode
	endgameMode = "heuristic"
	defer func() { endgameMode = old }()
	r := rand.New(rand.NewSource(806))
	var seen [6]int
	maxLeaves := uint64(0)
	start := time.Now()
	for i := 0; i < 100; i++ {
		g := newGame(r)
		for p := 0; !g.End; p = 1 - p {
			if len(g.Deck) <= 6 && len(g.Deck) > 0 && !g.Sage[p] {
				z := clone(g)
				z.Guard[p] = false
				dr := draw(&z)
				z.B[p] = condition(z.B[p], pool(z.D, z.H[p]), dr)
				v := makeView(&z, p, dr, Counts{})
				a, b := v.Pair[0], v.Pair[1]
				if a != b && a != 10 && b != 10 {
					o := exactOutcomes(v, standard)
					for _, x := range o {
						if !closeFloat(x.Mass(), 1) {
							t.Fatal(v, x)
						}
						if x.Leaves > maxLeaves {
							maxLeaves = x.Leaves
						}
					}
					seen[v.Left]++
				}
			}
			turn(&g, p, standard, r, 0)
		}
	}
	for i, n := range seen {
		if n == 0 {
			t.Fatal("missing stage", i)
		}
	}
	fmt.Printf("endgame states by remaining cards 0..5: %v; max terminal branches %d; %.3fs\n", seen, maxLeaves, time.Since(start).Seconds())
}
func TestExactSageMass(t *testing.T) {
	v := endView(3, 4, 6, 1, []int{2, 5, 7, 8, 9})
	v.EnemySage = true
	z := exactOutcomes(v, standard)
	for _, x := range z {
		if !closeFloat(x.Mass(), 1) {
			t.Fatal(x)
		}
	}
}
func TestExactMatchesSample(t *testing.T) {
	v := endView(5, 6, 9, 1, []int{2, 3, 4})
	v.EnemyKnown = false
	v.Enemy = uniform(pool(v.D, 5, 6))
	v.EnemySage = true
	z := exactOutcomes(v, standard)
	r := rand.New(rand.NewSource(123))
	const n = 5000
	for j, u := range v.Pair {
		sum := 0.
		for i := 0; i < n; i++ {
			g := world(v, r)
			play(&g, 0, v.Pair[1], u, standard, r, false)
			if !g.End && len(g.Deck) == 0 {
				finish(&g)
			}
			for p := 1; !g.End; p = 1 - p {
				turn(&g, p, standard, r, -1)
			}
			if g.Winner == 0 {
				sum++
			} else if g.Winner == -1 {
				sum += .5
			}
		}
		s := sum / n
		if math.Abs(s-z[j].Score()) > .035 {
			t.Fatal(j, s, z[j])
		}
		fmt.Printf("action %d: exact %.5f sample %.5f\n", u, z[j].Score(), s)
	}
}

func TestExactGameConservation(t *testing.T) {
	old := endgameMode
	endgameMode = "exact"
	defer func() { endgameMode = old }()
	r := rand.New(rand.NewSource(20261205))
	for i := 0; i < 60; i++ {
		g := newGame(r)
		for p := i % 2; !g.End; p = 1 - p {
			turn(&g, p, standard, r, 0)
			d := g.D
			for _, n := range append([]int{g.H[0], g.H[1], g.Reserve}, g.Deck...) {
				if n > 0 {
					d[n]++
				}
			}
			if d != full {
				t.Fatal(i, d)
			}
		}
	}
}
