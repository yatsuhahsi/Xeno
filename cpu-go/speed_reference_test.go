package main

func referenceThreatV07(use, keep int, v View, c Config) Threat {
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
			for _, a := range []int{s.other, dr} {
				if a == 10 {
					continue
				}
				k := s.other
				if a == s.other {
					k = dr
				}
				prob := likelihood(a, k, ov, c)
				ww := w * prob
				switch a {
				case 2:
					if !(s.self == 10 && s.reserve) && chooseGuess(ov, k, c) == s.self {
						out.Soldier += ww
					}
				case 6:
					if (!v.Face || s.disc[6] > 0) && !(s.self == 10 && s.reserve) && k >= s.self {
						out.Duel += ww
					} // tie is also elimination, not necessarily defeat
				case 9:
					if s.self == 10 && ov.Left > 0 {
						out.Emperor += ww
					}
				case 1:
					if s.disc[1] == 1 && ov.Left > 0 && ((s.self == 10 && !s.reserve) || (s.self == 9 && v.Revolution)) {
						out.Boy += ww
					}
				case 5:
					if s.self == 10 && !s.reserve && ov.Left > 0 {
						out.Death += ww * .5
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
