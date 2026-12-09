package main

import (
	"encoding/csv"
	"fmt"
	"os"
	"strconv"
	"testing"
)

// Physically consistent counterfactual information sets, not necessarily reachable histories.
func probeView(a, b int, disc []int, guard, known bool) View {
	v := View{Pair: [2]int{a, b}, Reserve: true, Face: true, EnemyGuard: guard, OwnKnown: known}
	for _, x := range disc {
		v.D[x]++
	}
	p := pool(v.D, a, b)
	v.Left = total(p) - 2
	v.Enemy = uniform(p)
	v.OwnPublic = uniform(pool(v.D))
	v.EnemyPublic = v.OwnPublic
	if known {
		v.OwnPublic = point(a)
	}
	return v
}
func withProb(v View, rank int, prob float64) View {
	p := pool(v.D, v.Pair[0], v.Pair[1])
	if p[rank] <= 0 {
		panic("invalid target")
	}
	p[rank] = 0
	d := uniform(p)
	for i := 1; i <= 10; i++ {
		d[i] *= 1 - prob
	}
	d[rank] = prob
	v.Enemy = d
	v.EnemyKnown = false
	return v
}
func TestSensitivityAudit(t *testing.T) {
	if os.Getenv("XENO_SENSITIVITY") != "1" {
		t.Skip("opt-in")
	}
	lookaheadSamples = 24
	effectSamples = 24
	integratedEffects = true
	forecastEnemyDepth = 2
	endgameMode = "exact"
	f, e := os.Create("sensitivity.csv")
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	w := csv.NewWriter(f)
	defer w.Flush()
	w.Write([]string{"series", "condition", "pair", "deck", "p2", "p6", "p9", "p10", "discard2", "discard6", "guard", "ownKnown", "basic", "chosen", "scoreA", "scoreB", "riskA", "riskB", "soldierA", "soldierB", "duelA", "duelB", "emperorA", "emperorB", "winA", "winB", "samples", "se", "proof"})
	fs := func(x float64) string { return fmt.Sprintf("%.8f", x) }
	is := strconv.Itoa
	run := func(s, cond string, v View) {
		if _, ns := physicalEnemies(v); len(ns) == 0 {
			t.Fatalf("invalid view %s %s", s, cond)
		}
		a, b := v.Pair[0], v.Pair[1]
		d := belief(v)
		ra, rb := nextThreat(a, b, v, standard), nextThreat(b, a, v, standard)
		basic := policy(v, standard)
		chosen := basic
		wa, wb, se := "", "", ""
		samples := 0
		_, proof := safetyChoice(v, standard)
		if v.Left >= 6 {
			auditForecast = func(_ View, ff [2]Forecast, err float64) {
				wa = fs(ff[0].Score())
				wb = fs(ff[1].Score())
				samples = ff[0].Samples
				se = fs(err)
			}
			chosen = forecastChoice(v, standard, 24)
			auditForecast = nil
		} else {
			auditEndgame = func(_ View, oo [2]Outcome) { wa = fs(oo[0].Score()); wb = fs(oo[1].Score()) }
			chosen = exactChoice(v, standard)
			auditEndgame = nil
		}
		w.Write([]string{s, cond, fmt.Sprintf("%d/%d", a, b), is(v.Left), fs(d[2]), fs(d[6]), fs(d[9]), fs(d[10]), is(v.D[2]), is(v.D[6]), strconv.FormatBool(v.EnemyGuard), strconv.FormatBool(v.OwnKnown), is(basic), is(chosen), fs(score(a, b, v, standard)), fs(score(b, a, v, standard)), fs(ra.Total()), fs(rb.Total()), fs(ra.Soldier), fs(rb.Soldier), fs(ra.Duel), fs(rb.Duel), fs(ra.Emperor), fs(rb.Emperor), wa, wb, is(samples), se, proof})
		w.Flush()
		fmt.Printf("%s %s %v: basic %d chosen %d risk %.3f/%.3f win %s/%s\n", s, cond, v.Pair, basic, chosen, ra.Total(), rb.Total(), wa, wb)
	}
	for _, p := range []float64{.1, .25, .5, .66, .8, .95} {
		run("soldier", fmt.Sprintf("P8=%.2f", p), withProb(probeView(2, 3, nil, false, false), 8, p))
	}
	for _, p := range []float64{.1, .25, .5, .75, .95} {
		run("guard", fmt.Sprintf("P2=%.2f", p), withProb(probeView(8, 4, []int{1, 3, 5}, false, true), 2, p))
	}
	for _, dis := range [][]int{{1, 1, 5, 7}, {1, 2, 5, 7}, {2, 2, 5, 7}} {
		v := probeView(6, 9, dis, false, false)
		run("face", fmt.Sprintf("remaining2=%d", 2-v.D[2]), v)
	}
	for _, p := range []float64{.1, .25, .5, .75, .95} {
		run("duel", fmt.Sprintf("P9=%.2f", p), withProb(probeView(6, 7, []int{1, 3, 6}, false, false), 9, p))
	}
	for _, dis := range [][]int{{1, 1, 4, 7}, {1, 2, 4, 7}, {2, 2, 4, 7}} {
		for _, g := range []bool{false, true} {
			v := probeView(7, 8, dis, g, false)
			run("spirit", fmt.Sprintf("remaining2=%d guard=%t", 2-v.D[2], g), v)
		}
	}
	for _, p := range []float64{.05, .25, .5, .75, .95} {
		run("emperor", fmt.Sprintf("P10=%.2f", p), withProb(probeView(4, 9, []int{1, 3, 5}, false, false), 10, p))
	}
	for _, known := range []bool{false, true} {
		v := withProb(probeView(8, 7, []int{1, 3, 4}, false, known), 2, .5)
		run("own_exposure", fmt.Sprintf("known=%t", known), v)
	}
	for _, rank := range []int{3, 5, 7, 9} {
		v := probeView(6, rank, []int{1, 4, 6}, false, false)
		run("duel_rank", fmt.Sprintf("keep=%d", rank), v)
	}
	for _, count := range []int{4, 6, 8, 9, 11, 13, 14} {
		dis := []int{4, 1, 3, 5, 6, 7, 1, 3, 4, 5, 6, 7, 8, 9}
		v := probeView(2, 8, dis[:count], true, false)
		run("spirit_deck", fmt.Sprintf("deck=%d", v.Left), v)
	}
	for _, p := range []float64{.1, .5, .9} {
		v := withProb(probeView(10, 3, []int{3, 4, 7}, false, true), 9, p)
		ra := nextThreat(3, 10, v, standard)
		fmt.Printf("hero P9=%.1f emperor=%.5f total=%.5f\n", p, ra.Emperor, ra.Total())
	}
}

