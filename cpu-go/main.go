package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"math/rand"
	"os"
	"sort"
	"time"
)

type Dist [11]float64
type Counts [11]int

var full = Counts{0, 2, 2, 2, 2, 2, 2, 2, 2, 1, 1}

type Config struct{ Hit, Duel, Risk, Info, Future, Rank, Rational float64 }

// Standard CPU: OLD3 (candidate A), adopted in v0.10.
var standard = Config{Hit: 0.20700103596180092, Duel: 0.906284423679011, Risk: 1.321373760431142, Info: 0.7307370800595083, Future: 1.2482939596950813, Rank: 0.7475412352027802, Rational: 0.8194885067723168}
var weak = Config{.10, .40, .15, .6, .45, 1.8, .90}
var aggressive = Config{.28, .55, .6, .9, 1.1, .65, .90}
var cautious = Config{.82, .90, 1.8, 1.1, 1.1, .9, .90}
var persistentJoint = false // track hand/reserve correlation from the first deal
var allStagesRollout bool
var endgameMode = "exact"

var ranked = Config{.8, .85, .9, .6, .6, 2.1, .90}

type Game struct {
	H                  [2]int
	D                  Counts
	Deck               []int
	Reserve            int
	Guard, Sage, Known [2]bool
	B, Public          [2]Dist
	J                  [2]Joint
	Face, Revolution   bool
	End                bool
	Winner             int
}
type View struct {
	Pair                                                                          [2]int
	D                                                                             Counts
	Left                                                                          int
	Reserve, Guard, EnemyGuard, EnemySage, Face, Revolution, OwnKnown, EnemyKnown bool
	Enemy, OwnPublic, EnemyPublic                                                 Dist
	Extra                                                                         Counts
	RootSage                                                                      bool
	J                                                                             Joint
}

func max(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}
func min(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}
func clamp(a, lo, hi float64) float64 { return max(lo, min(a, hi)) }
func point(n int) Dist {
	var d Dist
	if n > 0 {
		d[n] = 1
	}
	return d
}
func norm(d Dist) Dist {
	t := 0.
	for i := 1; i <= 10; i++ {
		t += d[i]
	}
	if t > 0 {
		for i := 1; i <= 10; i++ {
			d[i] /= t
		}
	}
	return d
}
func pool(d Counts, cards ...int) Counts {
	p := full
	for i := 1; i <= 10; i++ {
		p[i] -= d[i]
	}
	for _, n := range cards {
		if n > 0 {
			p[n]--
		}
	}
	return p
}
func total(p Counts) int {
	t := 0
	for i := 1; i <= 10; i++ {
		if p[i] > 0 {
			t += p[i]
		}
	}
	return t
}
func uniform(p Counts) Dist {
	var d Dist
	for i := 1; i <= 10; i++ {
		d[i] = float64(max(0, float64(p[i])))
	}
	return norm(d)
}
func fit(d Dist, p Counts) Dist {
	for i := 1; i <= 10; i++ {
		if p[i] <= 0 {
			d[i] = 0
		}
	}
	d = norm(d)
	s := 0.
	for _, x := range d {
		s += x
	}
	if s == 0 {
		return uniform(p)
	}
	return d
}
func condition(d Dist, p Counts, draw int) Dist {
	if draw == 0 {
		return fit(d, p)
	}
	for i := 1; i <= 10; i++ {
		n := p[draw]
		if i == draw {
			n--
		}
		d[i] *= max(0, float64(n))
	}
	p[draw]--
	return fit(d, p)
}
func compare(a, b int) float64 {
	if a > b {
		return 1
	}
	if a == b {
		return .5
	}
	return 0
}
func avg(d Dist, f func(int) float64) float64 {
	t := 0.
	for i := 1; i <= 10; i++ {
		if d[i] > 0 {
			t += d[i] * f(i)
		}
	}
	return t
}
func bestGuess(d Dist, res bool) (int, float64) {
	n, b := 1, -1.
	for i := 1; i <= 10; i++ {
		v := d[i]
		if i == 10 && res {
			v *= .30
		}
		if v > b {
			n, b = i, v
		}
	}
	return n, b
}
func belief(v View) Dist {
	if j := viewJoint(v); j.active() {
		return j.hand()
	}
	p := pool(v.D, v.Pair[0], v.Pair[1])
	for i := 1; i <= 10; i++ {
		p[i] -= v.Extra[i]
	}
	return fit(v.Enemy, p)
}
func likelihood(a, b int, v View, c Config) float64 {
	if a == 10 {
		return 0
	}
	if a == b || b == 10 {
		return 1
	}
	// The human action model may allow mistakes, but a provable tactical
	// win or avoidable provable loss is much more compelling than a normal
	// heuristic preference. Only use the information available to the actor.
	if v.EnemyKnown || v.Left == 0 {
		if u, why := safetyChoice(v, c); why == "proven_win" || why == "avoid_proven_loss" {
			if u == a {
				return max(.95, c.Rational)
			}
			return 1 - max(.95, c.Rational)
		}
	}
	sa := baseScore(a, b, v, c) + strategyBonus(a, b, v, c)
	sb := baseScore(b, a, v, c) + strategyBonus(b, a, v, c)
	if math.Abs(sa-sb) < 1e-9 {
		return .5
	}
	q := .5 + (c.Rational-.5)*min(1, math.Abs(sa-sb)/.12)
	if sa < sb {
		return 1 - q
	}
	return q
}

