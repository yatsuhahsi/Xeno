package main

import (
	"encoding/csv"
	"fmt"
	"math"
	"math/rand"
	"os"
	"testing"
)

func TestDuelRankAudit(t *testing.T) {
	if os.Getenv("DUEL_RANK_AUDIT") != "1" {
		t.Skip("opt in")
	}
	old := inferenceMode
	defer func() { inferenceMode = old }()
	f, e := os.Create("results/duel_rank_audit_" + os.Getenv("DUEL_SPLIT") + ".csv")
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	w := csv.NewWriter(f)
	defer w.Flush()
	w.Write([]string{"split", "profile", "group", "mode", "n", "top", "zero", "brier", "logloss", "high_pred", "high_actual"})
	for split := 0; split < 2; split++ {
		if os.Getenv("DUEL_SPLIT") != fmt.Sprint(split) {
			continue
		}
		for prof, c := range []Config{standard, aggressive, cautious, weak, ranked} {
			modes := []int{2, 6, 10, 18, 14, 22, 26, 30}
			var stats [8][6]actionMetric
			for i := 0; i < 300; i++ {
				r := rand.New(rand.NewSource(int64(62534000 + split*100000 + prof*10000 + i)))
				g := newGame(r)
				for p := i % 2; !g.End; p = 1 - p {
					if len(g.Deck) == 0 {
						break
					}
					inferenceMode = 2
					dr, was := drawForTurn(&g, p, c, r, -1)
					v := makeView(&g, p, dr, Counts{})
					v.RootSage = was
					u := policyWith(v, c, false)
					k := g.H[p]
					if u == k {
						k = dr
					}
					o := 1 - p
					ov := v
					ov.J = Joint{}
					ov.Enemy = g.Public[o]
					ov.OwnPublic = g.Public[p]
					ak := 0
					if g.Known[o] {
						ak = g.H[o]
					}
					q := pool(g.D, g.H[o])
					for m, mode := range modes {
						inferenceMode = mode
						var d Dist
						if g.J[o].active() {
							j := g.J[o].enemyDiscard(q, u, was, func(a, b int) float64 {
								vv := ov
								vv.Pair = [2]int{a, b}
								vv.Enemy = fit(ov.Enemy, pool(v.D, a, b))
								if ak > 0 {
									vv.Enemy = point(ak)
								}
								kk := a
								if a == u {
									kk = b
								}
								return observedLikelihood(u, kk, vv, standard)
							})
							d = j.hand()
						}
						if maxProb(d) == 0 {
							d = infer(g.B[o], q, u, ov, ak, standard, was)
						}
						stats[m][0].add(d, k)
						if v.Left > 0 && v.Face && v.D[6] == 0 && u == 6 && !v.EnemyGuard {
							stats[m][1].add(d, k)
						}
						if v.Left > 0 && (!v.Face || v.D[6] > 0) && u == 6 && !v.EnemyGuard {
							stats[m][2].add(d, k)
						}
						if v.Left <= 5 && v.Left > 0 {
							stats[m][3].add(d, k)
						}
						if v.Left <= 5 && v.Left > 0 && u >= 6 {
							stats[m][4].add(d, k)
						}
						if v.Left > 0 && !v.EnemyGuard && u != 6 {
							stats[m][5].add(d, k)
						}
					}
					inferenceMode = 2
					play(&g, p, dr, u, c, r, was)
					if !g.End && len(g.Deck) == 0 {
						finish(&g)
					}
				}
			}
			for m, groups := range stats {
				for j, s := range groups {
					n := float64(s.N)
					if n == 0 {
						continue
					}
					w.Write([]string{fmt.Sprint(split), []string{"standard", "aggressive", "cautious", "weak", "ranked"}[prof], []string{"all", "face_used", "duel_used", "late", "late_high_used", "other_active"}[j], fmt.Sprint(modes[m]), fmt.Sprint(s.N), fmt.Sprint(s.Top), fmt.Sprint(s.Zero), fmt.Sprint(s.Brier / n), fmt.Sprint(s.Log / n), fmt.Sprint(s.HighPred / n), fmt.Sprint(s.HighTrue / n)})
				}
			}
			w.Flush()
			t.Logf("split %d profile %d n=%d", split, prof, stats[0][0].N)
		}
	}
}

func TestDuelRankComplement(t *testing.T) {
	old := inferenceMode
	defer func() { inferenceMode = old }()
	for _, m := range []int{2, 6, 10, 18, 14, 22, 26, 30} {
		inferenceMode = m
		for _, left := range []int{3, 8, 12} {
			for _, face := range []bool{false, true} {
				for _, guard := range []bool{false, true} {
					for a := 1; a < 10; a++ {
						for b := a + 1; b <= 10; b++ {
							v := View{Pair: [2]int{a, b}, Left: left, Face: face, EnemyGuard: guard, Enemy: uniform(full), OwnPublic: uniform(full)}
							x, y := observedLikelihood(a, b, v, standard), observedLikelihood(b, a, v, standard)
							if math.Abs(x+y-1) > 1e-9 {
								t.Fatalf("%d %d %d: %g %g", m, a, b, x, y)
							}
						}
					}
				}
			}
		}
	}
}

func TestDuelRankLive(t *testing.T) {
	if os.Getenv("DUEL_RANK_LIVE") != "1" {
		t.Skip("opt in")
	}
	old := inferenceMode
	defer func() { inferenceMode = old }()
	f, e := os.Create("results/duel_rank_live_" + os.Getenv("LIVE_MODE") + ".csv")
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	w := csv.NewWriter(f)
	defer w.Flush()
	w.Write([]string{"profile", "mode", "games", "observations", "top", "zero", "wrong_certain", "joint_zero", "public_zero", "brier", "logloss"})
	for prof, c := range []Config{standard, aggressive, cautious, weak, ranked} {
		for _, m := range []int{2, 26, 30} {
			if fmt.Sprint(m) != os.Getenv("LIVE_MODE") {
				continue
			}
			inferenceMode = m
			var s beliefStats
			for i := 0; i < 300; i++ {
				r := rand.New(rand.NewSource(int64(73200000 + prof*10000 + i)))
				g := newGame(r)
				for p := i % 2; !g.End; p = 1 - p {
					turn(&g, p, c, r, -1)
					if !g.End {
						for a := 0; a < 2; a++ {
							s.add(g, a)
						}
					}
				}
			}
			n := float64(s.N)
			w.Write([]string{fmt.Sprint(prof), fmt.Sprint(m), "300", fmt.Sprint(s.N), fmt.Sprint(s.Top), fmt.Sprint(s.Zero), fmt.Sprint(s.WrongKnown), fmt.Sprint(s.JointZero), fmt.Sprint(s.PublicZero), fmt.Sprint(s.Brier / n), fmt.Sprint(s.Log / n)})
			w.Flush()
			t.Logf("profile=%d mode=%d N=%d zero=%d joint=%d brier=%.6f log=%.6f", prof, m, s.N, s.Zero, s.JointZero, s.Brier/n, s.Log/n)
		}
	}
}
