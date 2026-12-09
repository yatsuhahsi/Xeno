package main

import "testing"

// Independent terminal rank/effect arithmetic. With no deck, forced draws
// cannot activate; only Soldier, active duel, and Spirit can alter the result.
func oracleLast(use, keep, opp, res, guess int, guard, duel bool) float64 {
	rank := func(a, b int) float64 {
		if a > b {
			return 1
		}
		if a == b {
			return .5
		}
		return 0
	}
	if guard {
		return rank(keep, opp)
	}
	switch use {
	case 2:
		if guess == opp {
			if opp == 10 && res != 0 {
				return rank(keep, res)
			}
			return 1
		}
	case 8:
		return rank(opp, keep)
	case 6:
		if duel {
			return rank(keep, opp)
		}
	}
	return rank(keep, opp)
}
func TestTerminalOracleUniform(t *testing.T) {
	oldE, oldI := effectSamples, integratedEffects
	defer func() { effectSamples, integratedEffects = oldE, oldI }()
	effectSamples, integratedEffects = 24, true
	states, actions := 0, 0
	for a := 1; a <= 9; a++ {
		for b := a + 1; b <= 9; b++ {
			for h := 1; h <= 10; h++ {
				for res := 0; res <= 10; res++ {
					q := pool(Counts{}, a, b, h, res)
					valid := true
					for _, n := range q {
						if n < 0 {
							valid = false
						}
					}
					if !valid {
						continue
					}
					for _, known := range []bool{false, true} {
						for _, guard := range []bool{false, true} {
							for _, face := range []bool{false, true} {
								v := endView(a, b, h, res, nil)
								v.Face = face
								v.EnemyGuard = guard
								v.EnemyKnown = known
								if !known {
									v.Enemy = uniform(pool(v.D, a, b))
								}
								// The two physically possible assignments are equally likely unless the
								// opposing rank is known, the reserve is absent, or ranks are identical.
								hs, rs := []int{h}, []int{res}
								if !known && res > 0 && res != h {
									hs = append(hs, res)
									rs = append(rs, h)
								}
								var expected [2]float64
								for i, u := range v.Pair {
									for guess := 1; guess <= 10; guess++ {
										z := 0.
										for k, x := range hs {
											z += oracleLast(u, v.Pair[1-i], x, rs[k], guess, guard, !face || v.D[6] > 0)
										}
										z /= float64(len(hs))
										if z > expected[i] {
											expected[i] = z
										}
									}
									actions++
								}
								got := exactOutcomes(v, standard)
								for j, x := range got {
									if !closeFloat(x.Mass(), 1) || !closeFloat(x.Score(), expected[j]) {
										t.Fatalf("pair=%v opp=%d reserve=%d known=%v guard=%v face=%v action=%d expected=%v got=%+v", v.Pair, h, res, known, guard, face, v.Pair[j], expected, got)
									}
								}
								u := exactChoice(v, standard)
								j := 0
								if u == b {
									j = 1
								}
								if expected[j]+1e-8 < expected[1-j] {
									t.Fatal("missed best action", v, expected, u)
								}
								states++
							}
						}
					}
				}
			}
		}
	}
	t.Logf("terminal oracle states=%d actions=%d", states, actions)
}