// One-ply action model. Opponent never receives the true hidden hand, only its inferred distribution.
func baseScore(use, keep int, v View, c Config) float64 {
	if use == 10 {
		return -100
	}
	d := belief(v)
	early := clamp(float64(v.Left)/12, 0, 1)
	late := 1 - early
	face := v.Face && v.D[6] == 0
	active := !v.EnemyGuard
	win := avg(d, func(n int) float64 { return compare(keep, n) })
	if v.Left == 0 {
		if !active {
			return win
		}
		switch use {
		case 2:
			return terminalGuess(v, keep, d)
		case 6:
			if !face {
				return avg(d, func(n int) float64 {
					if keep == n {
						return .5
					}
					if keep > n {
						return 1
					}
					return 0
				})
			}
		case 8:
			return 1 - win
		}
		return win
	}
	// Hold value is deliberately not just rank: 2 is a future attack, 8 is hard to conceal.
	hv := []float64{0, .13, .55, .43, .45, .48, .48, .52, .33, .72, .84}[keep]
	if keep == 1 && v.D[1] > 0 {
		hv = .62
	}
	if keep == 2 && v.D[6] > 0 && v.D[6] < 2 {
		hv -= .11
	}
	if keep == 9 && v.D[10] > 0 {
		hv -= .08
	}
	value := .32 + c.Future*early*hv*.32 + c.Rank*late*(float64(keep)-5.5)*.065
	q := v.OwnPublic[keep]
	if v.OwnKnown && keep == v.Pair[0] {
		q = 1
	}
	if q == 0 {
		q = .1
	}
	if keep >= 8 && early > .4 {
		q = max(q, .26)
	}
	rem := pool(v.D, use, keep)
	for i := 1; i <= 10; i++ {
		rem[i] -= v.Extra[i]
	}
	n := max(1, float64(total(rem)-1))
	p2 := d[2] + (1-d[2])*float64(max(0, float64(rem[2])))/n
	p9 := d[9] + (1-d[9])*float64(max(0, float64(rem[9])))/n
	p6 := d[6] + (1-d[6])*float64(max(0, float64(rem[6])))/n
	if j := viewJoint(v); j.active() {
		p2 = jointPossession(j, v, 2)
		p6 = jointPossession(j, v, 6)
		p9 = jointPossession(j, v, 9)
	}
	risk := p2 * q * .65
	if v.D[6] > 0 && v.D[6] < 2 || !v.Face && v.D[6] < 2 {
		risk += p6 * avg(d, func(x int) float64 {
			if x > keep {
				return .65
			}
			return .08
		})
	}
	if keep == 10 {
		risk = p9 * (.35 + .6*q)
		if v.D[1] == 1 {
			risk += .05
		}
	}
	if keep == 8 && early > .4 {
		risk += .14 * early * p2
		if face {
			risk += .05
		}
	}
	if use == 4 {
		risk = 0
	}
	value -= c.Risk * risk * .48
	if !active && use != 4 && use != 7 {
		if use == 8 && early > .4 {
			value += .10 * c.Risk * early
		}
		return value
	}
	switch use {
	case 1:
		if v.D[1] > 0 {
			value += .15 + c.Info*.07
		} else {
			value += .035
		}
	case 2:
		_, h := bestGuess(d, v.Reserve)
		value += h * .55
		if h < c.Hit && (!v.OwnKnown || v.Pair[0] != 2) {
			value -= .15 * (c.Hit - h)
		}
	case 3:
		value += c.Info * .17 * early * (1 - maxProb(d))
		if v.D[2] == 2 && v.D[6] == 2 {
			value -= .06
		}
	case 4:
		value += .045
	case 5:
		value += .075 + .13*avg(d, func(x int) float64 { return float64(x-1) / 9 })
	case 6:
		if face {
			value += c.Info * .16 * early * (1 - maxProb(d))
			value -= c.Risk * (p2*.32 + p6*(1-float64(keep)/10)*.24)
		} else {
			w := avg(d, func(x int) float64 {
				if keep > x {
					if x == 10 && v.Reserve {
						return .3
					}
					return 1
				}
				if keep == x {
					return .5
				}
				if keep == 10 && v.Reserve {
					return .3
				}
				return 0
			})
			if w >= c.Duel {
				return w
			}
			return w - .05
		}
	case 7:
		if v.Left >= 2 {
			value += .15 * c.Future * min(1, float64(v.Left-1)/3)
		}
	case 8:
		value = .32 + c.Rank*late*avg(d, func(x int) float64 { return (float64(x) - 5.5) * .065 }) + c.Future*early*avg(d, func(x int) float64 { return float64(x) / 10 })*.24 - c.Risk*(p2*.25+boolf(keep == 2)*.19+boolf(keep == 9)*.12)
		value += .06 * (1 - early)
	case 9:
		value += .14 + c.Info*.06 + max(d[10], float64(rem[10])/n)*.38
	}
	return value
}

// Next-opponent-turn threat calculation. Enumerates mutually exclusive hand pairs and actions.
// For forced-draw effects the first prototype retains the lightweight heuristic;
// optional rollouts use the full transition engine.
type Threat struct{ Soldier, Duel, Emperor, Boy, Death float64 }

