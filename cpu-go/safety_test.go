package main

import (
	"math/rand"
	"testing"
)

func TestSafetyExamples(t *testing.T) {
	for _, tc := range []struct {
		name string
		v    View
		want int
	}{
		{"known emperor kill", endView(2, 9, 10, 1, []int{3, 4, 5, 6, 7, 8}), 9},
		{"known fatal duel", endView(3, 6, 8, 1, []int{2, 3, 4, 5, 7, 9}), 3},
		{"final exchange", endView(7, 8, 9, 1, nil), 8},
		{"last soldier targets threat not mode", endView(2, 7, 9, 1, nil), 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := tc.v
			u, _ := safetyChoice(v, standard)
			if u != tc.want {
				t.Fatalf("got %d want %d masks %d %d", u, tc.want, proofMask(v, v.Pair[0], v.Pair[1], standard), proofMask(v, v.Pair[1], v.Pair[0], standard))
			}
		})
	}
}
func TestSafetyUncertainNotProof(t *testing.T) {
	v := endView(2, 9, 10, 1, []int{3, 4, 5, 6, 7, 8})
	v.EnemyKnown = false
	v.Enemy = point(10)
	if immediateWin(v, 9, 2, standard) {
		t.Fatal("posterior not a proof")
	}
}
func TestSafetyTerminalExhaustive(t *testing.T) {
	n := 0
	checked := 0
	for a := 1; a <= 10; a++ {
		for b := a; b <= 10; b++ {
			for opp := 1; opp <= 10; opp++ {
				for res := 0; res <= 10; res++ {
					q := pool(Counts{}, a, b, opp, res)
					valid := true
					for i := 1; i <= 10; i++ {
						if q[i] < 0 {
							valid = false
						}
					}
					if !valid {
						continue
					}
					for _, guard := range []bool{false, true} {
						v := endView(a, b, opp, res, nil)
						v.EnemyGuard = guard
						outcomes := [2]int{99, 99}
						for i, u := range v.Pair {
							if u == 10 {
								continue
							}
							g := Game{H: [2]int{a, opp}, D: v.D, Reserve: res, Face: true, Guard: [2]bool{false, guard}, Known: [2]bool{false, true}, Winner: -1}
							g.B = [2]Dist{point(opp), uniform(pool(v.D, opp))}
							g.Public = [2]Dist{uniform(pool(v.D)), point(opp)}
							play(&g, 0, b, u, standard, rand.New(rand.NewSource(1)), false)
							finish(&g)
							outcomes[i] = g.Winner
							m := proofMask(v, u, v.Pair[1-i], standard)
							if m == maskWin && g.Winner != 0 || m == maskLoss && g.Winner != 1 || m == maskDraw && g.Winner != -1 {
								t.Fatalf("proof mismatch %v %v guard %v rank %d mask %d winner %d", v.Pair, opp, guard, u, m, g.Winner)
							}
							checked++
						}
						u, _ := safetyChoice(v, standard)
						if u != 0 && a != b && a != 10 && b != 10 {
							i := 0
							if u == b {
								i = 1
							}
							if outcomes[i] == 1 && outcomes[1-i] != 1 || outcomes[1-i] == 0 && outcomes[i] != 0 {
								t.Fatalf("avoidable terminal failure: %v %d %d %v", v.Pair, opp, u, outcomes)
							}
						}
						n++
					}
				}
			}
		}
	}
	t.Logf("terminal states=%d legal action checks=%d", n, checked)
}
func TestSafetyDropOrder(t *testing.T) {
	v := EffectView{Own: 2, Left: 3, Pair: [2]int{9, 10}, Reserve: true, Revolution: true}
	if safeDrop(v, 1) != 9 {
		t.Fatal("revolution")
	}
	v.Pair = [2]int{10, 9}
	if safeDrop(v, 1) != 9 {
		t.Fatal("order")
	}
	if safeDrop(v, 9) != 10 {
		t.Fatal("emperor")
	}
}
