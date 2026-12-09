package main

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"os"
	"time"
)

// Only live decisions invoke this search. Continuation policies stay lightweight
// and never re-enter effect search. Zero retains v0.5 selection.
var effectSamples int

// At an effect node, the acting player has one card. For public execution both
// target cards are observed, without distinguishing their previous positions.
type EffectView struct {
	Own, Left                                                                     int
	D                                                                             Counts
	Reserve, Guard, EnemyGuard, EnemySage, OwnKnown, EnemyKnown, Face, Revolution bool
	Enemy, OwnPublic, EnemyPublic                                                 Dist
	Pair                                                                          [2]int // sorted observed target pair, if public execution
	J                                                                             Joint
}

func singleView(g *Game, p int) EffectView {
	o := 1 - p
	return EffectView{Own: g.H[p], Left: len(g.Deck), D: g.D, Reserve: g.Reserve > 0, Guard: g.Guard[p], EnemyGuard: g.Guard[o], EnemySage: g.Sage[o], OwnKnown: g.Known[p], EnemyKnown: g.Known[o], Face: g.Face, Revolution: g.Revolution, Enemy: fit(g.B[p], pool(g.D, g.H[p])), OwnPublic: g.Public[p], EnemyPublic: g.Public[o], J: g.J[p]}
}
func dropView(g *Game, p, a, b int) EffectView {
	v := singleView(g, p)
	if a > b {
		a, b = b, a
	}
	v.Pair = [2]int{a, b}
	// The two revealed cards replace the older marginal: their order is immaterial.
	v.Enemy = Dist{}
	v.EnemyPublic = Dist{}
	v.EnemyKnown = false
	return v
}
func effectGame(v EffectView, opp int, cards []int) Game {
	g := Game{H: [2]int{v.Own, opp}, D: v.D, Guard: [2]bool{v.Guard, v.EnemyGuard}, Sage: [2]bool{false, v.EnemySage}, Known: [2]bool{v.OwnKnown, v.EnemyKnown}, Face: v.Face, Revolution: v.Revolution, Winner: -1}
	if v.Reserve {
		g.Reserve = cards[0]
		cards = cards[1:]
	}
	g.Deck = append([]int(nil), cards...)
	g.B[0] = v.Enemy
	g.J[0] = v.J
	g.B[1] = fit(v.OwnPublic, pool(v.D, opp))
	if v.OwnKnown {
		g.B[1] = point(v.Own)
	}
	g.Public = [2]Dist{v.OwnPublic, v.EnemyPublic}
	return g
}

