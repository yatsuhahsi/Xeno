package main

import (
	"math/rand"
	"testing"
)

func BenchmarkThreatOpening(b *testing.B) {
	v := View{Pair: [2]int{2, 9}, Left: 14, Reserve: true, Face: true, Enemy: uniform(pool(Counts{}, 2, 9)), OwnPublic: uniform(full), EnemyPublic: uniform(full)}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = detailedThreat(9, 2, v, standard)
		_ = detailedThreat(2, 9, v, standard)
	}
}
func BenchmarkIntegratedGame(b *testing.B) {
	old, oldE, oldL, oldI := endgameMode, effectSamples, lookaheadSamples, integratedEffects
	defer func() { endgameMode, effectSamples, lookaheadSamples, integratedEffects = old, oldE, oldL, oldI }()
	endgameMode = "exact"
	effectSamples = 8
	lookaheadSamples = 8
	integratedEffects = true
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = runGame(806, [2]Config{standard, standard}, 0, 0)
	}
}

func TestFastThreatEquivalence(t *testing.T) {
	for i := int64(0); i < 40; i++ {
		r := rand.New(rand.NewSource(i + 401))
		g := newGame(r)
		for p := 0; !g.End; p = 1 - p {
			dr, was := drawForTurn(&g, p, standard, r, 0)
			v := makeView(&g, p, dr, Counts{})
			v.RootSage = was
			for j, u := range v.Pair {
				if u == 10 {
					continue
				}
				k := v.Pair[1-j]
				a, b := detailedThreat(u, k, v, standard), referenceThreatV07(u, k, v, standard)
				if a != b {
					t.Fatalf("seed=%d pair=%v use=%d fast=%+v old=%+v", i, v.Pair, u, a, b)
				}
			}
			play(&g, p, dr, policy(v, standard), standard, r, was)
			if !g.End && len(g.Deck) == 0 {
				finish(&g)
			}
		}
	}
}
