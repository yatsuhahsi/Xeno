package main

// A proof is deliberately independent of the inferred likelihood of a rank.
// Every physically possible enemy rank is included unless explicitly revealed.
// This is a local proof (current action only), not a minimax proof of the game.
const (
	proofUnknown = iota
	proofWin
	proofLoss
	proofDraw
	proofNonLoss // every branch wins or draws
)
const (
	maskWin = 1 << iota
	maskLoss
	maskDraw
	maskContinue
)

func physicalEnemies(v View) (Counts, []int) {
	p := pool(v.D, v.Pair[0], v.Pair[1])
	for i := 1; i <= 10; i++ {
		p[i] -= v.Extra[i]
		if p[i] < 0 {
			return p, nil
		}
	}
	if total(p)+total(v.Extra) != v.Left+1+int(boolf(v.Reserve)) {
		return p, nil
	}
	var ns []int
	if v.EnemyKnown {
		for i := 1; i <= 10; i++ {
			if v.Enemy[i] >= 1-1e-10 && p[i] > 0 {
				return p, []int{i}
			}
		}
	}
	for i := 1; i <= 10; i++ {
		if p[i] > 0 {
			ns = append(ns, i)
		}
	}
	return p, ns
}
func rankMask(a, b int) int {
	if a > b {
		return maskWin
	}
	if a < b {
		return maskLoss
	}
	return maskDraw
}
func proofMask(v View, use, keep int, c Config) int {
	p, enemies := physicalEnemies(v)
	if len(enemies) == 0 || use == 10 {
		return maskContinue
	}
	out := 0
	finish := func(a, b, left int) int {
		if left == 0 {
			return rankMask(a, b)
		}
		return maskContinue
	}
	// Resolve only current action. A nonterminal Hero rebirth remains unknown.
	revive := func(q Counts, other, left int, own bool) int {
		if left > 0 {
			return maskContinue
		}
		m := 0
		for i := 1; i <= 10; i++ {
			if q[i] > 0 {
				if own {
					m |= rankMask(i, other)
				} else {
					m |= rankMask(other, i)
				}
			}
		}
		if m == 0 {
			return maskContinue
		}
		return m
	}
	// Use the live guess at ordinary nodes; terminal guess will be selected
	// consistently by the effect guard below. Avoid assuming knowledge not held.
	guess := 0
	if use == 2 {
		guess = proofGuess(v, keep)
	}
	for _, opp := range enemies {
		q := p
		q[opp]--
		for i := 1; i <= 10; i++ {
			q[i] += v.Extra[i]
		}
		if v.EnemyGuard {
			out |= finish(keep, opp, v.Left)
			continue
		}
		switch use {
		case 2:
			if guess == 0 {
				// A later effect search may choose any legal guess. Do not certify
				// failure just because the current heuristic guess would fail.
				out |= finish(keep, opp, v.Left)
				if opp == 10 && v.Reserve {
					out |= revive(q, keep, v.Left, false)
				} else {
					out |= maskWin
				}
				break
			}
			if opp != guess {
				out |= finish(keep, opp, v.Left)
			} else if opp == 10 && v.Reserve {
				out |= revive(q, keep, v.Left, false)
			} else {
				out |= maskWin
			}
		case 6:
			if v.Face && v.D[6] == 0 {
				out |= finish(keep, opp, v.Left)
				break
			}
			if keep == opp {
				out |= maskDraw
			} else if keep > opp {
				out |= maskWin
			} else {
				out |= maskLoss
			} // Hero is highest rank, so no rebirth on unequal duel.
		case 8:
			out |= finish(opp, keep, v.Left)
		case 1, 5, 9:
			if v.Left == 0 || use == 1 && v.D[1] == 0 {
				out |= finish(keep, opp, v.Left)
				break
			}
			for dr := 1; dr <= 10; dr++ {
				if q[dr] <= 0 {
					continue
				}
				qq := q
				qq[dr]--
				left := v.Left - 1
				dropMask := func(drop, rest int) int {
					if drop == 10 {
						if use == 9 || !v.Reserve {
							return maskWin
						}
						return revive(qq, keep, left, false)
					}
					if use == 1 && v.Revolution && drop == 9 {
						return maskWin
					}
					return finish(keep, rest, left)
				}
				x, y := dropMask(opp, dr), dropMask(dr, opp)
				if use == 5 {
					out |= x | y
				} else {
					out |= bestVisibleMask(x, y)
				}
			}
		default:
			out |= finish(keep, opp, v.Left)
		}
	}
	if out == 0 {
		return maskContinue
	}
	return out
}

