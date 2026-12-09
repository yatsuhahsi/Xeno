package main

import (
	"encoding/csv"
	"fmt"
	"math"
	"math/rand"
	"os"
	"testing"
)

type beliefStats struct {
	N, Zero, Top, Known, WrongKnown, Joint, JointZero, PublicZero, PublicImpossible int
	Brier, Log, PublicBrier, ReserveBrier                                           float64
	BinN                                                                            [10]int
	BinSum                                                                          [10]float64
	BinHit                                                                          [10]int
}

func (s *beliefStats) add(g Game, p int) {
	h := g.H[1-p]
	d := g.B[p]
	if h == 0 {
		panic("empty hand")
	}
	s.N++
	q := pool(g.D)
	if g.Known[p] {
		for i := 1; i <= 10; i++ {
			if g.Public[p][i] >= 1-1e-10 {
				q[i]--
				break
			}
		}
	}
	for i := 1; i <= 10; i++ {
		if q[i] <= 0 && g.Public[1-p][i] > 1e-12 {
			s.PublicImpossible++
			break
		}
	}
	if d[h] <= 0 {
		s.Zero++
	}
	s.Log -= math.Log(math.Max(d[h], 1e-15))
	best := 1
	for i := 1; i <= 10; i++ {
		y := 0.
		if h == i {
			y = 1
		}
		s.Brier += (d[i] - y) * (d[i] - y)
		a := g.Public[1-p][i] - y
		s.PublicBrier += a * a
		if d[i] > d[best] {
			best = i
		}
	}
	if best == h {
		s.Top++
	}
	if d[best] >= 1-1e-10 {
		s.Known++
		if best != h {
			s.WrongKnown++
		}
	}
	if g.Public[1-p][h] <= 0 {
		s.PublicZero++
	}
	j := g.J[p]
	if j.active() {
		s.Joint++
		if j[h][g.Reserve] <= 0 {
			s.JointZero++
		}
	}
	if g.Reserve > 0 {
		if !j.active() {
			j = jointInit(d, pool(g.D, g.H[p]), true)
		}
		rd := j.reserveDist()
		for i := 1; i <= 10; i++ {
			y := 0.
			if i == g.Reserve {
				y = 1
			}
			s.ReserveBrier += (rd[i] - y) * (rd[i] - y)
		}
	}
	b := int(d[best] * 10)
	if b > 9 {
		b = 9
	}
	s.BinN[b]++
	s.BinSum[b] += d[best]
	if best == h {
		s.BinHit[b]++
	}
}
func TestBeliefAuditV021(t *testing.T) {
	if os.Getenv("BELIEF_AUDIT") != "1" {
		t.Skip("opt-in audit")
	}
	jointExperiment := os.Getenv("BELIEF_JOINT") == "1"
	prefix := "belief"
	if jointExperiment {
		prefix = "joint"
	}
	oldJ, oldP := persistentJoint, publicBeliefFit
	defer func() { persistentJoint, publicBeliefFit = oldJ, oldP }()
	f, e := os.Create("results/" + prefix + "_audit.csv")
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	w := csv.NewWriter(f)
	defer w.Flush()
	w.Write([]string{"mode", "stage", "observations", "zero_true", "top_correct", "certain", "wrong_certain", "joint", "joint_zero", "public_zero", "public_impossible", "brier", "log_loss", "public_brier", "reserve_brier_sum_per_observation"})
	bf, e := os.Create("results/" + prefix + "_calibration.csv")
	if e != nil {
		t.Fatal(e)
	}
	defer bf.Close()
	bw := csv.NewWriter(bf)
	defer bw.Flush()
	bw.Write([]string{"mode", "bin", "count", "mean_confidence", "actual_top_accuracy"})
	for _, mode := range []bool{false, true} {
		persistentJoint = jointExperiment && mode
		publicBeliefFit = !jointExperiment && mode
		var stats [3]beliefStats
		for i := int64(0); i < 1000; i++ {
			r := rand.New(rand.NewSource(712000 + i))
			g := newGame(r)
			for p := int(i % 2); !g.End; p = 1 - p {
				turn(&g, p, standard, r, -1)
				if g.End {
					break
				}
				for a := 0; a < 2; a++ {
					stats[0].add(g, a)
					k := 1
					if len(g.Deck) <= 5 {
						k = 2
					}
					stats[k].add(g, a)
				}
			}
		}
		for k, s := range stats {
			n := float64(s.N)
			w.Write([]string{fmt.Sprint(mode), []string{"all", "early_mid", "late"}[k], fmt.Sprint(s.N), fmt.Sprint(s.Zero), fmt.Sprint(s.Top), fmt.Sprint(s.Known), fmt.Sprint(s.WrongKnown), fmt.Sprint(s.Joint), fmt.Sprint(s.JointZero), fmt.Sprint(s.PublicZero), fmt.Sprint(s.Brier / n), fmt.Sprint(s.Log / n), fmt.Sprint(s.PublicBrier / n), fmt.Sprint(s.ReserveBrier / n)})
			t.Logf("mode=%v stage=%d N=%d zero=%d publiczero=%d jointzero=%d top=%.4f brier=%.5f log=%.5f", mode, k, s.N, s.Zero, s.PublicZero, s.JointZero, float64(s.Top)/n, s.Brier/n, s.Log/n)
		}
		s := stats[0]
		for i, n := range s.BinN {
			if n > 0 {
				bw.Write([]string{fmt.Sprint(mode), fmt.Sprint(i), fmt.Sprint(n), fmt.Sprint(s.BinSum[i] / float64(n)), fmt.Sprint(float64(s.BinHit[i]) / float64(n))})
			}
		}
	}
	persistentJoint = false
	publicBeliefFit = true
}

// Observe first-turn Soldier users without using their hidden rank in the model.
func TestOpeningSoldierInferenceV021(t *testing.T) {
	if os.Getenv("BELIEF_AUDIT") != "1" {
		t.Skip("opt-in audit")
	}
	var n, high, hero, uncertain int
	var predHigh, predHero float64
	for i := int64(0); i < 5000; i++ {
		r := rand.New(rand.NewSource(819000 + i))
		g := newGame(r)
		turn(&g, 0, standard, r, -1)
		if g.End || g.D[2] == 0 {
			continue
		}
		n++
		if g.H[0] >= 8 {
			high++
		}
		if g.H[0] == 10 {
			hero++
		}
		if maxProb(g.B[1]) < 1-1e-10 {
			uncertain++
		}
		predHigh += g.B[1][8] + g.B[1][9] + g.B[1][10]
		predHero += g.B[1][10]
	}
	t.Logf("opening soldier: N=%d uncertain=%d high=%d predicted_high=%.6f hero=%d predicted_hero=%.6f", n, uncertain, high, predHigh/float64(n), hero, predHero/float64(n))
}