func (t Threat) Total() float64                         { return t.Soldier + t.Duel + t.Emperor + t.Boy + t.Death }
func nextThreat(use, keep int, v View, c Config) Threat { return detailedThreat(use, keep, v, c) }
func score(use, keep int, v View, c Config) float64 {
	if use == 10 || v.Left == 0 {
		return baseScore(use, keep, v, c)
	}
	if use == 6 && !v.EnemyGuard && (!v.Face || v.D[6] > 0) {
		return baseScore(use, keep, v, c)
	}
	plain := c
	plain.Risk = 0
	// Score is a heuristic utility, not a calibrated win probability.
	return baseScore(use, keep, v, plain) + strategyBonus(use, keep, v, c) - c.Risk*.65*nextThreat(use, keep, v, c).Total()
}
func forcedBlind(prior Dist, p Counts, drop int) Dist {
	prior = fit(prior, p)
	var d Dist
	for a := 1; a <= 10; a++ {
		if prior[a] == 0 {
			continue
		}
		q := p
		q[a]--
		t := total(q)
		if t == 0 {
			continue
		}
		for b := 1; b <= 10; b++ {
			if q[b] <= 0 {
				continue
			}
			w := prior[a] * float64(q[b]) / float64(t) * .5
			if a == drop {
				d[b] += w
			}
			if b == drop {
				d[a] += w
			}
		}
	}
	p[drop]--
	return fit(d, p)
}
func boolf(b bool) float64 {
	if b {
		return 1
	}
	return 0
}
func maxProb(d Dist) float64 {
	b := 0.
	for _, x := range d {
		b = max(b, x)
	}
	return b
}
func terminalGuess(v View, k int, d Dist) float64 {
	base := avg(d, func(x int) float64 { return compare(k, x) })
	b := base
	for n := 1; n <= 10; n++ {
		hit := 1.
		if n == 10 && v.Reserve {
			p := pool(v.D, 2, k, n)
			hit = avg(uniform(p), func(x int) float64 { return compare(k, x) })
		}
		b = max(b, base+d[n]*(hit-compare(k, n)))
	}
	return b
}
func policyWith(v View, c Config, detailed bool) int {
	a, b := v.Pair[0], v.Pair[1]
	if a == 10 {
		return b
	}
	if b == 10 || a == b {
		return a
	}
	if u, _ := safetyChoice(v, c); u != 0 {
		return u
	}
	if u := sagePriority(v, c); u != 0 {
		return u
	}
	f := baseScore
	if detailed {
		f = score
	}
	if f(a, b, v, c) >= f(b, a, v, c) {
		return a
	}
	return b
}
func policy(v View, c Config) int { return policyWith(v, c, true) }
func makeView(g *Game, p, draw int, extra Counts) View {
	return View{Pair: [2]int{g.H[p], draw}, D: g.D, Left: len(g.Deck), Reserve: g.Reserve != 0, Guard: g.Guard[p], EnemyGuard: g.Guard[1-p], EnemySage: g.Sage[1-p], Face: g.Face, Revolution: g.Revolution, OwnKnown: g.Known[p], EnemyKnown: g.Known[1-p], Enemy: g.B[p], OwnPublic: g.Public[p], EnemyPublic: g.Public[1-p], Extra: extra, J: g.J[p]}
}

// Bayesian update from observed rank only. Enumerate BOTH possible origins of
// that rank; the actual old/new positions are not evidence. The old rank in
// each hypothesis is used only for reasoning about previously disclosed cards.
// The acting player's view uses only public inference plus explicitly revealed information.
func infer(prior Dist, p Counts, used int, v View, actorKnows int, c Config, sage bool) Dist {
	prior = fit(prior, p)
	var out Dist
	for old := 1; old <= 10; old++ {
		if prior[old] == 0 {
			continue
		}
		q := p
		q[old]--
		t := total(q)
		if t == 0 {
			continue
		}
		for draw := 1; draw <= 10; draw++ {
			if q[draw] <= 0 || old != used && draw != used {
				continue
			}
			keep := old
			if old == used {
				keep = draw
			}
			w := prior[old] * float64(q[draw]) / float64(t)
			if sage {
				w *= .6 + .09*float64(draw)
			}
			vv := v
			vv.Pair = [2]int{old, draw}
			vv.Enemy = fit(v.Enemy, pool(v.D, old, draw))
			if actorKnows > 0 {
				vv.Enemy = point(actorKnows)
			}
			out[keep] += w * observedLikelihood(used, keep, vv, c)
		}
	}
	pp := p
	pp[used]--
	return fit(out, pp)
}
func draw(g *Game) int {
	if len(g.Deck) == 0 {
		return 0
	}
	n := g.Deck[0]
	g.Deck = g.Deck[1:]
	return n
}
func reveal(g *Game, p int) {
	if g.J[1-p].active() {
		setJoint(g, 1-p, g.J[1-p].seenHand(g.H[p]))
	}
	g.B[1-p] = point(g.H[p])
	g.Public[p] = point(g.H[p])
	g.Known[p] = true
}
func end(g *Game, w int) { g.End = true; g.Winner = w }
func finish(g *Game) {
	if g.End {
		return
	}
	a, b := g.H[0], g.H[1]
	if a > b {
		end(g, 0)
	} else if a < b {
		end(g, 1)
	} else {
		end(g, -1)
	}
}
func rebirth(g *Game, p int) {
	jOwn, jOpp := g.J[p], g.J[1-p]
	g.H[p] = g.Reserve
	g.Reserve = 0
	g.Known[p] = false
	g.Public[p] = uniform(pool(g.D))
	g.B[1-p] = uniform(pool(g.D, g.H[1-p]))
	g.B[p] = fit(g.B[p], pool(g.D, g.H[p]))
	if jOwn.active() {
		setJoint(g, p, jOwn.ownReborn(g.H[p]))
	}
	if jOpp.active() {
		setJoint(g, 1-p, jOpp.enemyReborn())
	}
}
func lose(g *Game, p, cause int) bool {
	n := g.H[p]
	if n > 0 && g.J[1-p].active() {
		setJoint(g, 1-p, g.J[1-p].seenHand(n))
	}
	if n > 0 {
		g.D[n]++
	}
	g.H[p] = 0
	if n == 10 && cause != 9 && g.Reserve > 0 {
		rebirth(g, p)
		return false
	}
	return true
}
func chooseGuess(v View, k int, c Config) int {
	if g := proofGuess(v, k); g != 0 {
		return g
	}
	d := belief(v)
	if v.Left > 0 {
		n, _ := bestGuess(d, v.Reserve)
		return n
	}
	base := avg(d, func(x int) float64 { return compare(k, x) })
	best, n := base-1, 1
	for x := 1; x <= 10; x++ {
		hit := 1.
		if x == 10 && v.Reserve {
			hit = avg(uniform(pool(v.D, k, 2, x)), func(z int) float64 { return compare(k, z) })
		}
		s := base + d[x]*(hit-compare(k, x))
		if s > best {
			best, n = s, x
		}
	}
	return n
}
func pickValue(g *Game, p, drop, keep, e int, c Config) float64 {
	if drop == 10 {
		if e == 9 || g.Reserve == 0 {
			return 1
		}
		if len(g.Deck) == 0 {
			return avg(uniform(pool(g.D, g.H[p], drop, keep)), func(x int) float64 { return compare(g.H[p], x) })
		}
		return .58
	}
	if e == 1 && g.Revolution && drop == 9 {
		return 1
	}
	if len(g.Deck) == 0 {
		return compare(g.H[p], keep)
	}
	late := 1 - clamp(float64(len(g.Deck))/10, 0, 1)
	risk := 0.
	if keep == 2 && g.Known[p] {
		risk = .40
	}
	if keep == 6 && (g.D[6] > 0 || !g.Face) && g.H[p] < 7 {
		risk = .23
	}
	if keep == 9 && g.H[p] == 10 {
		risk = .5
	}
	if keep == 8 && g.H[p] >= 8 {
		risk = .23
	}
	return .55 - late*float64(keep)/25 - c.Risk*risk*.6 + float64(drop)*.008
}
func play(g *Game, p, dr, use int, c Config, r *rand.Rand, wasSage bool) {
	playWithDeath(g, p, dr, use, c, r, wasSage, -1)
}

