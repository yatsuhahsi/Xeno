package main

// Private posterior of (enemy hand, reserve rank). Rank zero is an absent reserve.
// Conditional on a cell, the deck multiset is uniquely determined by card conservation.
// Zero matrix means the legacy exchangeable model has not yet observed Sage cards.
type Joint [11][11]float64

func (j Joint) active() bool { return j != (Joint{}) }
func (j Joint) mass() float64 {
	s := 0.
	for _, row := range j {
		for _, w := range row {
			s += w
		}
	}
	return s
}
func (j Joint) normalized() Joint {
	s := j.mass()
	if s > 0 {
		for h := range j {
			for r := range j[h] {
				j[h][r] /= s
			}
		}
	}
	return j
}
func (j Joint) hand() Dist {
	var d Dist
	for h := 1; h <= 10; h++ {
		for _, w := range j[h] {
			d[h] += w
		}
	}
	return norm(d)
}
func (j Joint) reserveDist() Dist {
	var d Dist
	for h := 1; h <= 10; h++ {
		for r := 1; r <= 10; r++ {
			d[r] += j[h][r]
		}
	}
	return norm(d)
}
func (j Joint) seenHand(h int) Joint {
	for x := 1; x <= 10; x++ {
		if x != h {
			j[x] = [11]float64{}
		}
	}
	return j.normalized()
}
func (j Joint) notHand(h int) Joint { j[h] = [11]float64{}; return j.normalized() }
func (j Joint) replaceHand(h int) Joint {
	var z Joint
	for x := 1; x <= 10; x++ {
		for r, w := range j[x] {
			z[h][r] += w
		}
	}
	return z.normalized()
}
func jointInit(d Dist, p Counts, res bool) Joint {
	var j Joint
	d = fit(d, p)
	for h := 1; h <= 10; h++ {
		if d[h] == 0 {
			continue
		}
		q := p
		q[h]--
		if !res {
			j[h][0] = d[h]
			continue
		}
		n := total(q)
		if n > 0 {
			for r := 1; r <= 10; r++ {
				if q[r] > 0 {
					j[h][r] = d[h] * float64(q[r]) / float64(n)
				}
			}
		}
	}
	return j.normalized()
}
func deckPool(p Counts, h, r int) Counts {
	p[h]--
	if r > 0 {
		p[r]--
	}
	return p
}
func validPool(p Counts) bool {
	for i := 1; i <= 10; i++ {
		if p[i] < 0 {
			return false
		}
	}
	return true
}
func (j Joint) fitPool(p Counts, res bool) Joint {
	for h := 1; h <= 10; h++ {
		for r := 0; r <= 10; r++ {
			if j[h][r] > 0 && ((r > 0) != res || !validPool(deckPool(p, h, r))) {
				j[h][r] = 0
			}
		}
	}
	return j.normalized()
}
func (j Joint) ownDraw(p Counts, x int) Joint {
	if x == 0 {
		return j
	}
	for h := 1; h <= 10; h++ {
		for r, w := range j[h] {
			if w == 0 {
				continue
			}
			q := deckPool(p, h, r)
			n := total(q)
			if n == 0 || q[x] <= 0 {
				j[h][r] = 0
			} else {
				j[h][r] *= float64(q[x]) / float64(n)
			}
		}
	}
	return j.normalized()
}
func (j Joint) enemyDiscard(p Counts, drop int, sage bool, weight func(int, int) float64) Joint {
	var z Joint
	for h := 1; h <= 10; h++ {
		for r, w := range j[h] {
			if w == 0 {
				continue
			}
			q := deckPool(p, h, r)
			den := 0.
			for x := 1; x <= 10; x++ {
				f := 1.
				if sage {
					f = .6 + .09*float64(x)
				}
				if q[x] > 0 {
					den += float64(q[x]) * f
				}
			}
			if den == 0 {
				continue
			}
			for x := 1; x <= 10; x++ {
				if q[x] <= 0 || h != drop && x != drop {
					continue
				}
				k := h
				if h == drop {
					k = x
				}
				f := 1.
				if sage {
					f = .6 + .09*float64(x)
				}
				z[k][r] += w * float64(q[x]) * f / den * weight(h, x)
			}
		}
	}
	return z.normalized()
}
func (j Joint) blindDrop(p Counts, drop int) Joint {
	var z Joint
	for h := 1; h <= 10; h++ {
		for r, w := range j[h] {
			if w == 0 {
				continue
			}
			q := deckPool(p, h, r)
			n := total(q)
			if n == 0 {
				continue
			}
			for x := 1; x <= 10; x++ {
				if q[x] <= 0 {
					continue
				}
				a := w * float64(q[x]) / float64(n) * .5
				if h == drop {
					z[x][r] += a
				}
				if x == drop {
					z[h][r] += a
				}
			}
		}
	}
	return z.normalized()
}
func (j Joint) observedPair(p Counts, a, b int) Joint {
	var z Joint
	for h := 1; h <= 10; h++ {
		if h != a && h != b {
			continue
		}
		x := a
		if h == a {
			x = b
		}
		for r, w := range j[h] {
			if w == 0 {
				continue
			}
			q := deckPool(p, h, r)
			n := total(q)
			if n > 0 && q[x] > 0 {
				z[h][r] += w * float64(q[x]) / float64(n)
			}
		}
	}
	return z.normalized()
}
func (j Joint) enemyReborn() Joint {
	var z Joint
	for h := 1; h <= 10; h++ {
		for r := 1; r <= 10; r++ {
			z[r][0] += j[h][r]
		}
	}
	return z.normalized()
}
func (j Joint) ownReborn(r int) Joint {
	var z Joint
	for h := 1; h <= 10; h++ {
		z[h][0] = j[h][r]
	}
	return z.normalized()
}
func setJoint(g *Game, p int, j Joint) {
	if j.active() {
		g.J[p] = j
		g.B[p] = j.hand()
	} else {
		g.J[p] = Joint{}
	}
}
func observeOwnDraw(g *Game, p, x int) {
	q := pool(g.D, g.H[p])
	if g.J[p].active() {
		j := g.J[p].ownDraw(q, x)
		if j.active() {
			setJoint(g, p, j)
			return
		}
		g.J[p] = Joint{}
	}
	g.B[p] = condition(g.B[p], q, x)
}
func viewJoint(v View) Joint {
	if !v.J.active() {
		return Joint{}
	}
	p := pool(v.D, v.Pair[0], v.Pair[1])
	for x := 1; x <= 10; x++ {
		p[x] -= v.Extra[x]
	}
	return v.J.fitPool(p, v.Reserve)
}
func sampleJoint(j Joint, r interface{ Float64() float64 }) (int, int) {
	u := r.Float64()
	a, b := 0, 0
	for h := 1; h <= 10; h++ {
		for z, w := range j[h] {
			if w > 0 {
				a, b = h, z
				u -= w
				if u < 0 {
					return a, b
				}
			}
		}
	}
	return a, b
}

func appendReserve(res int, deck []int) []int {
	if res > 0 {
		return append([]int{res}, deck...)
	}
	return append([]int(nil), deck...)
}
func countCards(q Counts) []int {
	var cards []int
	for x := 1; x <= 10; x++ {
		for i := 0; i < q[x]; i++ {
			cards = append(cards, x)
		}
	}
	return cards
}

// Probability of holding a rank after the next ordinary draw (before any effects).
func jointPossession(j Joint, v View, rank int) float64 {
	p := pool(v.D, v.Pair[0], v.Pair[1])
	s := 0.
	for h := 1; h <= 10; h++ {
		for r, w := range j[h] {
			if w == 0 {
				continue
			}
			if h == rank {
				s += w
				continue
			}
			q := deckPool(p, h, r)
			if n := total(q); n > 0 {
				s += w * float64(q[rank]) / float64(n)
			}
		}
	}
	return s
}