// For ordinary effects the unknown pool includes the enemy hand. Public
// executions instead remove BOTH observed target cards before allocating deck/reserve.
func effectWorlds(v EffectView, budget int, visit func(Game, float64, int64)) {
	r := rand.New(rand.NewSource(forecastSeed(View{Pair: [2]int{v.Own, v.Pair[0]}, D: v.D, Left: v.Left, Enemy: v.Enemy, OwnPublic: v.OwnPublic})))
	n := v.Left
	if v.Reserve {
		n++
	}
	each := func(opp int, p Counts, w float64) {
		if total(p) != n {
			panic("effect: inconsistent pool")
		}
		orders(p, n, w, func(cards []int, ww float64) { visit(effectGame(v, opp, cards), ww, 0) })
	}
	pub := v.Pair[0] > 0
	if v.J.active() {
		j := v.J
		if pub {
			j = j.replaceHand(v.Pair[0])
			q := pool(v.D, v.Own, v.Pair[0], v.Pair[1])
			for h := 1; h <= 10; h++ {
				for z, w := range j[h] {
					if w > 0 && ((z > 0) != v.Reserve || z > 0 && q[z] <= 0) {
						j[h][z] = 0
					}
				}
			}
			j = j.normalized()
		} else {
			j = j.fitPool(pool(v.D, v.Own), v.Reserve)
		}
		if j.active() {
			v.J = j
			makeWorld := func(h, res int, w float64, random bool) {
				q := pool(v.D, v.Own, h, res)
				if pub {
					q = pool(v.D, v.Own, v.Pair[0], v.Pair[1], res)
				}
				if random {
					cards := countCards(q)
					r.Shuffle(len(cards), func(i, k int) { cards[i], cards[k] = cards[k], cards[i] })
					visit(effectGame(v, h, appendReserve(res, cards)), w, r.Int63())
				} else {
					orders(q, v.Left, w, func(cards []int, ww float64) { visit(effectGame(v, h, appendReserve(res, cards)), ww, 0) })
				}
			}
			if v.Left <= 5 {
				for h := 1; h <= 10; h++ {
					for res, w := range j[h] {
						if w > 0 {
							makeWorld(h, res, w, false)
						}
					}
				}
			} else {
				for i := 0; i < budget; i++ {
					h, res := sampleJoint(j, r)
					makeWorld(h, res, 1/float64(budget), true)
				}
			}
			return
		}
	}
	if v.Left <= 5 {
		if pub {
			each(v.Pair[0], pool(v.D, v.Own, v.Pair[0], v.Pair[1]), 1)
		} else {
			for x := 1; x <= 10; x++ {
				if v.Enemy[x] > 0 {
					each(x, pool(v.D, v.Own, x), v.Enemy[x])
				}
			}
		}
		return
	}
	for i := 0; i < budget; i++ {
		opp := v.Pair[0]
		var p Counts
		if pub {
			p = pool(v.D, v.Own, v.Pair[0], v.Pair[1])
		} else {
			opp = sample(v.Enemy, r)
			p = pool(v.D, v.Own, opp)
		}
		cards := []int{}
		for x := 1; x <= 10; x++ {
			for j := 0; j < p[x]; j++ {
				cards = append(cards, x)
			}
		}
		r.Shuffle(len(cards), func(i, j int) { cards[i], cards[j] = cards[j], cards[i] })
		visit(effectGame(v, opp, cards), 1/float64(budget), r.Int63())
	}
}
func resolveDrop(g *Game, p, drop, rest, e int) {
	defer fitPublicAfterAction(g)
	o := 1 - p
	g.D[drop]++
	g.H[o] = rest
	g.Known[o] = true
	if g.J[p].active() {
		setJoint(g, p, g.J[p].replaceHand(rest))
	}
	g.B[p] = point(rest)
	g.Public[o] = point(rest)
	g.B[o] = fit(g.Public[p], pool(g.D, rest))
	if g.Known[p] {
		g.B[o] = point(g.H[p])
	}
	if drop == 10 || e == 1 && g.Revolution && drop == 9 {
		g.D[rest]++
		g.H[o] = 0
		if drop == 10 && e != 9 && g.Reserve > 0 {
			rebirth(g, o)
		} else {
			end(g, p)
		}
	}
}
func resolveGuess(g *Game, p, guess int) {
	defer fitPublicAfterAction(g)
	o := 1 - p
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
		g.B[p] = fit(g.B[p], pool(g.D, g.H[p]))
		g.Public[o][guess] = 0
		g.Public[o] = fit(g.Public[o], pool(g.D))
	}
}
func finishEffect(g Game, exact bool, c Config, w float64, seed int64, out *Outcome) {
	checkDeadline()
	if exact {
		exactContinue(g, 1, c, w, out)
		return
	}
	r := rand.New(rand.NewSource(seed))
	if !g.End && len(g.Deck) == 0 {
		finish(&g)
	}
	for p := 1; !g.End; p = 1 - p {
		turn(&g, p, c, r, -1)
	}
	out.add(g.Winner, w)
}
func dropOutcomes(v EffectView, e int, c Config, budget int) [2]Outcome {
	var out [2]Outcome
	effectWorlds(v, budget, func(g Game, w float64, seed int64) {
		for i, a := range v.Pair {
			z := clone(g)
			resolveDrop(&z, 0, a, v.Pair[1-i], e)
			finishEffect(z, v.Left <= 5, c, w, seed, &out[i])
		}
	})
	return out
}
func bestDrop(v EffectView, e int, c Config, budget, fallback int) int {
	if forced := safeDrop(v, e); forced != 0 {
		return forced
	}
	a, b := v.Pair[0], v.Pair[1]
	if a == b {
		return a
	}
	if e == 9 || !v.Reserve {
		if a == 10 || b == 10 {
			return 10
		}
	}
	if e == 1 && v.Revolution && (a == 9 || b == 9) {
		return 9
	}
	o := dropOutcomes(v, e, c, budget)
	return chooseEffect([]int{a, b}, o[:], fallback)
}
func guessOutcomes(v EffectView, c Config, budget int) [11]Outcome {
	var out [11]Outcome
	effectWorlds(v, budget, func(g Game, w float64, seed int64) {
		for x := 1; x <= 10; x++ {
			z := clone(g)
			resolveGuess(&z, 0, x)
			finishEffect(z, v.Left <= 5, c, w, seed, &out[x])
		}
	})
	return out
}
func bestEffectGuess(v EffectView, c Config, budget, fallback int) int {
	if forced := effectProofGuess(v); forced != 0 {
		return forced
	}
	if v.Enemy[fallback] > 1-1e-10 && !(fallback == 10 && v.Reserve) {
		return fallback
	}
	o := guessOutcomes(v, c, budget)
	return chooseEffect([]int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}, o[1:], fallback)
}
func chooseEffect(actions []int, out []Outcome, fallback int) int {
	best := -1.
	choice := fallback
	for i, a := range actions {
		if math.Abs(out[i].Mass()-1) > 1e-7 {
			panic("effect: probability mass")
		}
		s := out[i].Score()
		if s > best+1e-10 || math.Abs(s-best) <= 1e-10 && a == fallback {
			best = s
			choice = a
		}
	}
	return choice
}