// An observed discard pair is a decision, not a chance event. Only make a
// stronger assertion if the effect guard can enforce it for every hidden world.
func bestVisibleMask(a, b int) int {
	if a == maskWin || b == maskWin {
		return maskWin
	}
	if a == maskLoss && b == maskLoss {
		return maskLoss
	}
	if a == maskLoss {
		return b
	}
	if b == maskLoss {
		return a
	}
	if a&^(maskWin|maskDraw) == 0 {
		return a
	}
	if b&^(maskWin|maskDraw) == 0 {
		return b
	}
	return a | b
}
func proofClass(m int) int {
	switch m {
	case maskWin:
		return proofWin
	case maskLoss:
		return proofLoss
	case maskDraw:
		return proofDraw
	case maskWin | maskDraw:
		return proofNonLoss
	}
	return proofUnknown
}

// proofGuess uses all physical candidates. Only force a guess if it proves a
// win, or (on the last hand) prevents every loss. No sampled 100% is a proof.
func proofGuess(v View, k int) int {
	if v.EnemyGuard {
		return 0
	}
	p, ns := physicalEnemies(v)
	if len(ns) == 0 {
		return 0
	}
	if len(ns) == 1 && (ns[0] != 10 || !v.Reserve) {
		return ns[0]
	}
	if v.Left != 0 {
		return 0
	}
	best, quality := 0, 0
	for guess := 1; guess <= 10; guess++ {
		m := 0
		for _, opp := range ns {
			if guess != opp {
				m |= rankMask(k, opp)
			} else if opp == 10 && v.Reserve {
				q := p
				q[opp]--
				for i := 1; i <= 10; i++ {
					if q[i] > 0 {
						m |= rankMask(k, i)
					}
				}
			} else {
				m |= maskWin
			}
		}
		q := 0
		if m == maskWin {
			q = 2
		} else if m != 0 && m&^(maskWin|maskDraw) == 0 {
			q = 1
		}
		if q > quality {
			best, quality = guess, q
		}
	}
	return best
}
func safetyChoice(v View, c Config) (int, string) {
	a, b := v.Pair[0], v.Pair[1]
	if a == 10 {
		return b, "forced"
	}
	if b == 10 || a == b {
		return a, "forced"
	}
	x, y := proofClass(proofMask(v, a, b, c)), proofClass(proofMask(v, b, a, c))
	if x == proofWin && y != proofWin {
		return a, "proven_win"
	}
	if y == proofWin && x != proofWin {
		return b, "proven_win"
	}
	if x == proofLoss && y != proofLoss {
		return b, "avoid_proven_loss"
	}
	if y == proofLoss && x != proofLoss {
		return a, "avoid_proven_loss"
	}
	return 0, ""
}

// Both target ranks have been revealed; the reserve is still hidden.
func dropProofMask(v EffectView, drop, rest, e int) int {
	if drop == 10 {
		if e == 9 || !v.Reserve {
			return maskWin
		}
		if v.Left > 0 {
			return maskContinue
		}
		q := pool(v.D, v.Own, drop, rest)
		m := 0
		for i := 1; i <= 10; i++ {
			if q[i] > 0 {
				m |= rankMask(v.Own, i)
			}
		}
		if m == 0 {
			return maskContinue
		}
		return m
	}
	if e == 1 && v.Revolution && drop == 9 {
		return maskWin
	}
	if v.Left == 0 {
		return rankMask(v.Own, rest)
	}
	return maskContinue
}
func safeDrop(v EffectView, e int) int {
	a, b := v.Pair[0], v.Pair[1]
	if a == b {
		return a
	}
	x, y := dropProofMask(v, a, b, e), dropProofMask(v, b, a, e)
	if x == maskWin && y != maskWin {
		return a
	}
	if y == maskWin && x != maskWin {
		return b
	}
	if x == maskLoss && y != maskLoss {
		return b
	}
	if y == maskLoss && x != maskLoss {
		return a
	}
	if x&^(maskWin|maskDraw) == 0 && y&maskLoss != 0 {
		return a
	}
	if y&^(maskWin|maskDraw) == 0 && x&maskLoss != 0 {
		return b
	}
	return 0
}
func effectProofGuess(v EffectView) int {
	d := v.D
	d[2]--
	if d[2] < 0 {
		return 0
	}
	return proofGuess(View{Pair: [2]int{v.Own, 2}, D: d, Left: v.Left, Reserve: v.Reserve, EnemyGuard: v.EnemyGuard, EnemyKnown: v.EnemyKnown, Enemy: v.Enemy}, v.Own)
}
