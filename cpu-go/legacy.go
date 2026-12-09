package main

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"os"
)

// v0.1 decision scoring on the v0.2 transition engine; not full old simulation.
func legacyLikelihood(a, b int, v View, c Config) float64 {
	if a == 10 {
		return 0
	}
	if a == b || b == 10 {
		return 1
	}
	sa := baseScore(a, b, v, c)
	sb := baseScore(b, a, v, c)
	if math.Abs(sa-sb) < 1e-9 {
		return .5
	}
	q := .5 + (c.Rational-.5)*min(1, math.Abs(sa-sb)/.12)
	if sa < sb {
		return 1 - q
	}
	return q
}

func legacyNextThreat(use, keep int, v View, c Config) Threat {
	var out Threat
	if v.Left == 0 || use == 4 {
		return out
	}
	d := belief(v)
	post := v.D
	post[use]++
	// Project the public belief after the selected action, without the opponent's private hand.
	mirror := v.OwnPublic
	if v.OwnKnown {
		mirror = point(v.Pair[0])
	}
	iv := v
	iv.Enemy = uniform(pool(v.D))
	iv.OwnPublic = mirror
	mirror = infer(mirror, pool(v.D), use, iv, 0, c, false)
	known := v.OwnKnown && use != v.Pair[0]
	active := !v.EnemyGuard
	face := active && use == 6 && v.Face && v.D[6] == 0
	if face {
		known = true
	}
	p := pool(v.D, v.Pair[0], v.Pair[1])
	for old := 1; old <= 10; old++ {
		if d[old] <= 0 {
			continue
		}
		q := p
		q[old]--
		n := total(q)
		if n == 0 {
			continue
		}
		for dr := 1; dr <= 10; dr++ {
			if q[dr] <= 0 {
				continue
			}
			w := d[old] * float64(q[dr]) / float64(n)
			self, other := keep, old
			if active && use == 8 {
				self, other = old, keep
			}
			if active && use == 2 {
				guess, _ := bestGuess(d, v.Reserve)
				if guess == old && !(old == 10 && v.Reserve) {
					continue
				}
			}
			pp := pool(post, other, dr)
			guessDist := fit(mirror, pp)
			if known || face || active && use == 8 {
				guessDist = point(self)
			}
			ov := View{Pair: [2]int{other, dr}, D: post, Left: v.Left - 1, Reserve: v.Reserve, Enemy: guessDist, OwnPublic: d, Face: v.Face, Revolution: v.Revolution, EnemyKnown: known || face || active && use == 8}
			actions := []int{other, dr}
			if other == dr {
				actions = actions[:1]
			}
			for _, a := range actions {
				if a == 10 {
					continue
				}
				k := other
				if a == other {
					k = dr
				}
				prob := 1.
				if other != dr && other != 10 && dr != 10 {
					prob = legacyLikelihood(a, k, ov, c)
				}
				ww := w * prob
				switch a {
				case 2:
					if self == 10 && v.Reserve {
						continue
					}
					g, _ := bestGuess(guessDist, v.Reserve)
					if ov.Left == 0 {
						g = chooseGuess(ov, k, c)
					}
					if g == self {
						out.Soldier += ww
					}
				case 6:
					if v.Face && post[6] == 0 {
						continue
					}
					if self == 10 && v.Reserve {
						continue
					}
					if k > self {
						out.Duel += ww
					} else if k == self {
						out.Duel += ww * .5
					}
				case 9:
					if self == 10 && ov.Left > 0 {
						out.Emperor += ww
					}
				}
			}
		}
	}
	return out
}
func legacyScore(use, keep int, v View, c Config) float64 {
	if use == 10 || v.Left == 0 {
		return baseScore(use, keep, v, c)
	}
	active := !v.EnemyGuard
	if active && ((use == 1 && v.D[1] > 0) || use == 5 || use == 9 || use == 6 && (!v.Face || v.D[6] > 0)) {
		return baseScore(use, keep, v, c)
	}
	plain := c
	plain.Risk = 0
	value := baseScore(use, keep, v, plain) - c.Risk*.65*legacyNextThreat(use, keep, v, c).Total()
	// Future exposure penalty for a retained 8, beyond the next-turn threat.
	if keep == 8 && !(active && use == 8) && v.Left >= 6 && v.D[2] < 2 {
		value -= c.Risk * .045 * (1 + boolf(v.Face && v.D[6] == 0))
	}
	if !active && use == 8 && v.Left >= 6 && v.D[2] < 2 {
		value += c.Risk * .06
	}
	// Tie-break prior based on the agreed early-game pair table, not a hard override.
	if v.Left >= 10 && !v.EnemyGuard && v.D[6] == 0 && maxProb(belief(v)) < .45 {
		a, b := use, keep
		if a > b {
			a, b = b, a
		}
		defaults := [11][11]int{1: {2: 1, 3: 3, 4: 4, 5: 1, 6: 1, 7: 7, 8: 1, 9: 1}, 2: {3: 3, 4: 4, 5: 5, 6: 6, 7: 7, 8: 2, 9: 9}, 3: {4: 3, 5: 3, 6: 3, 7: 3, 8: 3, 9: 3}, 4: {5: 4, 6: 4, 7: 7, 8: 4, 9: 4}, 5: {6: 5, 7: 7, 8: 5, 9: 5}, 6: {7: 7, 8: 6, 9: 6}, 7: {8: 7, 9: 7}, 8: {9: 9}}
		if defaults[a][b] == use {
			value += .018
		}
	}
	return value
}

func legacyPolicyWith(v View, c Config, detailed bool) int {
	a, b := v.Pair[0], v.Pair[1]
	if a == 10 {
		return b
	}
	if b == 10 || a == b {
		return a
	}
	if !v.EnemyGuard {
		d := belief(v)
		sure := func(u, k int) bool {
			if u == 2 {
				_, p := bestGuess(d, v.Reserve)
				return p > 1-1e-10
			}
			if u == 9 && v.Left > 0 {
				return d[10] > 1-1e-10
			}
			if u == 6 && (!v.Face || v.D[6] > 0) {
				return avg(d, func(x int) float64 {
					if k > x {
						return 1
					}
					return 0
				}) > 1-1e-10
			}
			return false
		}
		if sure(a, b) {
			return a
		}
		if sure(b, a) {
			return b
		}
	}
	f := baseScore
	if detailed {
		f = legacyScore
	}
	if f(a, b, v, c) >= f(b, a, v, c) {
		return a
	}
	return b
}

func compareScoring(games int, seed int64, out string) {
	z := Result{Config: standard}
	for i := 0; i < games; i++ {
		side := i % 2
		r := rand.New(rand.NewSource(seed + int64(i/2)*7919))
		g := newGame(r)
		for p := 0; !g.End; p = 1 - p {
			mode := -2
			if p == side {
				mode = 0
			}
			turn(&g, p, standard, r, mode)
		}
		if g.Winner == side {
			z.Wins++
		} else if g.Winner == -1 {
			z.Draws++
		} else {
			z.Losses++
		}
	}
	z.Score = (float64(z.Wins) + .5*float64(z.Draws)) / float64(games)
	b, _ := json.MarshalIndent(struct {
		Seed   int64
		Games  int
		Result Result
	}{seed, games, z}, "", "  ")
	if e := os.WriteFile(out, b, 0644); e != nil {
		panic(e)
	}
	fmt.Printf("v0.2 vs v0.1 scoring: %dW %dL %dD score %.2f%%\n", z.Wins, z.Losses, z.Draws, z.Score*100)
}
