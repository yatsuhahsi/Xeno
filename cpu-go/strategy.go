package main

// All 36 distinct non-Hero pairs, from the agreed provisional opening table.
var opening = [11][11]int{1: {2: 1, 3: 3, 4: 4, 5: 1, 6: 1, 7: 7, 8: 1, 9: 1}, 2: {3: 3, 4: 4, 5: 5, 6: 6, 7: 7, 8: 2, 9: 9}, 3: {4: 3, 5: 3, 6: 3, 7: 3, 8: 3, 9: 3}, 4: {5: 4, 6: 4, 7: 7, 8: 4, 9: 4}, 5: {6: 5, 7: 7, 8: 5, 9: 5}, 6: {7: 7, 8: 6, 9: 6}, 7: {8: 7, 9: 7}, 8: {9: 9}}

// Soft preference: no branch overrides a terminal result or prohibits a legal play.
// Shared predicates apply to all 36 pairs; detailed risk is evaluated separately.
func strategyBonus(use, keep int, v View, c Config) float64 {
	if use == keep || keep == 10 || use == 10 || v.Left == 0 {
		return 0
	}
	a, b := use, keep
	if a > b {
		a, b = b, a
	}
	d := belief(v)
	early := v.Left >= 6
	active := !v.EnemyGuard
	face := v.Face && v.D[6] == 0
	bonus := 0.
	if early && active && maxProb(d) < .45 && face && opening[a][b] == use {
		bonus += .025
	}
	if !active {
		if use == 8 && early && v.D[2] < 2 {
			bonus += .08 * c.Risk
			// The other blocked information card has no benefit now; keeping
			// it gives future one-sided information without an exchange.
			if keep == 3 {
				bonus += .055 * c.Risk
			}
		}
		if use == 2 && early && v.D[6] == 0 && keep != 9 {
			bonus -= .05 * c.Future
		}
		if use == 9 {
			bonus -= .055 * c.Future
		}
		if use == 3 && v.EnemyKnown {
			bonus += .025
		}
		if use == 4 && v.D[2]+v.D[6] < 4 {
			bonus += .035 * c.Risk
		}
		if use == 7 && v.Left >= 2 {
			bonus += .04 * c.Future
		}
		return bonus
	}
	if use == 1 && v.D[1] == 1 && v.Left > 0 {
		bonus += .055
	}
	if keep == 1 && v.D[1] == 1 && use != 4 {
		bonus += .025 * c.Future
	}
	if use == 2 {
		_, h := bestGuess(d, v.Reserve)
		if h >= c.Hit {
			bonus += .07
		}
		if h < c.Hit && (face || v.D[6] == 2) && !(v.OwnKnown && v.Pair[0] == 2) && early {
			bonus -= .055
		}
	}
	if use == 3 {
		if v.EnemyKnown || maxProb(d) > .999 {
			bonus -= .045
		}
		if v.D[2] == 2 && v.D[6] == 2 {
			bonus -= .035
		}
	}
	if use == 4 && v.OwnKnown && keep == v.Pair[0] {
		bonus += .045 * c.Risk
	}
	if use == 5 {
		bonus += .05 * (avg(d, func(n int) float64 { return float64(n) }) - 5.5) / 4.5
	}
	if use == 6 && face && v.OwnKnown && keep == v.Pair[0] {
		bonus += .035 * c.Info
	}
	if use == 7 && v.Left < 2 {
		bonus -= .035 * c.Future
	}
	if use == 9 && v.Left > 0 {
		bonus += .09 * d[10]
	}
	if keep == 8 && early && v.D[2] < 2 {
		bonus -= .035 * c.Risk * (1 + boolf(face))
	}
	if v.OwnKnown && use == v.Pair[0] && v.D[2] < 2 {
		bonus += .04 * c.Risk
	}
	return bonus
}

// Outcome after the current action, conditional on a possible hidden world.
// The remaining pool contains deck+reserve; it never uses the real hidden state.
type projected struct {
	preOther              int
	self, other, left     int
	disc, pool            Counts
	known, guard, reserve bool
	weight                float64
	reserveRank           int
}

