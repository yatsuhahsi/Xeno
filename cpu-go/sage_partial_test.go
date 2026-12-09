package main

import (
	"encoding/csv"
	"fmt"
	"math/rand"
	"os"
	"strconv"
	"testing"
	"time"
)

func partialSageFixture(own, opp, res int, all []int, known bool) Game {
	g := finalSageFixture(own, opp, res, all, known)
	g.Deck = append([]int(nil), all[3:]...)
	return g
}
func TestPartialSageObservation(t *testing.T) {
	choices := []int{2, 4, 8}
	g := partialSageFixture(5, 6, 9, []int{2, 4, 8, 1}, false)
	h := partialSageFixture(5, 1, 6, []int{2, 4, 8, 9}, false)
	observeSageChoices(&g, 0, choices)
	observeSageChoices(&h, 0, choices)
	if g.J[0] != h.J[0] || g.J[1].active() || h.J[1].active() {
		t.Fatal("private leak")
	}
	for i := range choices {
		v := finalSageView(&g, choices, i)
		if v != finalSageView(&h, choices, i) {
			t.Fatal("hidden cards leaked")
		}
		count := 0
		mass := 0.
		sageWorlds(v, 1, func(w Game, p float64, seed int64) {
			count++
			mass += p
			if w.H[1] == 2 || w.H[1] == 4 || w.H[1] == 8 || w.Reserve == 2 || w.Reserve == 4 || w.Reserve == 8 {
				t.Fatal("seen card outside deck")
			}
		})
		if count != 36 || !closeFloat(mass, 1) {
			t.Fatal(count, mass)
		}
	}
	a, b := deepSage(&g, 0, choices, standard, 0)
	x, y := deepSage(&h, 0, choices, standard, 0)
	if a != x || b != y {
		t.Fatal("hidden assignment changed decision")
	}
}
func TestPartialSageBenchmark(t *testing.T) {
	n := 4
	if s := os.Getenv("SAGE_DECK"); s != "" {
		n, _ = strconv.Atoi(s)
	}
	cases := 3
	if s := os.Getenv("SAGE_CASES"); s != "" {
		cases, _ = strconv.Atoi(s)
	}
	f, err := os.Create(fmt.Sprintf("sage_%d.csv", n))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	w := csv.NewWriter(f)
	defer w.Flush()
	w.Write([]string{"case", "before_draw", "own", "seen", "enemy_known", "reserve_exists", "enemy_guard", "old_draw", "old_play", "new_draw", "new_play", "old_ms", "new_ms", "new_score_old_plan", "new_score_new_plan", "legal_actions", "continuation_limit", "fallback"})
	rng := rand.New(rand.NewSource(int64(16000 + n)))
	for i := 0; i < cases; i++ {
		cards := countCards(full)
		rng.Shuffle(len(cards), func(a, b int) { cards[a], cards[b] = cards[b], cards[a] })
		res := cards[2]
		if i%4 == 0 {
			res = 0
		}
		deck := append([]int(nil), cards[3:3+n]...)
		choices := deck[:3]
		g := partialSageFixture(cards[0], cards[1], res, deck, i%3 == 0)
		g.Guard[1] = i%5 == 0
		observeSageChoices(&g, 0, choices)
		start := time.Now()
		a, b := bestSage(&g, 0, choices, standard, 1, 0)
		oldMS := float64(time.Since(start).Microseconds()) / 1000
		start = time.Now()
		x, y := deepSage(&g, 0, choices, standard, 0)
		newMS := float64(time.Since(start).Microseconds()) / 1000
		lim, fallbackUsed := lastDeepLimit, lastDeepFallback
		oldScore, newScore := -1., -1.
		actions := 0
		for j := range choices {
			v := finalSageView(&g, choices, j)
			var z [2]Outcome
			if lim == 0 {
				z = sageOutcomes(v, standard, 1)
			} else {
				boundedDeep(lim, 0, func() { z = sageOutcomes(v, standard, 1) })
			}
			for k, u := range v.Pair {
				if u == 10 {
					continue
				}
				actions++
				if !closeFloat(z[k].Mass(), 1) {
					t.Fatal(i, v, z)
				}
				if j == a && u == b {
					oldScore = z[k].Score()
				}
				if j == x && u == y {
					newScore = z[k].Score()
				}
			}
		}
		if oldScore < 0 || newScore < 0 || newScore+1e-9 < oldScore {
			t.Fatal("invalid comparison", i, oldScore, newScore)
		}
		w.Write([]string{fmt.Sprint(i), fmt.Sprint(n), fmt.Sprint(g.H[0]), fmt.Sprint(choices), fmt.Sprint(g.Known[1]), fmt.Sprint(res != 0), fmt.Sprint(g.Guard[1]), fmt.Sprint(choices[a]), fmt.Sprint(b), fmt.Sprint(choices[x]), fmt.Sprint(y), fmt.Sprintf("%.3f", oldMS), fmt.Sprintf("%.3f", newMS), fmt.Sprintf("%.8f", oldScore), fmt.Sprintf("%.8f", newScore), fmt.Sprint(actions), fmt.Sprint(lim), fmt.Sprint(fallbackUsed)})
		w.Flush()
		t.Logf("deck=%d case=%d old=%.1fms deep=%.1fms %d/%d -> %d/%d score %.4f -> %.4f", n, i, oldMS, newMS, choices[a], b, choices[x], y, oldScore, newScore)
	}
}
