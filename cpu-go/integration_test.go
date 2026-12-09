package main

import (
	"fmt"
	"math/rand"
	"testing"
)

func withIntegrated(t *testing.T, budget int) {
	t.Helper()
	old, b := integratedEffects, effectSamples
	t.Cleanup(func() { integratedEffects = old; effectSamples = b })
	integratedEffects = true
	effectSamples = budget
}
func TestIntegratedRootExactMatchesLive(t *testing.T) {
	withIntegrated(t, 8)
	// Two target cards are revealed by Emperor; all three worlds must use the
	// same effect search as live play, rather than the pre-v0.7 pickValue rule.
	v := endView(9, 4, 2, 1, []int{3, 7, 8})
	z := exactOutcomes(v, standard)
	if !closeFloat(z[0].Mass(), 1) || !closeFloat(z[1].Mass(), 1) {
		t.Fatal(z)
	}
	var live Outcome
	exactWorlds(v, func(g Game, w float64) {
		playWithEffects(&g, 0, 4, 9, standard, nil, false, 0, 8)
		exactContinue(g, 1, standard, w, &live)
	})
	if !closeFloat(z[0].Win, live.Win) || !closeFloat(z[0].Draw, live.Draw) || !closeFloat(z[0].Loss, live.Loss) {
		t.Fatal(z[0], live)
	}
	fmt.Printf("integrated exact emperor: predicted %.6f live-root %.6f; mass %.6f\n", z[0].Score(), live.Score(), z[0].Mass())
}
func TestIntegratedDropOrderAndCache(t *testing.T) {
	withIntegrated(t, 8)
	v := endView(9, 4, 2, 1, []int{3, 7, 8})
	g := world(v, rng())
	// The same pair must not depend on which was held and which was drawn.
	g.H[0] = 4
	g.D[9]++
	g.Deck = g.Deck[1:]
	a, b := dropView(&g, 0, 2, 3), dropView(&g, 0, 3, 2)
	if a != b {
		t.Fatal("position leak")
	}
	cache := make(effectCache)
	x := cache.choose(a, 9, standard, 8, 2)
	if x != cache.choose(b, 9, standard, 8, 2) || len(cache) != 1 {
		t.Fatal("cache mismatch")
	}
}
func TestIntegratedSageMass(t *testing.T) {
	withIntegrated(t, 8)
	v := endView(3, 7, 6, 1, []int{2, 5, 8, 9})
	v.Extra[2]++
	v.Extra[5]++
	v.EnemyKnown = false
	v.Enemy = uniform(pool(v.D, 3, 7))
	for _, o := range sageOutcomes(v, standard, 8) {
		if !closeFloat(o.Mass(), 1) {
			t.Fatal(o)
		}
	}
}
func TestIntegratedForecast(t *testing.T) {
	withIntegrated(t, 8)
	v := endView(2, 9, 4, 1, []int{1, 3, 4, 5, 6, 7, 8, 10})
	v.EnemyKnown = false
	v.Enemy = uniform(pool(v.D, 2, 9))
	a, se := forecast(v, standard, 8)
	b, se2 := forecast(v, standard, 8)
	if a != b || se != se2 {
		t.Fatal("not reproducible")
	}
	for _, x := range a {
		if x.Wins+x.Draws+x.Losses != 8 {
			t.Fatal(x)
		}
	}
}
func TestIntegratedLiveConservation(t *testing.T) {
	withIntegrated(t, 8)
	old, look := endgameMode, lookaheadSamples
	t.Cleanup(func() { endgameMode = old; lookaheadSamples = look })
	endgameMode = "exact"
	lookaheadSamples = 8
	for i := 0; i < 4; i++ {
		r := rand.New(rand.NewSource(810 + int64(i)))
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

// v0.14 changes continuation beliefs after Sage/forced draws; pin the new
// conditional model values, including the original integration improvement.
func TestIntegratedChangesRootValue(t *testing.T) {
	withIntegrated(t, 8)
	original := standard
	defer func() { standard = original }()
	for _, tc := range []struct {
		name          string
		config        Config
		before, after float64
	}{
		{"previous", Config{.66, .75, 1, 1, 1, 1, .90}, .3833333333333335, .4875000000000004},
		{"OLD3", original, .3833333333333335, .5208333333333335},
	} {
		t.Run(tc.name, func(t *testing.T) {
			standard = tc.config
			v := endView(6, 1, 7, 3, []int{5, 6, 2})
			v.EnemyKnown = false
			v.Enemy = uniform(pool(v.D, 6, 1))
			integratedEffects = false
			before := exactOutcomes(v, standard)
			integratedEffects = true
			after := exactOutcomes(v, standard)
			if !closeFloat(before[1].Score(), tc.before) || !closeFloat(after[1].Score(), tc.after) || !closeFloat(before[1].Mass(), 1) || !closeFloat(after[1].Mass(), 1) {
				t.Fatal(before, after)
			}
			fmt.Printf("boy %s: separate %.6f integrated %.6f\n", tc.name, before[1].Score(), after[1].Score())
		})
	}
}