func TestSensitivityFocused(t *testing.T) {
	if os.Getenv("XENO_SENSITIVITY") != "1" {
		t.Skip("opt-in")
	}
	effectSamples = 24
	integratedEffects = true
	forecastEnemyDepth = 2
	for _, dis := range [][]int{{1, 1, 4, 7}, {1, 2, 4, 7}, {2, 2, 4, 7}} {
		v := probeView(7, 8, dis, true, false)
		ff, se := forecast(v, standard, 192)
		fmt.Printf("guarded 7/8 remaining2=%d score7=%.6f score8=%.6f se=%.6f choose=%d\n", 2-v.D[2], ff[0].Score(), ff[1].Score(), se, forecastChoice(v, standard, 192))
	}
	for _, dis := range [][]int{{1, 1, 5, 7}, {1, 2, 5, 7}, {2, 2, 5, 7}} {
		v := probeView(6, 9, dis, false, false)
		ff, se := forecast(v, standard, 192)
		fmt.Printf("face 6/9 remaining2=%d score6=%.6f score9=%.6f se=%.6f choose=%d\n", 2-v.D[2], ff[0].Score(), ff[1].Score(), se, forecastChoice(v, standard, 192))
	}
	// For the opponent model, distinguish actual action from the inferred action.
	for _, z := range []struct {
		a, b, target int
		disc         []int
	}{{2, 3, 8, []int{1, 4, 5}}, {6, 3, 8, []int{1, 4, 6}}, {6, 9, 3, []int{1, 4, 6}}, {9, 4, 10, []int{1, 3, 5}}} {
		v := probeView(z.a, z.b, z.disc, false, false)
		v.Enemy = point(z.target)
		v.EnemyKnown = true
		forced, why := safetyChoice(v, standard)
		fmt.Printf("opponent %v target=%d forced=%d %s p(use %d)=%.6f p(use %d)=%.6f\n", v.Pair, z.target, forced, why, z.a, likelihood(z.a, z.b, v, standard), z.b, likelihood(z.b, z.a, v, standard))
	}
}

func TestProvenOpponentLikelihood(t *testing.T) {
	for _, z := range []struct {
		a, b, target, want int
		disc               []int
	}{{2, 3, 8, 2, []int{1, 4, 5}}, {6, 3, 8, 3, []int{1, 4, 6}}, {6, 9, 3, 6, []int{1, 4, 6}}, {9, 4, 10, 9, []int{1, 3, 5}}} {
		v := probeView(z.a, z.b, z.disc, false, false)
		v.Enemy = point(z.target)
		v.EnemyKnown = true
		p, q := likelihood(z.a, z.b, v, standard), likelihood(z.b, z.a, v, standard)
		if p+q < .999999 || p+q > 1.000001 {
			t.Fatalf("non-normalized %v %v", p, q)
		}
		if z.want == z.a && p < .949999 || z.want == z.b && q < .949999 {
			t.Fatalf("incorrect prediction %v %v %v", v.Pair, p, q)
		}
	}
	// A merely inferred 100% rank must not qualify as proven knowledge.
	v := probeView(2, 3, []int{1, 4, 5}, false, false)
	v.Enemy = point(8)
	if p := likelihood(2, 3, v, standard); p > standard.Rational+1e-9 {
		t.Fatalf("inferred certainty treated as proof: %g", p)
	}
}
