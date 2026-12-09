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

func reviewChoice(v View, z [2]Outcome) int {
	if z[0].Score() > z[1].Score()+1e-10 {
		return v.Pair[0]
	}
	if z[1].Score() > z[0].Score()+1e-10 {
		return v.Pair[1]
	}
	return policy(v, standard)
}
func TestLateReview(t *testing.T) {
	if os.Getenv("LATE_REVIEW") == "" {
		t.Skip()
	}
	f, e := os.Create("results/late_review.csv")
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	w := csv.NewWriter(f)
	defer w.Flush()
	w.Write([]string{"game", "left", "pair", "baseline", "deep", "base0", "base1", "deep0", "deep1", "seconds", "completed", "depth"})
	lookaheadSamples, effectSamples, integratedEffects = 0, 0, true
	endgameMode = "heuristic"
	counts := [6]int{}
	for i := 0; i < 200 && counts[4]+counts[5] < 8; i++ {
		r := rand.New(rand.NewSource(241200 + int64(i)))
		g := newGame(r)
		for p := 0; !g.End; p = 1 - p {
			if len(g.Deck) >= 5 && len(g.Deck) <= 6 && !g.Sage[p] && counts[len(g.Deck)-1] < 4 {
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
							for _, lim := range []int{3, 2} {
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
					w.Write([]string{fmt.Sprint(i), fmt.Sprint(v.Left), fmt.Sprint(v.Pair), fmt.Sprint(bu), fmt.Sprint(du), fmt.Sprint(base[0].Score()), fmt.Sprint(base[1].Score()), fmt.Sprint(deep[0].Score()), fmt.Sprint(deep[1].Score()), fmt.Sprint(elapsed), fmt.Sprint(ok), fmt.Sprint(dep)})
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
func TestIntegratedMatchReview(t *testing.T) {
	s := os.Getenv("MATCH_REVIEW")
	if s == "" {
		t.Skip()
	}
	seed, _ := strconv.ParseInt(s, 10, 64)
	lookaheadSamples, effectSamples, integratedEffects = 24, 24, true
	endgameMode = "exact"
	f, e := os.Create(fmt.Sprintf("results/match_%d.csv", seed))
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	w := csv.NewWriter(f)
	defer w.Flush()
	w.Write([]string{"game", "side23", "player", "left_before", "mode", "ms", "thinking", "timeout", "winner", "predicted"})
	w.Flush()
	for game := 0; game < 2; game++ {
		r := rand.New(rand.NewSource(seed))
		g := newGame(r)
		side := game
		rows := [][]string{}
		var timing TurnTiming
		onTurnTiming = func(x TurnTiming) { timing = x }
		for p := 0; !g.End; p = 1 - p {
			inferenceMode = 2
			if p == side {
				inferenceMode = 26
			}
			left := len(g.Deck)
			pred := -1.
			var z [2]Outcome
			got := false
			auditEndgame = func(_ View, o [2]Outcome) { z = o; got = true }
			auditDecision = func(v View, _ Config, u int) {
				if got && v.Pair[0] != v.Pair[1] {
					j := 0
					if u == v.Pair[1] {
						j = 1
					}
					if closeFloat(z[j].Mass(), 1) {
						pred = z[j].Score()
					}
				}
			}
			turn(&g, p, standard, r, 0)
			rows = append(rows, []string{fmt.Sprint(game), fmt.Sprint(side), fmt.Sprint(p), fmt.Sprint(left), fmt.Sprint(inferenceMode), fmt.Sprint(timing.Milliseconds), fmt.Sprint(timing.Thinking), fmt.Sprint(timing.TimedOut), "", fmt.Sprint(pred)})
			t.Logf("seed=%d game=%d p=%d left=%d ms=%.1f", seed, game, p, left, timing.Milliseconds)
		}
		for _, row := range rows {
			row[8] = fmt.Sprint(g.Winner)
			w.Write(row)
		}
		w.Flush()
		t.Logf("seed=%d side23=%d winner=%d turns=%d", seed, side, g.Winner, len(rows))
	}
}

func TestStagedDeepChoiceRetainsCompleted(t *testing.T) {
	oldNow, oldLimit, oldAudit, oldEffects, oldIntegration := decisionNow, turnLimit, auditEndgame, effectSamples, integratedEffects
	defer func() {
		decisionNow, turnLimit, auditEndgame, effectSamples, integratedEffects = oldNow, oldLimit, oldAudit, oldEffects, oldIntegration
	}()
	effectSamples, integratedEffects = 24, true
	v := endView(5, 3, 9, 1, []int{2, 4, 8})
	v.EnemyKnown = false
	v.Enemy = uniform(pool(v.D, 5, 3))
	if x, _ := safetyChoice(v, standard); x != 0 {
		t.Fatal("fixture forced", x)
	}
	expected := exactChoice(v, standard)
	fallback := v.Pair[0] + v.Pair[1] - expected
	now := time.Unix(0, 0)
	decisionNow = func() time.Time { return now }
	turnLimit = 10 * time.Second
	done := beginDecisionTurn()
	defer done()
	auditEndgame = func(_ View, _ [2]Outcome) { now = now.Add(10 * time.Second) }
	got := stagedDeepChoice(v, standard, fallback)
	if got != expected || lastDeepLimit != 0 || !lastDeepFallback || !turnClock.expired || pureDepth != 0 || deepFinalActive {
		t.Fatal(got, expected, lastDeepLimit, lastDeepFallback, turnClock)
	}
}

func TestStagedDeepSageRetainsCompleted(t *testing.T) {
	oldNow, oldLimit, oldEffects, oldIntegration := decisionNow, turnLimit, effectSamples, integratedEffects
	defer func() {
		decisionNow, turnLimit, effectSamples, integratedEffects = oldNow, oldLimit, oldEffects, oldIntegration
	}()
	effectSamples, integratedEffects = 24, true
	choices := []int{2, 4, 8}
	g := finalSageFixture(5, 6, 9, choices, false)
	observeSageChoices(&g, 0, choices)
	now := time.Unix(0, 0)
	calls := 0
	decisionNow = func() time.Time { calls++; return now }
	turnLimit = 10 * time.Second
	done := beginDecisionTurn()
	ix, use := 0, 0
	if !trySearch(func() { ix, use = bestSage(&g, 0, choices, standard, 1, 0) }) {
		t.Fatal("baseline")
	}
	boundary := calls
	done()
	calls = 0
	decisionNow = func() time.Time {
		calls++
		if calls > boundary {
			return now.Add(10 * time.Second)
		}
		return now
	}
	done = beginDecisionTurn()
	defer done()
	x, y := stagedDeepSage(&g, 0, choices, standard, 0, 0, 2)
	if x != ix || y != use || lastDeepLimit != 0 || !lastDeepFallback || !turnClock.expired || pureDepth != 0 || deepFinalActive {
		t.Fatal(x, y, ix, use, lastDeepLimit, turnClock)
	}
}