// Sage: all candidates are observed before choosing. Unselected cards must be
// in the future deck, not in the enemy hand or reserve. Compare each legal play
// under the same information set, then maximize AFTER aggregating hidden worlds.
func sageWorlds(v View, budget int, visit func(Game, float64, int64)) {
	seedView := v
	seedView.Extra[v.Pair[1]]++
	seedView.Pair[1] = 0
	r := rand.New(rand.NewSource(forecastSeed(seedView)))
	d := belief(v)
	a, b := v.Pair[0], v.Pair[1]
	extras := []int{}
	for x := 1; x <= 10; x++ {
		for j := 0; j < v.Extra[x]; j++ {
			extras = append(extras, x)
		}
	}
	ev := EffectView{Own: a, Left: v.Left, D: v.D, Reserve: v.Reserve, Guard: v.Guard, EnemyGuard: v.EnemyGuard, EnemySage: v.EnemySage, OwnKnown: v.OwnKnown, EnemyKnown: v.EnemyKnown, Face: v.Face, Revolution: v.Revolution, Enemy: d, OwnPublic: v.OwnPublic, EnemyPublic: v.EnemyPublic, J: viewJoint(v)}
	unknown := func(x int) Counts {
		q := pool(v.D, a, b, x)
		for j := 1; j <= 10; j++ {
			q[j] -= v.Extra[j]
		}
		return q
	}
	makeG := func(x, res int, deck []int) Game {
		cards := append([]int(nil), deck...)
		if v.Reserve {
			cards = append([]int{res}, cards...)
		}
		return effectGame(ev, x, cards)
	}
	if j := viewJoint(v); j.active() {
		makeWorld := func(h, res int, w float64, random bool) {
			q := pool(v.D, a, b, h, res)
			if random {
				cards := countCards(q)
				r.Shuffle(len(cards), func(i, k int) { cards[i], cards[k] = cards[k], cards[i] })
				visit(makeG(h, res, cards), w, r.Int63())
			} else {
				orders(q, v.Left, w, func(cards []int, ww float64) { visit(makeG(h, res, cards), ww, 0) })
			}
		}
		if v.Left <= 5 {
			for h := 1; h <= 10; h++ {
				for res, w := range j[h] {
					if w > 0 {
						makeWorld(h, res, w, false)
					}
				}
			}
		} else {
			for i := 0; i < budget; i++ {
				h, res := sampleJoint(j, r)
				makeWorld(h, res, 1/float64(budget), true)
			}
		}
		return
	}
	if v.Left <= 5 {
		for x := 1; x <= 10; x++ {
			if d[x] <= 0 {
				continue
			}
			q := unknown(x)
			if !v.Reserve {
				for _, e := range extras {
					q[e]++
				}
				orders(q, v.Left, d[x], func(deck []int, w float64) { visit(makeG(x, 0, deck), w, 0) })
				continue
			}
			n := total(q)
			for z := 1; z <= 10; z++ {
				if q[z] <= 0 {
					continue
				}
				qq := q
				qq[z]--
				for _, e := range extras {
					qq[e]++
				}
				orders(qq, v.Left, d[x]*float64(q[z])/float64(n), func(deck []int, w float64) { visit(makeG(x, z, deck), w, 0) })
			}
		}
	} else {
		for i := 0; i < budget; i++ {
			x := sample(d, r)
			q := unknown(x)
			cards := []int{}
			for j := 1; j <= 10; j++ {
				for k := 0; k < q[j]; k++ {
					cards = append(cards, j)
				}
			}
			r.Shuffle(len(cards), func(i, j int) { cards[i], cards[j] = cards[j], cards[i] })
			res := 0
			if v.Reserve {
				res = cards[0]
				cards = cards[1:]
			}
			cards = append(cards, extras...)
			r.Shuffle(len(cards), func(i, j int) { cards[i], cards[j] = cards[j], cards[i] })
			visit(makeG(x, res, cards), 1/float64(budget), r.Int63())
		}
	}
}
func sageOutcomes(v View, c Config, budget int) [2]Outcome {
	var out [2]Outcome
	cache := make(effectCache)
	sageWorlds(v, budget, func(g Game, w float64, seed int64) {
		for i, u := range v.Pair {
			if u == 10 {
				continue
			}
			z := clone(g)
			if v.Left <= 5 {
				exactPlayBudget(z, 0, v.Pair[1], u, c, true, w, &out[i], finalRootBudget(v, budget), cache)
			} else {
				r := rand.New(rand.NewSource(seed))
				playWithEffectsCached(&z, 0, v.Pair[1], u, c, r, true, -1, rootBudget(budget), cache)
				if !z.End && len(z.Deck) == 0 {
					finish(&z)
				}
				for p := 1; !z.End; p = 1 - p {
					turn(&z, p, c, r, -1)
				}
				out[i].add(z.Winner, w)
			}
		}
	})
	return out
}

