package main

import (
	"fmt"
	"math/rand"
	"testing"
)

func testEffectView(own, opp, res int, deck []int, pair [2]int) EffectView {
	d := full
	for _, x := range append([]int{own, opp, res, pair[0], pair[1]}, deck...) {
		if x > 0 {
			d[x]--
		}
	}
	return EffectView{Own: own, Left: len(deck), D: d, Reserve: res > 0, Face: true, Enemy: point(opp), OwnPublic: uniform(pool(d)), Pair: pair}
}
func TestEffectPublicDropShowdown(t *testing.T) {
	v := testEffectView(7, 0, 1, nil, [2]int{2, 8})
	z := dropOutcomes(v, 9, standard, 8)
	if !closeFloat(z[0].Loss, 1) || !closeFloat(z[1].Win, 1) || bestDrop(v, 9, standard, 8, 2) != 8 {
		t.Fatal(z)
	}
	fmt.Printf("public execution: drop 2 %.2f, drop 8 %.2f\n", z[0].Score(), z[1].Score())
}
func TestEffectHeroExecution(t *testing.T) {
	v := testEffectView(7, 0, 9, nil, [2]int{1, 10})
	a := dropOutcomes(v, 9, standard, 8)
	b := dropOutcomes(v, 1, standard, 8)
	if !closeFloat(a[1].Win, 1) || !closeFloat(b[1].Loss, 1) || bestDrop(v, 9, standard, 8, 1) != 10 {
		t.Fatal(a, b)
	}
}
func TestEffectGuessWinRatherThanHit(t *testing.T) {
	v := testEffectView(8, 1, 9, nil, [2]int{})
	v.Enemy = Dist{1: .8, 9: .2}
	o := guessOutcomes(v, standard, 8)
	if !closeFloat(o[1].Score(), .8) || !closeFloat(o[9].Score(), 1) || bestEffectGuess(v, standard, 8, 1) != 9 {
		t.Fatal(o)
	}
	fmt.Printf("soldier: guess 1 (80%% hit) %.2f; guess 9 (20%% hit) %.2f\n", o[1].Score(), o[9].Score())
}
func TestEffectGuessRebirth(t *testing.T) {
	v := testEffectView(7, 10, 1, nil, [2]int{})
	o := guessOutcomes(v, standard, 8)
	if !closeFloat(o[10].Win, 1) || !closeFloat(o[1].Loss, 1) {
		t.Fatal(o)
	}
}
func TestEffectViewNoHiddenData(t *testing.T) {
	v := endView(3, 9, 4, 1, []int{2, 5, 7, 8})
	g := world(v, rng())
	g.D[9]++
	a := singleView(&g, 0)
	g.Deck[0], g.Reserve = g.Reserve, g.Deck[0]
	g.Deck[1], g.H[1] = g.H[1], g.Deck[1]
	if a != singleView(&g, 0) {
		t.Fatal("hidden info changed decision view")
	}
	if dropView(&g, 0, 2, 8) != dropView(&g, 0, 8, 2) {
		t.Fatal("target card order leaks")
	}
}
func TestEffectSageKnownReturns(t *testing.T) {
	v := endView(3, 7, 6, 1, []int{2, 5, 8, 9})
	v.Extra[2]++
	v.Extra[5]++
	v.EnemyKnown = false
	v.Enemy = uniform(pool(v.D, 3, 7))
	m := 0.
	sageWorlds(v, 8, func(g Game, w float64, _ int64) {
		m += w
		if g.Reserve == 2 || g.Reserve == 5 || g.H[1] == 2 || g.H[1] == 5 {
			t.Fatal("known returned cards cannot be hidden elsewhere")
		}
		d := g.D
		d[7]++
		for _, x := range append([]int{g.H[0], g.H[1], g.Reserve}, g.Deck...) {
			d[x]++
		}
		if d != full {
			t.Fatal(d)
		}
	})
	if !closeFloat(m, 1) {
		t.Fatal(m)
	}
	for i, o := range sageOutcomes(v, standard, 8) {
		if !closeFloat(o.Mass(), 1) {
			t.Fatal(i, o)
		}
	}
}
func TestEffectSageSelectAndPlay(t *testing.T) {
	v := endView(8, 2, 10, 0, []int{3})
	v.Reserve = false
	g := Game{H: [2]int{8, 10}, D: v.D, Face: true, Known: [2]bool{false, true}, B: [2]Dist{point(10), point(8)}, Public: [2]Dist{uniform(pool(v.D)), point(10)}, Winner: -1}
	// Both candidates have already been removed from the deck.
	ix, u := bestSage(&g, 0, []int{2, 3}, standard, 8, 1)
	if ix != 0 || u != 2 {
		t.Fatal(ix, u)
	}
}
func TestEffectGameConservation(t *testing.T) {
	old, mode, look := effectSamples, endgameMode, lookaheadSamples
	defer func() { effectSamples, endgameMode, lookaheadSamples = old, mode, look }()
	effectSamples = 8
	endgameMode = "heuristic"
	lookaheadSamples = 0
	for i := int64(0); i < 30; i++ {
		r := rand.New(rand.NewSource(i + 900))
		g := newGame(r)
		for p := 0; !g.End; p = 1 - p {
			turn(&g, p, standard, r, 0)
			d := g.D
			for _, x := range append([]int{g.H[0], g.H[1], g.Reserve}, g.Deck...) {
				if x > 0 {
					d[x]++
				}
			}
			if d != full {
				t.Fatal(i, d)
			}
			if !g.End {
				for j := 0; j < 2; j++ {
					if g.B[j][g.H[1-j]] <= 0 || !closeFloat(avg(g.B[j], func(int) float64 { return 1 }), 1) {
						t.Fatal(i, g.B, g.H)
					}
				}
			}
		}
	}
}
