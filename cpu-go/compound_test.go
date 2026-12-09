package main

import (
	"encoding/csv"
	"fmt"
	"os"
	"testing"
)

// Valid card-count fixtures. No card origin is observed by the decision policy.
func TestDeathPreservesConfirmedRank(t *testing.T) {
	for _, pick := range []int{0, 1} {
		v := endView(3, 5, 8, 1, []int{4, 7, 2, 6, 9, 10})
		g := fixture(3, 8, 5, 1, []int{4, 7, 2, 6, 9, 10}, v.D)
		playWithDeath(&g, 0, 5, 5, standard, rng(), false, pick)
		if pick == 0 { // draw 4 discarded; known 8 remains
			if g.H[1] != 8 || !g.Known[1] || g.B[0] != point(8) || g.Public[1] != point(8) {
				t.Fatalf("lost confirmed rank: %+v", g)
			}
		} else { // old 8 discarded; newly drawn card is not revealed
			if g.H[1] != 4 || g.Known[1] || g.B[0][4] <= 0 {
				t.Fatalf("wrong certainty: %+v", g)
			}
		}
	}
	// Duplicate ranks and unrevealed hands must not create fabricated certainty.
	v := endView(3, 5, 8, 1, []int{8, 7, 2, 6, 9, 10})
	g := fixture(3, 8, 5, 1, []int{8, 7, 2, 6, 9, 10}, v.D)
	playWithDeath(&g, 0, 5, 5, standard, rng(), false, 0)
	if g.Known[1] {
		t.Fatal("same-rank discard does not prove remaining hand")
	}
	v = endView(3, 5, 8, 1, []int{4, 7, 2, 6, 9, 10})
	g = fixture(3, 8, 5, 1, []int{4, 7, 2, 6, 9, 10}, v.D)
	g.Known[1] = false
	g.Public[1] = point(8) // model confidence alone isn't a confirmed reveal
	playWithDeath(&g, 0, 5, 5, standard, rng(), false, 0)
	if g.Known[1] {
		t.Fatal("inference treated as confirmation")
	}
}