// deathPick: -1 normal random, 0 discard drawn card, 1 discard retained card.
func playWithDeath(g *Game, p, dr, use int, c Config, r *rand.Rand, wasSage bool, deathPick int) {
	playWithEffects(g, p, dr, use, c, r, wasSage, deathPick, 0)
}
func playWithEffects(g *Game, p, dr, use int, c Config, r *rand.Rand, wasSage bool, deathPick, budget int) {
	playWithEffectsCached(g, p, dr, use, c, r, wasSage, deathPick, budget, nil)
}
func playWithEffectsCached(g *Game, p, dr, use int, c Config, r *rand.Rand, wasSage bool, deathPick, budget int, cache effectCache) {
	defer fitPublicAfterAction(g)
	o := 1 - p
	old := g.H[p]
	keep := old
	if use == old {
		keep = dr
	}
	if keep == 0 || use == 10 {
		panic("illegal play")
	}
	v := makeView(g, p, dr, Counts{})
	g.H[p] = keep
	// Update the observer's belief before removing the public discard.
	ov := v
	ov.J = Joint{} // never disclose actor private Sage observations
	ov.Enemy = g.Public[o]
	ov.OwnPublic = g.Public[p]
	ov.OwnKnown = g.Known[p]
	actualKnown := 0
	if g.Known[o] {
		actualKnown = g.H[o]
	}
	if g.J[o].active() {
		j := g.J[o].enemyDiscard(pool(g.D, g.H[o]), use, wasSage, func(a, b int) float64 {
			vv := ov
			vv.Pair = [2]int{a, b}
			vv.Enemy = fit(ov.Enemy, pool(v.D, a, b))
			if actualKnown > 0 {
				vv.Enemy = point(actualKnown)
			}
			k := a
			if a == use {
				k = b
			}
			return observedLikelihood(use, k, vv, standard)
		})
		if j.active() {
			setJoint(g, o, j)
		} else {
			g.J[o] = Joint{}
			g.B[o] = infer(g.B[o], pool(g.D, g.H[o]), use, ov, actualKnown, standard, wasSage)
		}
	} else {
		g.B[o] = infer(g.B[o], pool(g.D, g.H[o]), use, ov, actualKnown, standard, wasSage)
	}
	// Public-only mirror: no private cards supplied unless they were explicitly exposed.
	pv := ov
	pv.Enemy = g.Public[o]
	// A publicly revealed counterpart is not part of the actor's possible pair.
	publicPool := pool(g.D, actualKnown)
	g.Public[p] = infer(g.Public[p], publicPool, use, pv, actualKnown, standard, wasSage)
	// A previously revealed rank can be retained with certainty ONLY when the
	// observed discard is different. This deduction needs no card positions.
	knownRank := 0
	if g.Known[p] {
		for rank := 1; rank <= 10; rank++ {
			if ov.OwnPublic[rank] == 1 {
				knownRank = rank
				break
			}
		}
	}
	g.Known[p] = knownRank != 0 && knownRank != use
	if g.Known[p] {
		if g.J[o].active() {
			setJoint(g, o, g.J[o].seenHand(knownRank))
		}
		g.B[o] = point(knownRank)
		g.Public[p] = point(knownRank)
	}
	g.D[use]++
	g.B[p] = fit(g.B[p], pool(g.D, keep))
	if use == 4 {
		g.Guard[p] = true
		return
	}
	if use == 7 {
		g.Sage[p] = true
		return
	}
	if g.Guard[o] {
		return
	}
	switch use {
	case 1, 5, 9:
		if use == 1 && g.D[1] == 1 || len(g.Deck) == 0 {
			return
		}
		n := draw(g)
		observeOwnDraw(g, o, n)
		x := g.H[o]
		drop, rest := x, n
		if use == 5 {
			if deathPick == 0 || (deathPick < 0 && r.Intn(2) == 0) {
				drop, rest = n, x
			}
			var d Dist
			prior := fit(g.B[p], pool(g.D, g.H[p]))
			pp := pool(g.D, g.H[p])
			for a := 1; a <= 10; a++ {
				if prior[a] == 0 {
					continue
				}
				q := pp
				q[a]--
				t := total(q)
				if t == 0 {
					continue
				}
				for b := 1; b <= 10; b++ {
					if q[b] <= 0 {
						continue
					}
					w := prior[a] * float64(q[b]) / float64(t) * .5
					if a == drop {
						d[b] += w
					}
					if b == drop {
						d[a] += w
					}
				}
			}
			g.B[p] = fit(d, pool(g.D, g.H[p], drop))
			if g.J[p].active() {
				setJoint(g, p, g.J[p].blindDrop(pp, drop))
			}
			// A blind discard does not erase previously confirmed information.
			// If its rank differs from the revealed old card, the old card
			// necessarily survives, independently of shuffled positions.
			knownRank := 0
			if g.Known[o] {
				for rank := 1; rank <= 10; rank++ {
					if g.Public[o][rank] >= 1-1e-10 {
						knownRank = rank
						break
					}
				}
			}
			g.Public[o] = forcedBlind(g.Public[o], pool(g.D), drop)
			g.Known[o] = knownRank != 0 && knownRank != drop
			if g.Known[o] {
				if g.J[p].active() {
					setJoint(g, p, g.J[p].seenHand(knownRank))
				}
				g.B[p] = point(knownRank)
				g.Public[o] = point(knownRank)
			}
		} else {
			pick := x
			if a, b := pickValue(g, p, n, x, use, c), pickValue(g, p, x, n, use, c); a > b || a == b && n < x {
				pick = n
			}
			if g.J[p].active() {
				setJoint(g, p, g.J[p].observedPair(pool(g.D, g.H[p]), x, n))
			}
			dv := dropView(g, p, x, n)
			if forced := safeDrop(dv, use); forced != 0 {
				pick = forced
			} else if budget > 0 {
				pick = cache.choose(dv, use, c, budget, pick)
			}
			if pick == n {
				drop, rest = n, x
			}
			g.Known[o] = true
			if g.J[p].active() {
				setJoint(g, p, g.J[p].replaceHand(rest))
			}
			g.B[p] = point(rest)
			g.Public[o] = point(rest)
		}
		g.D[drop]++
		g.H[o] = rest
		if drop == 10 {
			g.D[rest]++
			g.H[o] = 0
			if use != 9 && g.Reserve > 0 {
				rebirth(g, o)
			} else {
				end(g, p)
			}
		} else if use == 1 && g.Revolution && drop == 9 {
			g.D[rest]++
			g.H[o] = 0
			end(g, p)
		}
	case 2:
		guess := chooseGuess(v, keep, c)
		if budget > 0 {
			guess = cache.choose(singleView(g, p), 2, c, budget, guess)
		}
		observeSoldierGuess(g, p, guess)
		if guess == g.H[o] {
			if lose(g, o, 2) {
				end(g, p)
			}
		} else {
			if g.J[p].active() {
				setJoint(g, p, g.J[p].notHand(guess))
			}
			g.B[p][guess] = 0
			g.B[p] = fit(g.B[p], pool(g.D, keep))
			g.Public[o][guess] = 0
			g.Public[o] = fit(g.Public[o], pool(g.D))
		}
	case 3:
		reveal(g, o)
	case 6:
		reveal(g, p)
		reveal(g, o)
		if g.Face && g.D[6] == 1 {
			return
		}
		a, b := g.H[p], g.H[o]
		if a > b {
			if lose(g, o, 6) {
				end(g, p)
			}
		} else if a < b {
			if lose(g, p, 6) {
				end(g, o)
			}
		} else {
			l := lose(g, p, 6)
			rr := lose(g, o, 6)
			if l && rr {
				end(g, -1)
			} else if l {
				end(g, o)
			} else if rr {
				end(g, p)
			}
		}
	case 8:
		for who := 0; who < 2; who++ {
			if g.J[who].active() {
				setJoint(g, who, g.J[who].seenHand(g.H[1-who]).replaceHand(g.H[who]))
			}
		}
		g.H[p], g.H[o] = g.H[o], g.H[p]
		reveal(g, p)
		reveal(g, o)
		g.Public[p] = point(g.H[p])
		g.Public[o] = point(g.H[o])
	}
}
func newGame(r *rand.Rand) Game {
	cards := []int{}
	for n := 1; n <= 10; n++ {
		for i := 0; i < full[n]; i++ {
			cards = append(cards, n)
		}
	}
	r.Shuffle(len(cards), func(i, j int) { cards[i], cards[j] = cards[j], cards[i] })
	g := Game{H: [2]int{cards[0], cards[1]}, Reserve: cards[2], Deck: append([]int{}, cards[3:]...), Face: true, Winner: -1}
	for p := 0; p < 2; p++ {
		g.B[p] = uniform(pool(g.D, g.H[p]))
		g.Public[p] = uniform(full)
		if persistentJoint {
			setJoint(&g, p, jointInit(g.B[p], pool(g.D, g.H[p]), true))
		}
	}
	return g
}
func selectSage(g *Game, p int, choices []int, c Config, roll int) int {
	return selectSageEffects(g, p, choices, c, roll, 0, nil)
}
func observeSageChoices(g *Game, p int, choices []int) {
	prior := g.B[p]
	pp := pool(g.D, g.H[p])
	j := g.J[p]
	if !j.active() {
		j = jointInit(prior, pp, g.Reserve != 0)
	}
	for _, n := range choices {
		prior = condition(prior, pp, n)
		j = j.ownDraw(pp, n)
		pp[n]--
	}
	g.B[p] = prior
	if j.active() {
		setJoint(g, p, j)
	}
}
func selectSageEffects(g *Game, p int, choices []int, c Config, roll, budget int, plan *int) int {
	observeSageChoices(g, p, choices)
	best := -1e9
	ix := 0
	for i, n := range choices {
		var extra Counts
		for j, x := range choices {
			if i != j {
				extra[x]++
			}
		}
		v := makeView(g, p, n, extra)
		v.Left += len(choices) - 1
		u := policy(v, c)
		if roll == -2 {
			u = legacyPolicyWith(v, c, true)
		}
		k := g.H[p]
		if u == k {
			k = n
		}
		s := score(u, k, v, c)
		if roll == -2 {
			s = legacyScore(u, k, v, c)
		}
		if s > best {
			best, ix = s, i
		}
	}
	if (budget > 0 || (roll >= 0 && useDeepSage(len(g.Deck)+len(choices)-1))) && len(choices) > 1 {
		var use int
		fallback := ix
		if roll >= 0 && turnClock != nil {
			ix, use = safeSageFallback(g, p, choices, c, ix)
		}
		if roll >= 0 && useDeepSage(len(g.Deck)+len(choices)-1) {
			ix, use = stagedDeepSage(g, p, choices, c, fallback, ix, use)
		} else if roll >= 0 && sageSamples > 0 && len(g.Deck)+len(choices)-1 > 5 {
			ix, use = adaptiveSage(g, p, choices, c, budget, fallback)
		} else {
			trySearch(func() { ix, use = bestSage(g, p, choices, c, budget, fallback) })
		}
		if plan != nil {
			*plan = use
		}
	}
	dr := choices[ix]
	for i, n := range choices {
		if i != ix {
			g.Deck = append(g.Deck, n)
		}
	}

	return dr
}

