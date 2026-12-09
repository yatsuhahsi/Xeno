package main

import (
	"fmt"
	"math/rand"
	"testing"
)

func TestForecastFaceRisk(t *testing.T) {
	v := endView(6, 9, 2, 1, []int{1, 2, 3, 4, 5, 7, 8, 10})
	// First 6 still unused: change one of the discarded 6 to deck, and discard a 3.
	v.D[6]--
	v.D[3]++
	v.Left = 8
	f, _ := forecast(v, standard, 64)
	if f[0].LossFirstEnemy <= f[1].LossFirstEnemy {
		t.Fatalf("face should expose 9 to known soldier: %+v", f)
	}
	if f[1].OwnTurns == 0 || f[1].EnemyTurns == 0 {
		t.Fatal("missing continuation")
	}
	fmt.Printf("face 6 risk first enemy %d/64 vs emperor %d/64; scores %.3f %.3f\n", f[0].LossFirstEnemy, f[1].LossFirstEnemy, f[0].Score(), f[1].Score())
}
func TestForecastReproducibleAndComplete(t *testing.T) {
	v := endView(2, 8, 4, 1, []int{1, 3, 4, 5, 6, 7, 9, 10})
	v.EnemyKnown = false
	v.Enemy = uniform(pool(v.D, 2, 8))
	v.EnemyGuard = true
	f, se := forecast(v, standard, 24)
	g, s2 := forecast(v, standard, 24)
	if f != g || se != s2 {
		t.Fatal("same view must reproduce")
	}
	for _, x := range f {
		if x.Wins+x.Losses+x.Draws != 24 || x.LossAtRoot+x.LossFirstEnemy+x.LossOwnNext+x.LossSecondEnemy > x.Losses || x.EnemyTurns > 48 || x.OwnTurns > 24 {
			t.Fatal(x)
		}
	}
}
func TestForecastGameConservation(t *testing.T) {
	old, mode := lookaheadSamples, endgameMode
	defer func() { lookaheadSamples, endgameMode = old, mode }()
	lookaheadSamples = 8
	endgameMode = "heuristic"
	for i := int64(0); i < 12; i++ {
		r := rand.New(rand.NewSource(i))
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
				t.Fatalf("%d %v", i, d)
			}
		}
	}
}
func TestForecastKeepsCertainWin(t *testing.T) {
	v := endView(2, 9, 10, 1, []int{1, 2, 3, 4, 5, 6, 7, 8})
	if forecastChoice(v, standard, 8) != 9 {
		t.Fatal("certain emperor win")
	}
}
