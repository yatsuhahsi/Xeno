package main

import (
	"fmt"
	"testing"
	"time"
)

func TestSageEarlyPriority(t *testing.T) {
	for other := 1; other <= 10; other++ {
		if other == 7 {
			continue
		}
		// Construct an ordinary legal opening view, using only public information.
		v := View{Pair: [2]int{7, other}, Left: 14, Reserve: true, Face: true, Enemy: uniform(pool(Counts{}, 7, other)), OwnPublic: uniform(full), EnemyPublic: uniform(full)}
		if policy(v, standard) != 7 {
			t.Fatalf("7/%d: %d", other, policy(v, standard))
		}
		v.Pair = [2]int{other, 7}
		if policy(v, standard) != 7 {
			t.Fatal("hand ordering changed priority", other)
		}
		if other == 8 {
			v.EnemyGuard = true
			if sagePriority(v, standard) != 0 {
				t.Fatal("guarded 8 should be compared")
			}
		}
		v.Left = 5
		if sagePriority(v, standard) != 0 {
			t.Fatal("endgame should be unrestricted")
		}
	}
	// Known non-Hero opponent, no reserve: 2 is a proven win.
	g := finalSageFixture(7, 3, 1, []int{2, 4, 5, 6, 8, 9, 1, 2}, true)
	g.Deck = []int{4, 5, 6, 8, 9, 1, 2}
	v := makeView(&g, 0, 2, Counts{})
	if u, why := safetyChoice(v, standard); u != 2 || why != "proven_win" {
		t.Fatal(u, why)
	}
	if policy(v, standard) != 2 {
		t.Fatal("sage overrode win")
	}
}

func TestSageEarlyHeroPlans(t *testing.T) {
	old := integratedEffects
	integratedEffects = true
	defer func() { integratedEffects = old }()
	for _, tc := range []struct {
		name                   string
		own, opp, res          int
		deck                   []int
		known, ownKnown, guard bool
	}{
		{"hero_unknown", 10, 6, 1, []int{4, 7, 9, 2, 3, 5, 6, 8, 1}, false, false, false},
		{"hero_revealed", 10, 6, 1, []int{4, 7, 9, 2, 3, 5, 6, 8, 1}, false, true, false},
		{"hero_guarded", 10, 6, 1, []int{4, 7, 9, 2, 3, 5, 6, 8, 1}, false, true, true},
		{"soldier", 2, 8, 1, []int{3, 4, 9, 1, 5, 6, 7, 8, 2}, true, false, false},
	} {
		g := partialSageFixture(tc.own, tc.opp, tc.res, tc.deck, tc.known)
		choices := tc.deck[:3]
		g.Known[0] = tc.ownKnown
		if tc.ownKnown {
			g.B[1] = point(tc.own)
			g.Public[0] = point(tc.own)
		}
		g.Guard[1] = tc.guard
		observeSageChoices(&g, 0, choices)
		start := time.Now()
		ix, u := adaptiveSage(&g, 0, choices, standard, 24, 0)
		r := lastSageReport
		if u == 10 || u != g.H[0] && u != choices[ix] {
			t.Fatal("illegal", ix, u)
		}
		t.Logf("%s: samples=%d draw=%d play=%d gap=%.4f se=%.4f elapsed=%v", tc.name, r.N, choices[ix], u, r.Gap, r.SE, time.Since(start))
		for _, p := range r.Plans {
			if len(p.Samples) != r.N || p.Score < 0 || p.Score > 1+1e-9 {
				t.Fatal("invalid sample", p.Index, p.Use, p.Score, len(p.Samples))
			}
			t.Logf("  draw=%d play=%d score=%.6f", choices[p.Index], p.Use, p.Score)
		}
	}
}
func TestSagePairedWorlds(t *testing.T) {
	all := []int{4, 7, 9, 2, 3, 5, 6, 8, 1}
	choices := all[:3]
	g := partialSageFixture(10, 6, 1, all, false)
	observeSageChoices(&g, 0, choices)
	h := partialSageFixture(10, 1, 6, all, false)
	observeSageChoices(&h, 0, choices)
	var first []string
	for _, z := range []*Game{&g, &h} {
		for i := range choices {
			v := finalSageView(z, choices, i)
			var got []string
			sageWorlds(v, 96, func(w Game, mass float64, seed int64) {
				got = append(got, fmt.Sprintf("%d/%d/%d", w.H[1], w.Reserve, seed))
			})
			if first == nil {
				first = got
			} else {
				for j, s := range got {
					if first[j] != s {
						t.Fatal("unpaired world or leaked hidden state", i, j)
					}
				}
			}
		}
	}
	a := sampledSagePlans(&g, 0, choices, standard, 12, 0)
	b := sampledSagePlans(&h, 0, choices, standard, 12, 0)
	for i := range a {
		if a[i].Score != b[i].Score {
			t.Fatal("hidden assignment changed estimate")
		}
	}
}

func TestSageHeroDenialRisk(t *testing.T) {
	all := []int{4, 7, 9, 2, 3, 5, 6, 8, 1}
	choices := all[:3]
	g := partialSageFixture(10, 6, 1, all, false)
	g.Known[0] = true
	g.B[1] = point(10)
	g.Public[0] = point(10)
	observeSageChoices(&g, 0, choices)
	for i, n := range choices {
		v := finalSageView(&g, choices, i)
		r := nextThreat(n, 10, v, standard)
		t.Logf("draw and use %d: emperor risk %.6f total %.6f", n, r.Emperor, r.Total())
		if n == 7 && r.Emperor <= 0 {
			t.Fatal("returned 9 risk ignored")
		}
		if n != 7 && r.Emperor != 0 {
			t.Fatal("spent emperor or guard still has risk")
		}
	}
}