func drawForTurn(g *Game, p int, c Config, r *rand.Rand, roll int) (int, bool) {
	return drawForTurnEffects(g, p, c, r, roll, 0, nil)
}
func drawForTurnEffects(g *Game, p int, c Config, r *rand.Rand, roll, budget int, plan *int) (int, bool) {
	g.Guard[p] = false
	was := g.Sage[p]
	g.Sage[p] = false
	dr := 0
	if was {
		choices := []int{}
		for len(choices) < 3 && len(g.Deck) > 0 {
			choices = append(choices, draw(g))
		}
		dr = selectSageEffects(g, p, choices, c, roll, budget, plan)
		r.Shuffle(len(g.Deck), func(i, j int) { g.Deck[i], g.Deck[j] = g.Deck[j], g.Deck[i] })
	} else {
		dr = draw(g)
		observeOwnDraw(g, p, dr)
	}
	return dr, was
}

func turn(g *Game, p int, c Config, r *rand.Rand, roll int) {
	if roll >= 0 {
		defer beginDecisionTurn()()
	} else {
		checkDeadline()
	}
	if len(g.Deck) == 0 {
		finish(g)
		return
	}
	budget := 0
	if roll >= 0 {
		budget = effectSamples
	}
	plan := 0
	lastDeepLimit = -1
	dr, was := drawForTurnEffects(g, p, c, r, roll, budget, &plan)
	v := makeView(g, p, dr, Counts{})
	v.RootSage = was
	use := policyWith(v, c, roll >= 0)
	if roll == -2 {
		use = legacyPolicyWith(v, c, true)
	}
	if plan != 0 {
		use = plan
	} else if preferred := sagePriority(v, c); roll != -2 && preferred != 0 {
		use = preferred
	} else if v.Pair[0] != v.Pair[1] && v.Pair[0] != 10 && v.Pair[1] != 10 {
		if roll >= 0 && endgameMode == "exact" && v.Left <= 5 {
			if deepFinalEnabled && v.Left <= deepContinuationLimit {
				use = stagedDeepChoice(v, c, use)
			} else {
				trySearch(func() { use = exactChoice(v, c) })
			}
		} else if roll > 0 && v.Left > 0 && ((v.Left <= 5 && endgameMode == "sample") || (v.Left > 5 && allStagesRollout)) {
			trySearch(func() { use = rolloutChoice(v, c, r, roll) })
		} else if roll >= 0 && v.Left > 5 && lookaheadSamples > 0 {
			use = forecastChoice(v, c, lookaheadSamples)
		}
	}
	if roll != -2 {
		if forced, _ := safetyChoice(v, c); forced != 0 {
			use = forced
		}
	}
	if roll >= 0 && auditDecision != nil {
		auditDecision(v, c, use)
	}
	if roll >= 0 && deepFinalEnabled && endgameMode == "exact" && (v.Left <= deepContinuationLimit || was && useDeepSage(v.Left)) {
		// Effect decisions are pure searches; use the same continuation depth as the plan.
		if lastDeepLimit != 0 {
			old := deepSearchLimit
			deepSearchLimit = lastDeepLimit
			if lastDeepLimit < 0 {
				deepSearchLimit = 2
			}
			withDeepFinal(func() { playWithEffects(g, p, dr, use, c, r, was, -1, 1) })
			deepSearchLimit = old
		} else {
			playWithEffects(g, p, dr, use, c, r, was, -1, 1)
		}
	} else {
		playWithEffects(g, p, dr, use, c, r, was, -1, budget)
	}
	if !g.End && len(g.Deck) == 0 {
		finish(g)
	}
}
func runGame(seed int64, cs [2]Config, start, roll int) int {
	r := rand.New(rand.NewSource(seed))
	g := newGame(r)
	for p := start; !g.End; p = 1 - p {
		turn(&g, p, cs[p], r, roll)
	}
	return g.Winner
}
func sample(d Dist, r *rand.Rand) int {
	x := r.Float64()
	last := 0
	for i := 1; i <= 10; i++ {
		if d[i] > 0 {
			last = i
		}
		x -= d[i]
		if x < 0 {
			return i
		}
	}
	return last
}