// Proof priority is global across every draw/use plan, not just the two
// cards in one hand. A policy-conditioned score of 1 is not a proof.
func sageProofTier(v View, use int, c Config) int {
	switch proofMask(v, use, v.Pair[0]+v.Pair[1]-use, c) {
	case maskWin:
		return 2
	case maskLoss:
		return 0
	default:
		return 1
	}
}
func bestSage(g *Game, p int, choices []int, c Config, budget, fallback int) (int, int) {
	best := -1.
	bestTier := -1
	ix := fallback
	chosenUse := 0
	for i, n := range choices {
		checkDeadline()
		var extra Counts
		for j, x := range choices {
			if j != i {
				extra[x]++
			}
		}
		v := makeView(g, p, n, extra)
		v.Left += len(choices) - 1
		v.RootSage = true
		out := sageOutcomes(v, c, budget)
		u := policy(v, c)
		for j, x := range out {
			a := v.Pair[j]
			if !sagePlanAllowed(v, c, a) {
				continue
			}
			if math.Abs(x.Mass()-1) > 1e-7 {
				panic("sage mass")
			}
			tier := sageProofTier(v, a, c)
			score := x.Score()
			tie := math.Abs(score-best) <= 1e-10
			preferTie := (i == ix && a == u) || (i != ix && i == fallback)
			if tier > bestTier || tier == bestTier && (score > best+1e-10 || tie && preferTie) {
				bestTier, best, ix, chosenUse = tier, score, i, a
			}
		}
	}
	return ix, chosenUse
}
func compareEffectPolicies(games int, seed int64, budget int, out string) {
	old := effectSamples
	defer func() { effectSamples = old }()
	start := time.Now()
	z := Result{Config: standard}
	for i := 0; i < games; i++ {
		side := i % 2
		r := rand.New(rand.NewSource(seed + int64(i/2)*7919))
		g := newGame(r)
		for p := 0; !g.End; p = 1 - p {
			effectSamples = 0
			if p == side {
				effectSamples = budget
			}
			turn(&g, p, standard, r, 0)
		}
		switch g.Winner {
		case side:
			z.Wins++
		case -1:
			z.Draws++
		default:
			z.Losses++
		}
	}
	z.Score = (float64(z.Wins) + .5*float64(z.Draws)) / float64(games)
	data := struct {
		Seed                     int64
		Games, Budget, Lookahead int
		Endgame                  string
		Seconds                  float64
		Result                   Result
	}{seed, games, budget, lookaheadSamples, endgameMode, time.Since(start).Seconds(), z}
	b, _ := json.MarshalIndent(data, "", "  ")
	if err := os.WriteFile(out, b, 0644); err != nil {
		panic(err)
	}
	fmt.Printf("effect search vs baseline: %dW %dL %dD score %.2f%% (%.2fs)\n", z.Wins, z.Losses, z.Draws, z.Score*100, data.Seconds)
}
