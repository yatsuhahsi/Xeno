package main

// Observation model only; never receives the actual hidden pair.
var inferenceMode = 26 // Sage + duel + late-rank observation adjustments; face experimental

func observedLikelihood(a, b int, v View, c Config) float64 {
	p := likelihood(a, b, v, c)
	if inferenceMode == 0 || a == b || a == 10 || b == 10 || c.Rational <= .5 || p <= .05+1e-10 || p >= .95-1e-10 || v.Left == 0 {
		return p
	}
	odds := p / (1 - p)
	if inferenceMode&1 != 0 && v.Left >= 10 && !v.EnemyGuard {
		if a == 2 && b >= 8 {
			odds *= 1.5
		}
		if b == 2 && a >= 8 {
			odds /= 1.5
		}
	}
	if inferenceMode&2 != 0 && v.Left >= 6 && !v.OwnKnown && !v.EnemyKnown && !(v.EnemyGuard && (a == 8 || b == 8) && v.D[2] < 2) {
		if a == 7 {
			odds *= 4
		}
		if b == 7 {
			odds /= 4
		}
	}
	// Experimental: only hypothetical actor information is used.
	if !v.EnemyGuard && (a == 6 || b == 6) && inferenceMode&12 != 0 {
		keep := a
		if a == 6 {
			keep = b
		}
		factor := 1.0
		d := belief(v)
		if inferenceMode&4 != 0 && v.Face && v.D[6] == 0 {
			rem := pool(v.D, a, b)
			for i := 1; i <= 10; i++ {
				rem[i] -= v.Extra[i]
			}
			p2 := d[2] + (1-d[2])*float64(max(0, float64(rem[2])))/max(1, float64(total(rem)-1))
			if j := viewJoint(v); j.active() {
				p2 = jointPossession(j, v, 2)
			}
			factor = 1 / (1 + 2*p2)
		}
		if inferenceMode&8 != 0 && (!v.Face || v.D[6] > 0) {
			win := avg(d, func(n int) float64 { return compare(keep, n) })
			if win >= .85 {
				factor = 2
			} else if win <= .45 {
				factor = .5
			}
		}
		if a == 6 {
			odds *= factor
		} else {
			odds /= factor
		}
	}
	if inferenceMode&16 != 0 && v.Left <= 5 {
		plain := func(n int) bool {
			return v.EnemyGuard || n == 3 || n == 4 || n == 7 || (n == 1 && v.D[1] == 0) || (n == 6 && v.Face && v.D[6] == 0)
		}
		if plain(a) && plain(b) {
			if b > a {
				odds *= 1.5
			} else {
				odds /= 1.5
			}
		}
	}
	return clamp(odds/(1+odds), .05, .95)
}
