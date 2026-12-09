package main

import (
	"fmt"
	"math/rand"
	"testing"
	"time"
)

// The deck has already been drawn into choices. Nothing in these fixtures
// reveals the real opponent or reserve unless the caller explicitly says so.
func finalSageFixture(own, opp, res int, choices []int, known bool) Game {
	d := full
	for _, x := range append([]int{own, opp, res}, choices...) {
		if x > 0 {
			d[x]--
		}
	}
	g := Game{H: [2]int{own, opp}, D: d, Reserve: res, Face: true, Winner: -1}
	g.B = [2]Dist{uniform(pool(d, own)), uniform(pool(d, opp))}
	g.Public = [2]Dist{uniform(pool(d)), uniform(pool(d))}
	if known {
		g.Known[1] = true
		g.B[0] = point(opp)
		g.Public[1] = point(opp)
	}
	return g
}
func finalSageView(g *Game, choices []int, i int) View {
	var e Counts
	for k, x := range choices {
		if i != k {
			e[x]++
		}
	}
	v := makeView(g, 0, choices[i], e)
	v.Left += len(choices) - 1
	v.RootSage = true
	return v
}
func TestFinalSageAllVisible(t *testing.T) {
	choices := []int{2, 4, 8}
	g := finalSageFixture(5, 6, 9, choices, false)
	observeSageChoices(&g, 0, choices)
	if !closeFloat(g.J[0][6][9], .5) || !closeFloat(g.J[0][9][6], .5) {
		t.Fatal(g.J[0])
	}
	if g.J[1].active() {
		t.Fatal("leak")
	}
	for i, n := range choices {
		v := finalSageView(&g, choices, i)
		count := 0
		mass := 0.
		sageWorlds(v, 1, func(w Game, p float64, seed int64) {
			count++
			mass += p
			if w.H[1] != 6 && w.H[1] != 9 || w.J[1].active() {
				t.Fatal("invalid world")
			}
		})
		if count != 4 || !closeFloat(mass, 1) {
			t.Fatal(count, mass)
		}
		old := sageOutcomes(v, standard, 1)
		var deep [2]Outcome
		withDeepFinal(func() { deep = sageOutcomes(v, standard, 1) })
		for k, u := range v.Pair {
			if !closeFloat(deep[k].Mass(), 1) {
				t.Fatal(deep)
			}
			t.Logf("draw %d play %d: previous %.6f new W %.6f D %.6f L %.6f score %.6f", n, u, old[k].Score(), deep[k].Win, deep[k].Draw, deep[k].Loss, deep[k].Score())
		}
	}
	ix, u := deepSage(&g, 0, choices, standard, 0)
	t.Logf("chosen draw=%d play=%d", choices[ix], u)
	// Same observations, different real hidden assignment -> same decision.
	h := finalSageFixture(5, 9, 6, choices, false)
	observeSageChoices(&h, 0, choices)
	ix2, u2 := deepSage(&h, 0, choices, standard, 0)
	if ix != ix2 || u != u2 {
		t.Fatal("hidden assignment changed decision", ix, u, ix2, u2)
	}
}
func TestFinalSageKnownAndNoReserve(t *testing.T) {
	for _, res := range []int{0, 1} {
		g := finalSageFixture(7, 9, res, []int{2, 8}, true)
		observeSageChoices(&g, 0, []int{2, 8})
		v := finalSageView(&g, []int{2, 8}, 1)
		if g.J[0][9][res] != 1 {
			t.Fatal(g.J[0])
		}
		withDeepFinal(func() {
			o := sageOutcomes(v, standard, 1)
			for _, x := range o {
				if !closeFloat(x.Mass(), 1) {
					t.Fatal(x)
				}
			}
		})
	}
}
func TestFinalSageOneCard(t *testing.T) {
	g := finalSageFixture(7, 9, 1, []int{8}, true)
	g.Deck = []int{8}
	g.Sage[0] = true
	turn(&g, 0, standard, rand.New(rand.NewSource(1)), 0)
	if !g.End || g.Winner != 0 || g.D[8] != full[8] {
		t.Fatal(g)
	}
}
func TestFinalSageRandom(t *testing.T) {
	start := time.Now()
	r := rand.New(rand.NewSource(151515))
	seen, changed, actions := 0, 0, 0
	for i := 0; i < 100; i++ {
		cards := countCards(full)
		r.Shuffle(len(cards), func(a, b int) { cards[a], cards[b] = cards[b], cards[a] })
		n := 1 + i%3
		res := cards[2]
		if i%4 == 0 {
			res = 0
		}
		choices := append([]int(nil), cards[3:3+n]...)
		g := finalSageFixture(cards[0], cards[1], res, choices, i%3 == 0)
		g.Guard[1] = i%5 == 0
		observeSageChoices(&g, 0, choices)
		a, b := bestSage(&g, 0, choices, standard, 1, 0)
		x, y := deepSage(&g, 0, choices, standard, 0)
		if a != x || b != y {
			changed++
		}
		for j := range choices {
			v := finalSageView(&g, choices, j)
			var z [2]Outcome
			withDeepFinal(func() { z = sageOutcomes(v, standard, 1) })
			for k, u := range v.Pair {
				if u != 10 {
					actions++
					if !closeFloat(z[k].Mass(), 1) {
						t.Fatal(i, v, z)
					}
				}
			}
		}
		if y == 10 || y != g.H[0] && y != choices[x] {
			t.Fatal("illegal", x, y)
		}
		seen++
	}
	fmt.Printf("full-deck Sage cases=%d legal action evaluations=%d changed plans=%d elapsed=%s\n", seen, actions, changed, time.Since(start))
}
