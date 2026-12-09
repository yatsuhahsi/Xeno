package main

import (
	"encoding/csv"
	"fmt"
	"math/rand"
	"os"
	"testing"
	"time"
)

func TestLateQuality027(t *testing.T) {
	if os.Getenv("LATE_027") == "" {
		t.Skip()
	}
	f, e := os.Create("results/late_027.csv")
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	w := csv.NewWriter(f)
	defer w.Flush()
	w.Write([]string{"game", "left", "pair", "baseline", "deep", "base0", "base1", "deep0", "deep1", "seconds", "completed", "depth", "staged_choice", "staged_matches"})
	lookaheadSamples, effectSamples, integratedEffects = 0, 0, true
	endgameMode = "heuristic"
	counts := [6]int{}
	for i := 0; i < 1000 && counts[1]+counts[2]+counts[3] < 60; i++ {
		r := rand.New(rand.NewSource(271200 + int64(i)))
		g := newGame(r)
		for p := 0; !g.End; p = 1 - p {
			if len(g.Deck) >= 2 && len(g.Deck) <= 4 && !g.Sage[p] && counts[len(g.Deck)-1] < 20 {
				h := clone(g)
				h.Guard[p] = false
				dr := draw(&h)
				observeOwnDraw(&h, p, dr)
				v := makeView(&h, p, dr, Counts{})
				a, b := v.Pair[0], v.Pair[1]
				forced, _ := safetyChoice(v, standard)
				if a != b && a != 10 && b != 10 && forced == 0 {
					counts[v.Left]++
					endgameMode = "exact"
					effectSamples = 24
					st := time.Now()
					done := beginDecisionTurn()
					var base, deep [2]Outcome
					bu, du, dep := 0, 0, 0
					ok := trySearch(func() { base = exactOutcomes(v, standard); bu = reviewChoice(v, base) })
					if ok {
						ok = trySearch(func() {
							for _, lim := range []int{2} {
								if boundedDeep(lim, deepNodeCap, func() { deep = exactOutcomes(v, standard) }) {
									dep = lim
									du = reviewChoice(v, deep)
									break
								}
							}
						}) && dep > 0
					}
					done()
					if ok {
						for _, z := range deep {
							if !closeFloat(z.Mass(), 1) {
								t.Fatal(z)
							}
						}
					}
					elapsed := time.Since(st).Seconds()
					done = beginDecisionTurn()
					live := stagedDeepChoice(v, standard, policy(v, standard))
					done()
					if ok && live != du {
						t.Fatal("staged decision differs", v, live, du)
					}
					w.Write([]string{fmt.Sprint(i), fmt.Sprint(v.Left), fmt.Sprint(v.Pair), fmt.Sprint(bu), fmt.Sprint(du), fmt.Sprint(base[0].Score()), fmt.Sprint(base[1].Score()), fmt.Sprint(deep[0].Score()), fmt.Sprint(deep[1].Score()), fmt.Sprint(elapsed), fmt.Sprint(ok), fmt.Sprint(dep), fmt.Sprint(live), fmt.Sprint(live == du)})
					w.Flush()
					t.Logf("case %d left=%d %v %d -> %d %.3f/%.3f -> %.3f/%.3f %.2fs complete=%v depth=%d", i, v.Left, v.Pair, bu, du, base[0].Score(), base[1].Score(), deep[0].Score(), deep[1].Score(), elapsed, ok, dep)
					endgameMode = "heuristic"
					effectSamples = 0
				}
			}
			turn(&g, p, standard, r, 0)
		}
	}
	t.Logf("counts=%v", counts)
}