// Root sampling from the player's information only. Future players use their own simulated observations.
func world(v View, r *rand.Rand) Game {
	a, b := v.Pair[0], v.Pair[1]
	opp := sample(belief(v), r)
	j := viewJoint(v)
	res := 0
	if j.active() {
		opp, res = sampleJoint(j, r)
	}
	p := pool(v.D, a, b, opp, res)
	cards := []int{}
	for n := 1; n <= 10; n++ {
		for i := 0; i < p[n]; i++ {
			cards = append(cards, n)
		}
	}
	r.Shuffle(len(cards), func(i, j int) { cards[i], cards[j] = cards[j], cards[i] })
	g := Game{H: [2]int{a, opp}, D: v.D, Guard: [2]bool{v.Guard, v.EnemyGuard}, Sage: [2]bool{false, v.EnemySage}, Known: [2]bool{v.OwnKnown, v.EnemyKnown}, Face: v.Face, Revolution: v.Revolution, Winner: -1}
	if v.Reserve {
		if j.active() {
			g.Reserve = res
		} else {
			g.Reserve = cards[0]
			cards = cards[1:]
		}
	}
	g.J[0] = j
	g.Deck = cards
	g.B[0] = belief(v)
	g.B[1] = fit(v.OwnPublic, pool(v.D, opp))
	if v.OwnKnown {
		g.B[1] = point(a)
	}
	g.Public = [2]Dist{v.OwnPublic, fit(v.EnemyPublic, pool(v.D))}
	if v.EnemyKnown {
		g.Public[1] = point(opp)
	}
	return g
}
func rolloutChoice(v View, c Config, r *rand.Rand, n int) int {
	if forced, _ := safetyChoice(v, c); forced != 0 {
		return forced
	}
	a, b := v.Pair[0], v.Pair[1]
	var sums [2]float64
	cache := make(effectCache)
	for i := 0; i < n; i++ {
		checkDeadline()
		seed := r.Int63()
		for j, u := range []int{a, b} {
			rr := rand.New(rand.NewSource(seed))
			g := world(v, rr)
			playWithEffectsCached(&g, 0, b, u, c, rr, v.RootSage, -1, rootBudget(effectSamples), cache)
			if !g.End && len(g.Deck) == 0 {
				finish(&g)
			}
			for p := 1; !g.End; p = 1 - p {
				turn(&g, p, c, rr, -1)
			}
			if g.Winner == 0 {
				sums[j]++
			} else if g.Winner == -1 {
				sums[j] += .5
			}
		}
	}
	if sums[0] == sums[1] {
		return policy(v, c)
	}
	if sums[0] > sums[1] {
		return a
	}
	return b
}

