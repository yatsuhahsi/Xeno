package main

import (
	"math"
	"math/rand"
)

// After drawing, six or more remaining cards means early/midgame.
// Safety is evaluated independently and always takes precedence.
var sageEarlyPriority = true
var sageSamples = 96

const sageMaxSamples = 384

func sagePriority(v View, c Config) int {
	if !sageEarlyPriority || v.Left < 6 {
		return 0
	}
	a, b := v.Pair[0], v.Pair[1]
	if a != 7 && b != 7 {
		return 0
	}
	other := a
	if a == 7 {
		other = b
	}
	if other == 7 || other == 10 {
		return 7
	}
	if u, _ := safetyChoice(v, c); u != 0 {
		return u
	}
	// Keep the opportunity to safely dispose of 8 as an explicit comparison.
	if other == 8 && v.EnemyGuard && v.D[2] < 2 {
		return 0
	}
	// Do not ignore a nearly certain next-turn loss when protection saves us.
	if other == 4 && nextThreat(7, 4, v, c).Total() >= .85 && nextThreat(4, 7, v, c).Total() <= .45 {
		return 4
	}
	// Known hand information can make immediate Sage use a bad trade:
	// leave both legal options open for the standard risk / win search.
	if (v.OwnKnown || v.EnemyKnown) && other != 4 {
		risk7 := nextThreat(7, other, v, c).Total()
		if risk7 >= .30 {
			riskOther := nextThreat(other, 7, v, c).Total()
			if riskOther <= .20 && risk7-riskOther >= .25 {
				return 0
			}
		}
	}
	return 7
}
func sagePlanAllowed(v View, c Config, u int) bool {
	if u == 10 {
		return false
	}
	if f, _ := safetyChoice(v, c); f != 0 {
		return u == f
	}
	if f := sagePriority(v, c); f != 0 {
		return u == f
	}
	return true
}

type sagePlan struct {
	Index, Use int
	Samples    []float64
	Score      float64
	ProvenWin  bool
	ProvenLoss bool
}
type sageReport struct {
	N       int
	Plans   []sagePlan
	Chosen  int
	Gap, SE float64
}

var lastSageReport sageReport

// Sample all plans with the same information-set RNG. sageWorlds normalizes
// the seed over all three seen cards, so opponent/reserve and RNG streams are
// paired across draws. Different remaining deck composition is intentional.
func sampledSagePlans(g *Game, p int, choices []int, c Config, n, budget int) []sagePlan {
	var plans []sagePlan
	for i, x := range choices {
		dup := false
		for j := 0; j < i; j++ {
			if choices[j] == x {
				dup = true
			}
		}
		if dup {
			continue
		}
		var extra Counts
		for j, y := range choices {
			if i != j {
				extra[y]++
			}
		}
		v := makeView(g, p, x, extra)
		v.Left += len(choices) - 1
		v.RootSage = true
		start := len(plans)
		for j, u := range v.Pair {
			if j == 1 && u == v.Pair[0] {
				continue
			}
			if sagePlanAllowed(v, c, u) {
				m := proofMask(v, u, v.Pair[0]+v.Pair[1]-u, c)
				plans = append(plans, sagePlan{Index: i, Use: u, Samples: make([]float64, 0, n), ProvenWin: m == maskWin, ProvenLoss: m == maskLoss})
			}
		}
		cache := make(effectCache)
		sageWorlds(v, n, func(w Game, mass float64, seed int64) {
			for k := start; k < len(plans); k++ {
				checkDeadline()
				z := clone(w)
				r := rand.New(rand.NewSource(seed))
				u := plans[k].Use
				playWithEffectsCached(&z, 0, x, u, c, r, true, -1, rootBudget(budget), cache)
				if !z.End && len(z.Deck) == 0 {
					finish(&z)
				}
				// Same lightweight continuation as ordinary Sage search. No recursive MC.
				for q := 1; !z.End; q = 1 - q {
					turn(&z, q, c, r, -1)
				}
				value := 0.
				if z.Winner == 0 {
					value = 1
				} else if z.Winner == -1 {
					value = .5
				}
				plans[k].Samples = append(plans[k].Samples, value)
				plans[k].Score += value * mass
			}
		})
	}
	return plans
}
func sagePairedSE(a, b []float64) float64 {
	if len(a) != len(b) || len(a) < 2 {
		return 1
	}
	sum, sq := 0., 0.
	for i, x := range a {
		d := x - b[i]
		sum += d
		sq += d * d
	}
	n := float64(len(a))
	return math.Sqrt(max(0, (sq-sum*sum/n)/(n-1)) / n)
}
func rankSagePlans(plans []sagePlan, fallback int, g *Game, p int, choices []int, c Config) (int, int) {
	best, second := -1, -1
	prefer := func(i, j int) bool {
		if j < 0 {
			return true
		}
		a, b := plans[i], plans[j]
		if a.ProvenWin != b.ProvenWin {
			return a.ProvenWin
		}
		if a.ProvenLoss != b.ProvenLoss {
			return !a.ProvenLoss
		}
		if math.Abs(a.Score-b.Score) > 1e-10 {
			return a.Score > b.Score
		}
		if (a.Index == fallback) != (b.Index == fallback) {
			return a.Index == fallback
		}
		// Tie-break by the baseline policy, then stable original order.
		if a.Index == b.Index {
			var e Counts
			for k, x := range choices {
				if k != a.Index {
					e[x]++
				}
			}
			v := makeView(g, p, choices[a.Index], e)
			v.Left += len(choices) - 1
			return a.Use == policy(v, c)
		}
		return i < j
	}
	for i := range plans {
		if prefer(i, best) {
			second = best
			best = i
		} else if prefer(i, second) {
			second = i
		}
	}
	return best, second
}
func adaptiveSage(g *Game, p int, choices []int, c Config, budget, fallback int) (int, int) {
	n := int(max(1, min(float64(sageSamples), sageMaxSamples)))
	ix, use := safeSageFallback(g, p, choices, c, fallback)
	lastSageReport = sageReport{}
	for {
		var plans []sagePlan
		if !trySearch(func() { plans = sampledSagePlans(g, p, choices, c, n, budget) }) {
			return ix, use
		}
		best, second := rankSagePlans(plans, fallback, g, p, choices, c)
		if best < 0 {
			panic("sage: no legal plans")
		}
		gap, se := 1., 0.
		if second >= 0 {
			gap = plans[best].Score - plans[second].Score
			se = sagePairedSE(plans[best].Samples, plans[second].Samples)
		}
		lastSageReport = sageReport{n, plans, best, gap, se}
		ix, use = plans[best].Index, plans[best].Use
		if plans[best].ProvenWin || second < 0 || n >= sageMaxSamples || gap > max(.04, 2*se) {
			return plans[best].Index, plans[best].Use
		}
		n = int(min(sageMaxSamples, float64(n*2)))
	}
}