func TestCompoundAudit(t *testing.T) {
	if os.Getenv("XENO_COMPOUND") != "1" {
		t.Skip("opt-in")
	}
	lookaheadSamples = 24
	effectSamples = 24
	integratedEffects = true
	forecastEnemyDepth = 2
	endgameMode = "exact"
	f, err := os.Create("compound.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	w := csv.NewWriter(f)
	defer w.Flush()
	w.Write([]string{"scenario", "pair", "deck", "own_known", "enemy_known", "guard", "basic", "choice", "riskA", "riskB", "scoreA", "scoreB", "samples", "pairedSE", "proof"})
	run := func(name string, v View) {
		if _, ns := physicalEnemies(v); len(ns) == 0 {
			t.Fatalf("invalid %s", name)
		}
		a, b := v.Pair[0], v.Pair[1]
		basic := policy(v, standard)
		choice := basic
		ra, rb := nextThreat(a, b, v, standard), nextThreat(b, a, v, standard)
		sa, sb, se := "", "", ""
		samples := 0
		_, proof := safetyChoice(v, standard)
		if v.Left <= 5 {
			out := exactOutcomes(v, standard)
			sa = fmt.Sprintf("%.6f", out[0].Score())
			sb = fmt.Sprintf("%.6f", out[1].Score())
			choice = exactChoice(v, standard)
		} else {
			out, s := forecast(v, standard, 96)
			sa = fmt.Sprintf("%.6f", out[0].Score())
			sb = fmt.Sprintf("%.6f", out[1].Score())
			se = fmt.Sprintf("%.6f", s)
			samples = 96
			choice = forecastChoice(v, standard, 96)
		}
		w.Write([]string{name, fmt.Sprintf("%d/%d", a, b), fmt.Sprint(v.Left), fmt.Sprint(v.OwnKnown), fmt.Sprint(v.EnemyKnown), fmt.Sprint(v.EnemyGuard), fmt.Sprint(basic), fmt.Sprint(choice), fmt.Sprintf("%.6f", ra.Total()), fmt.Sprintf("%.6f", rb.Total()), sa, sb, fmt.Sprint(samples), se, proof})
		w.Flush()
		fmt.Printf("%s %v deck=%d basic=%d choose=%d risk %.3f/%.3f win %s/%s\n", name, v.Pair, v.Left, basic, choice, ra.Total(), rb.Total(), sa, sb)
	}
	known := func(v View, n int) View {
		if pool(v.D, v.Pair[0], v.Pair[1])[n] <= 0 {
			t.Fatalf("impossible known rank %d", n)
		}
		v.Enemy = point(n)
		v.EnemyKnown = true
		v.EnemyPublic = point(n)
		return v
	}
	// 1st noble facing known soldier, including self-protection and alternative attacks.
	for _, rank := range []int{2, 3, 4, 5, 7, 8, 9} {
		run(fmt.Sprintf("face_known_soldier_%d", rank), known(probeView(rank, 6, []int{1, 3, 4, 5}, false, false), 2))
	}
	// Exposed rank 8 with no guard in own hand: exchange vs alternative.
	for _, rank := range []int{1, 2, 3, 5, 6, 7, 9} {
		run(fmt.Sprintf("exposed_8_%d", rank), withProb(probeView(8, rank, []int{1, 3, 4, 5}, false, true), 2, .55))
	}
	// Exposed emperor with known enemy soldier, no forced 10.
	for _, rank := range []int{2, 3, 4, 5, 6, 7, 8} {
		run(fmt.Sprintf("exposed_9_%d", rank), known(probeView(9, rank, []int{1, 3, 4, 5}, false, true), 2))
	}
	// Death against known weak ranks, varies alternative and game progress.
	for _, rank := range []int{1, 2, 3, 4, 6, 7, 8, 9} {
		run(fmt.Sprintf("death_weak_%d", rank), known(probeView(rank, 5, []int{3, 4, 7, 8}, false, false), 1))
	}
	// Endgame combinations where one draw may terminate the game.
	for _, z := range []struct {
		a, b, opp, res int
		deck           []int
		exposed        bool
	}{
		{6, 9, 2, 1, []int{3, 4}, false}, {8, 7, 2, 1, []int{3, 4, 5}, true}, {9, 4, 2, 1, []int{3, 5}, true}, {5, 7, 1, 2, []int{8, 9}, false}, {5, 9, 1, 2, []int{3}, false}, {1, 8, 2, 3, []int{7}, true},
	} {
		v := endView(z.a, z.b, z.opp, z.res, z.deck)
		if z.exposed {
			v.OwnKnown = true
			v.OwnPublic = point(z.a)
		}
		run("late_compound", v)
	}
}

func TestCompoundEffectAudit(t *testing.T) {
	if os.Getenv("XENO_COMPOUND") != "1" {
		t.Skip("opt-in")
	}
	f, err := os.Create("compound_effects.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	w := csv.NewWriter(f)
	defer w.Flush()
	w.Write([]string{"effect", "own", "targetA", "targetB", "deck", "own_known", "reserve", "dropA_win", "dropA_draw", "dropA_loss", "dropB_win", "dropB_draw", "dropB_loss", "choice"})
	cases := []struct {
		own, res int
		pair     [2]int
		deck     []int
		known    bool
	}{
		{7, 1, [2]int{2, 8}, nil, false},
		{7, 9, [2]int{3, 10}, nil, false}, // second boy only: 9 is in reserve
		{3, 1, [2]int{2, 8}, []int{4, 6, 7}, true},
		{7, 1, [2]int{2, 8}, []int{3, 4, 6}, true},
		{10, 1, [2]int{2, 8}, []int{3, 4, 6}, true},
		{5, 3, [2]int{2, 6}, []int{4, 7, 8}, true},
		{5, 3, [2]int{2, 6}, []int{4, 7, 8}, false},
		{6, 3, [2]int{2, 7}, []int{4, 5, 8}, false},
		{3, 4, [2]int{1, 10}, []int{2, 5, 8}, false},
		{8, 3, [2]int{2, 9}, []int{3, 4, 5}, true}, // second boy only: 9 is in target pair
		{7, 2, [2]int{3, 10}, nil, true},
	}
	for _, z := range cases {
		for _, e := range []int{1, 9} {
			v := testEffectView(z.own, 0, z.res, z.deck, z.pair)
			if v.D[e] < 1 || e == 1 && v.D[1] != 2 {
				continue
			}
			v.OwnKnown = z.known
			if z.known {
				v.OwnPublic = point(z.own)
			}
			o := dropOutcomes(v, e, standard, 24)
			for _, a := range o {
				if !closeFloat(a.Mass(), 1) {
					t.Fatal(a)
				}
			}
			choice := bestDrop(v, e, standard, 24, z.pair[1])
			if choice != z.pair[0] && choice != z.pair[1] {
				t.Fatal(choice)
			}
			i := 0
			if choice == z.pair[1] {
				i = 1
			}
			if o[i].Score()+1e-9 < o[1-i].Score() {
				t.Fatalf("effect choice worse: %v effect=%d choice=%d", o, e, choice)
			}
			fs := func(x float64) string { return fmt.Sprintf("%.6f", x) }
			w.Write([]string{fmt.Sprint(e), fmt.Sprint(z.own), fmt.Sprint(z.pair[0]), fmt.Sprint(z.pair[1]), fmt.Sprint(len(z.deck)), fmt.Sprint(z.known), fmt.Sprint(z.res > 0), fs(o[0].Win), fs(o[0].Draw), fs(o[0].Loss), fs(o[1].Win), fs(o[1].Draw), fs(o[1].Loss), fmt.Sprint(choice)})
			w.Flush()
			fmt.Printf("effect=%d own=%d pair=%v deck=%d known=%t scores %.3f/%.3f discard=%d\n", e, z.own, z.pair, len(z.deck), z.known, o[0].Score(), o[1].Score(), choice)
		}
	}
}