type Result struct {
	Config              Config
	Wins, Losses, Draws int
	Score               float64
}

func evaluate(c Config, games int, seed int64, roll int) Result {
	return evaluateAgainst(c, games, seed, roll, []Config{weak, aggressive, cautious, ranked, standard})
}
func evaluateAgainst(c Config, games int, seed int64, roll int, opps []Config) Result {
	out := Result{Config: c}
	for i := 0; i < games; i++ {
		opp := opps[(i/2)%len(opps)]
		side := i % 2
		cs := [2]Config{c, opp}
		if side == 1 {
			cs = [2]Config{opp, c}
		}
		w := runGame(seed+int64(i/2)*7919, cs, 0, roll)
		if w == side {
			out.Wins++
		} else if w == -1 {
			out.Draws++
		} else {
			out.Losses++
		}
	}
	out.Score = (float64(out.Wins) + .5*float64(out.Draws)) / float64(games)
	return out
}
func simulatorMain() {
	audit := flag.String("audit", "", "write decision audit JSONL (and summary JSON)")
	games := flag.Int("games", 1000, "games per configuration (even)")
	candidates := flag.Int("candidates", 0, "random search candidates")
	seed := flag.Int64("seed", 806, "seed")
	allStages := flag.Bool("all-stages", false, "enable sampled game-to-end forecasts in early/midgame too (requires rollouts > 0)")
	mode := flag.String("endgame", "exact", "exact, sample, heuristic")
	deep := flag.Bool("deep-final", true, "re-evaluate all subsequent decisions with <=3 deck cards")
	sageLimit := flag.Int("sage-exact", 5, "deep Sage search before draw (3-6 cards)")
	look := flag.Int("lookahead", 24, "paired early/midgame forecast samples per action (0 disables)")
	depth := flag.Int("depth", 2, "detailed enemy turns in early/midgame (1-7)")
	effects := flag.Int("effects", 24, "effect decision samples (0 disables; <=5 deck exact)")
	sageN := flag.Int("sage-samples", 96, "initial early/midgame Sage samples per candidate (0 uses ordinary effect budget; max 384)")
	integrated := flag.Bool("integrated", true, "use the live effect-selection policy for the simulated root action")
	compareIntegration := flag.Bool("compare-integration", false, "compare integrated and separate root effect policies")
	compareEffects := flag.Bool("compare-effects", false, "compare improved effect selection to baseline")
	compareLook := flag.Bool("compare-lookahead", false, "compare v0.5 forecast versus v0.4 early policy with same endgame mode")
	compareEnd := flag.Bool("compare-endgame", false, "compare exact endgame against sampled v0.2 endgame")
	compareOld := flag.Bool("compare-v01", false, "compare old/new scoring on same engine")
	roll := flag.Int("rollouts", 0, "sampled game-to-end rollouts per action when 1-5 cards remain (both sides)")
	out := flag.String("out", "results.json", "output JSON")
	configFile := flag.String("config", "", "optional initial configuration JSON")
	refine := flag.Int("refine", 0, "local search candidates around best initial result")
	turnMS := flag.Int("turn-ms", 10000, "shared live turn calculation limit in milliseconds (0 disables)")
	thinkingMS := flag.Int("thinking-ms", 3000, "thinking indicator threshold in milliseconds")
	thinkingLog := flag.Bool("thinking-log", false, "print thinking indicator transitions to stderr")
	flag.Parse()
	if *turnMS < 0 || *thinkingMS < 0 {
		panic("negative time limit")
	}
	turnLimit = time.Duration(*turnMS) * time.Millisecond
	thinkingAfter = time.Duration(*thinkingMS) * time.Millisecond
	if *thinkingLog {
		onThinking = func(on bool) {
			if on {
				fmt.Fprintln(os.Stderr, "考慮中")
			} else {
				fmt.Fprintln(os.Stderr, "考慮終了")
			}
		}
	}
	allStagesRollout = *allStages
	endgameMode = *mode
	deepFinalEnabled = *deep
	if *sageLimit < 3 || *sageLimit > 6 {
		panic("sage-exact must be 3-6")
	}
	deepSageLimit = *sageLimit - 1
	lookaheadSamples = *look
	if *depth < 1 || *depth > 7 {
		panic("depth must be 1-7")
	}
	forecastEnemyDepth = *depth
	effectSamples = *effects
	if *sageN < 0 || *sageN > 384 {
		panic("sage-samples must be 0-384")
	}
	sageSamples = *sageN
	integratedEffects = *integrated
	if *compareIntegration {
		if *games < 2 || *games%2 != 0 || *effects < 1 || *look < 0 {
			panic("invalid comparison settings")
		}
		compareIntegrated(*games, *seed, *effects, *out)
		return
	}
	if *effects < 0 {
		panic("negative effects")
	}
	if *compareEffects {
		integratedEffects = false
		if *games < 2 || *games%2 != 0 || *effects < 1 {
			panic("comparison needs even games and positive effects")
		}
		compareEffectPolicies(*games, *seed, *effects, *out)
		return
	}
	if *look < 0 {
		panic("negative lookahead")
	}
	if endgameMode != "exact" && endgameMode != "sample" && endgameMode != "heuristic" {
		panic("invalid endgame mode")
	}
	if *compareLook {
		effectSamples = 0
		if *games < 2 || *games%2 != 0 || *look < 1 {
			panic("comparison needs even games and positive lookahead")
		}
		compareForecast(*games, *seed, *look, *out)
		return
	}
	if *compareEnd {
		effectSamples = 0
		lookaheadSamples = 0
		if *games < 2 || *games%2 != 0 || *roll < 1 {
			panic("comparison needs even games and positive rollouts")
		}
		compareEndgame(*games, *seed, *roll, *out)
		return
	}
	if *games < 2 || *games%2 != 0 || *candidates < 0 || *roll < 0 || *refine < 0 {
		panic("invalid options")
	}
	if *audit != "" {
		runAudit(*games, *seed, *roll, *audit)
		return
	}
	if *compareOld {
		effectSamples = 0
		lookaheadSamples = 0
		endgameMode = "heuristic"
		compareScoring(*games, *seed, *out)
		return
	}
	r := rand.New(rand.NewSource(*seed))
	initial := standard
	if *configFile != "" {
		raw, err := os.ReadFile(*configFile)
		if err != nil {
			panic(err)
		}
		if err = json.Unmarshal(raw, &initial); err != nil {
			panic(err)
		}
		if initial.Hit < 0 || initial.Hit > 1 || initial.Duel < 0 || initial.Duel > 1 || initial.Risk < 0 || initial.Info < 0 || initial.Future < 0 || initial.Rank < 0 || initial.Rational < .5 || initial.Rational >= 1 {
			panic("invalid config")
		}
	}
	configs := []Config{initial}
	for i := 0; i < *candidates; i++ {
		configs = append(configs, Config{.2 + r.Float64()*.7, .4 + r.Float64()*.55, .3 + r.Float64()*1.7, .3 + r.Float64()*1.5, .4 + r.Float64()*1.3, .4 + r.Float64()*1.6, .65 + r.Float64()*.30})
	}
	results := []Result{}
	for i, c := range configs {
		z := evaluate(c, *games, *seed, *roll)
		results = append(results, z)
		fmt.Printf("candidate %d: %dW %dL %dD score %.2f%%\n", i, z.Wins, z.Losses, z.Draws, z.Score*100)
	}
	sort.SliceStable(results, func(i, j int) bool { return results[i].Score > results[j].Score })
	if *refine > 0 {
		base := results[0].Config
		for i := 0; i < *refine; i++ {
			jitter := func(x, step, lo, hi float64) float64 { return clamp(x+(r.Float64()*2-1)*step, lo, hi) }
			c := Config{jitter(base.Hit, .12, .05, 1), jitter(base.Duel, .1, .3, 1), jitter(base.Risk, .3, 0, 3), jitter(base.Info, .3, 0, 3), jitter(base.Future, .3, 0, 3), jitter(base.Rank, .3, 0, 3), jitter(base.Rational, .08, .51, .99)}
			z := evaluate(c, *games, *seed, *roll)
			results = append(results, z)
			fmt.Printf("refine %d: %dW %dL %dD score %.2f%%\n", i, z.Wins, z.Losses, z.Draws, z.Score*100)
		}
		sort.SliceStable(results, func(i, j int) bool { return results[i].Score > results[j].Score })
	}
	heldout := []Config{{.48, .65, .8, 1.3, 1.25, .7, .85}, {.92, .82, 1.6, .8, .7, 1.3, .92}, {.38, .72, 1.25, 1.2, 1.1, 1.6, .8}, standard}
	validation := evaluateAgainst(results[0].Config, *games, *seed+100000003, *roll, heldout)
	baseline := evaluateAgainst(standard, *games, *seed+100000003, *roll, heldout)
	data := struct {
		Seed                      int64
		Games, Rollouts           int
		AllStages                 bool
		Lookahead, Depth, Effects int
		Endgame                   string
		Results                   []Result
		Validation, Baseline      Result
	}{*seed, *games, *roll, *allStages, *look, *depth, *effects, endgameMode, results, validation, baseline}
	f, e := os.Create(*out)
	if e != nil {
		panic(e)
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	if e = enc.Encode(data); e != nil {
		panic(e)
	}
	fmt.Printf("baseline validation: %dW %dL %dD score %.2f%%\n", baseline.Wins, baseline.Losses, baseline.Draws, baseline.Score*100)
	fmt.Printf("validation: %dW %dL %dD score %.2f%%\n", validation.Wins, validation.Losses, validation.Draws, validation.Score*100)
}