func projectedNext(use, keep int, v View, c Config, visit func(projected)) {
	d := belief(v)
	p := pool(v.D, v.Pair[0], v.Pair[1])
	// Extra cards have already been conditioned out of the enemy belief; they return to deck.
	active := !v.EnemyGuard
	post := v.D
	post[use]++
	j := viewJoint(v)
	for old := 1; old <= 10; old++ {
		if d[old] <= 0 {
			continue
		}
		for res := -1; res <= 10; res++ {
			w := d[old]
			if j.active() {
				if res < 0 {
					continue
				}
				w = j[old][res]
			} else if res != -1 {
				continue
			}
			if w <= 0 {
				continue
			}
			q := p
			q[old]--
			if res > 0 {
				q[res]--
			}
			if q[old] < 0 {
				continue
			}
			s := projected{old, keep, old, v.Left, post, q, v.OwnKnown && use != v.Pair[0], use == 4, v.Reserve, w, res}
			emit := func(z projected) {
				if z.left > 0 {
					visit(z)
				}
			}
			// If the hero is defeated, both remaining cards are discarded for forced draw,
			// and the reserve is drawn uniformly from the remaining unknown pool.
			revive := func(z projected, who int) {
				if !z.reserve {
					return
				}
				if z.reserveRank > 0 {
					x := z.reserveRank
					z.reserve = false
					z.reserveRank = 0
					if who == 0 {
						z.self = x
						z.known = false
					} else {
						z.other = x
					}
					emit(z)
					return
				}
				n := total(z.pool)
				if n == 0 {
					return
				}
				for x := 1; x <= 10; x++ {
					if z.pool[x] <= 0 {
						continue
					}
					zz := z
					zz.weight *= float64(z.pool[x]) / float64(n)
					zz.pool[x]--
					zz.reserve = false
					if who == 0 {
						zz.self = x
						zz.known = false
					} else {
						zz.other = x
					}
					emit(zz)
				}
			}
			if !active {
				emit(s)
				continue
			}
			switch use {
			case 2:
				guess := chooseGuess(v, keep, c)
				if guess == old {
					if old == 10 {
						s.disc[old]++
						revive(s, 1)
					}
				} else {
					emit(s)
				}
			case 6:
				if v.Face && v.D[6] == 0 {
					s.known = true
					emit(s)
					continue
				}
				if keep > old {
					if old == 10 {
						s.disc[old]++
						revive(s, 1)
					}
				} else if keep < old {
					if keep == 10 {
						s.disc[keep]++
						revive(s, 0)
					}
				} // ties terminate
			case 8:
				s.self, s.other = old, keep
				s.known = true
				emit(s)
			case 1, 5, 9:
				if (use == 1 && v.D[1] == 0) || v.Left == 0 {
					emit(s)
					continue
				}
				n := total(q)
				if n == 0 {
					continue
				}
				for dr := 1; dr <= 10; dr++ {
					if q[dr] <= 0 {
						continue
					}
					z := s
					z.pool[dr]--
					z.left--
					z.weight *= float64(q[dr]) / float64(n)
					if z.left == 0 {
						continue
					}
					apply := func(drop, rest int, prob float64) {
						zz := z
						zz.weight *= prob
						zz.disc[drop]++
						zz.other = rest
						if drop == 10 {
							zz.disc[rest]++
							if use != 9 {
								revive(zz, 1)
							}
							return
						}
						if use == 1 && v.Revolution && drop == 9 {
							return
						}
						emit(zz)
					}
					if use == 5 {
						apply(old, dr, .5)
						apply(dr, old, .5)
					} else {
						g := Game{H: [2]int{keep, old}, D: post, Deck: make([]int, z.left), Face: v.Face, Revolution: v.Revolution, Known: [2]bool{s.known, false}}
						if v.Reserve {
							g.Reserve = 1
						}
						if pickValue(&g, 0, dr, old, use, c) > pickValue(&g, 0, old, dr, use, c) {
							apply(dr, old, 1)
						} else {
							apply(old, dr, 1)
						}
					}
				}
			default:
				emit(s)
			}
		}
	}
}

// Enumerate mutually exclusive next normal draws and choices. The opponent's
// policy sees its own pair and inferred CPU rank, never the actual CPU rank
// except when explicitly revealed. Opponent Sage selection is approximated by one draw.
func detailedThreat(use, keep int, v View, c Config) Threat {
	var out Threat
	if v.Left == 0 || use == 4 {
		return out
	}
	var cache [11]Dist
	var cached [11]bool
	projectedNext(use, keep, v, c, func(s projected) {
		n := total(s.pool)
		if n == 0 {
			return
		}
		// Reconstruct the opponent's inference from its hypothetical known hand.
		// Prior public distribution is a lightweight mirror, not a full private-history model.
		mirror := v.OwnPublic
		if v.OwnKnown {
			mirror = point(v.Pair[0])
		}
		iv := v
		iv.J = Joint{}
		iv.Extra = Counts{}
		iv.Enemy = fit(v.EnemyPublic, pool(v.D))
		iv.OwnPublic = mirror
		if !cached[s.preOther] {
			actorKnows := 0
			if v.EnemyKnown {
				actorKnows = s.preOther
			}
			cache[s.preOther] = infer(mirror, pool(v.D, s.preOther), use, iv, actorKnows, c, v.RootSage)
			cached[s.preOther] = true
		}
		mirror = cache[s.preOther]
		for dr := 1; dr <= 10; dr++ {
			if s.pool[dr] <= 0 {
				continue
			}
			w := s.weight * float64(s.pool[dr]) / float64(n)
			gd := fit(mirror, pool(s.disc, s.other, dr))
			if s.known {
				gd = point(s.self)
			}
			ov := View{Pair: [2]int{s.other, dr}, D: s.disc, Left: s.left - 1, Reserve: s.reserve, Enemy: gd, OwnPublic: uniform(pool(s.disc)), Face: v.Face, Revolution: v.Revolution, EnemyKnown: s.known}
			// Skip scoring actions that cannot cause elimination. The action
			// probability is still normalized against the alternative action.
			for _, a := range []int{s.other, dr} {
				k := s.other
				if a == s.other {
					k = dr
				}
				lethal := 0.0
				switch a {
				case 2:
					if !(s.self == 10 && s.reserve) && chooseGuess(ov, k, c) == s.self {
						lethal = 1
					}
				case 6:
					if (!v.Face || s.disc[6] > 0) && !(s.self == 10 && s.reserve) && k >= s.self {
						lethal = 1
					}
				case 9:
					if s.self == 10 && ov.Left > 0 {
						lethal = 1
					}
				case 1:
					if s.disc[1] == 1 && ov.Left > 0 && ((s.self == 10 && !s.reserve) || (s.self == 9 && v.Revolution)) {
						lethal = 1
					}
				case 5:
					if s.self == 10 && !s.reserve && ov.Left > 0 {
						lethal = .5
					}
				}
				if lethal > 0 {
					ww := w * likelihood(a, k, ov, c) * lethal
					switch a {
					case 2:
						out.Soldier += ww
					case 6:
						out.Duel += ww
					case 9:
						out.Emperor += ww
					case 1:
						out.Boy += ww
					case 5:
						out.Death += ww
					}
				}
				if s.other == dr {
					break
				}
			}
		}
	})
	return out
}
