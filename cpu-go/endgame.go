package main

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"os"
	"time"
)

// Scores count ties as half a win; Mass is tracked separately to detect missing branches.
type Outcome struct {
	Win, Draw, Loss float64
	Leaves          uint64
}

func (o Outcome) Mass() float64  { return o.Win + o.Draw + o.Loss }
func (o Outcome) Score() float64 { return o.Win + .5*o.Draw }
func (o *Outcome) add(w int, mass float64) {
	o.Leaves++
	switch w {
	case 0:
		o.Win += mass
	case 1:
		o.Loss += mass
	default:
		o.Draw += mass
	}
}

// Rank permutations, weighted by multiplicity (distinct physical cards are equally likely).
func orders(p Counts, n int, w float64, visit func([]int, float64)) {
	seq := make([]int, n)
	var rec func(Counts, int, float64)
	rec = func(q Counts, i int, z float64) {
		checkDeadline()
		if i == n {
			visit(append([]int(nil), seq...), z)
			return
		}
		t := total(q)
		if t == 0 {
			return
		}
		for x := 1; x <= 10; x++ {
			if q[x] > 0 {
				seq[i] = x
				qq := q
				qq[x]--
				rec(qq, i+1, z*float64(q[x])/float64(t))
			}
		}
	}
	rec(p, 0, w)
}
func clone(g Game) Game { g.Deck = append([]int(nil), g.Deck...); return g }

// All hidden worlds given the root belief. Future actions receive only their own View.
// As in v0.2, the posterior is a rank marginal and reserve/deck are exchangeable
// conditional on the opponent rank. The enumeration is exact conditional on that model.
func exactWorlds(v View, visit func(Game, float64)) {
	d := belief(v)
	a, b := v.Pair[0], v.Pair[1]
	if j := viewJoint(v); j.active() {
		for h := 1; h <= 10; h++ {
			for res, w := range j[h] {
				if w == 0 {
					continue
				}
				q := pool(v.D, a, b, h, res)
				orders(q, v.Left, w, func(deck []int, ww float64) {
					g := effectGame(EffectView{Own: a, Left: v.Left, D: v.D, Reserve: v.Reserve, Guard: v.Guard, EnemyGuard: v.EnemyGuard, EnemySage: v.EnemySage, OwnKnown: v.OwnKnown, EnemyKnown: v.EnemyKnown, Face: v.Face, Revolution: v.Revolution, Enemy: d, OwnPublic: v.OwnPublic, EnemyPublic: v.EnemyPublic, J: j}, h, appendReserve(res, deck))
					visit(g, ww)
				})
			}
		}
		return
	}
	for opp := 1; opp <= 10; opp++ {
		if d[opp] <= 0 {
			continue
		}
		p := pool(v.D, a, b, opp)
		n := v.Left
		if v.Reserve {
			n++
		}
		if total(p) != n {
			panic("endgame: inconsistent card pool")
		}
		orders(p, n, d[opp], func(cards []int, w float64) {
			g := Game{H: [2]int{a, opp}, D: v.D, Guard: [2]bool{v.Guard, v.EnemyGuard}, Sage: [2]bool{false, v.EnemySage}, Known: [2]bool{v.OwnKnown, v.EnemyKnown}, Face: v.Face, Revolution: v.Revolution, Winner: -1}
			if v.Reserve {
				g.Reserve = cards[0]
				cards = cards[1:]
			}
			g.Deck = cards
			g.B[0] = d
			g.B[1] = fit(v.OwnPublic, pool(v.D, opp))
			if v.OwnKnown {
				g.B[1] = point(a)
			}
			g.Public = [2]Dist{v.OwnPublic, fit(v.EnemyPublic, pool(v.D))}
			if v.EnemyKnown {
				g.Public[1] = point(opp)
			}
			visit(g, w)
		})
	}
}

func exactPlay(g Game, p, dr, use int, c Config, was bool, w float64, out *Outcome) {
	exactPlayBudget(g, p, dr, use, c, was, w, out, 0, nil)
}
func exactPlayBudget(g Game, p, dr, use int, c Config, was bool, w float64, out *Outcome, budget int, cache effectCache) {
	// Only Death introduces chance at card resolution. For all other cards, the
	// old effect selection policy is deterministic, based on the actor's observation.
	if use == 5 && !g.Guard[1-p] && len(g.Deck) > 0 {
		for pick := 0; pick < 2; pick++ {
			z := clone(g)
			playWithEffectsCached(&z, p, dr, use, c, nil, was, pick, budget, cache)
			exactContinue(z, 1-p, c, w*.5, out)
		}
	} else {
		playWithEffectsCached(&g, p, dr, use, c, nil, was, 0, budget, cache)
		exactContinue(g, 1-p, c, w, out)
	}
}
func exactContinue(g Game, p int, c Config, w float64, out *Outcome) {
	checkDeadline()
	countDeepWork()
	if !g.End && len(g.Deck) == 0 {
		finish(&g)
	}
	if g.End {
		out.add(g.Winner, w)
		return
	}
	g.Guard[p] = false
	was := g.Sage[p]
	g.Sage[p] = false
	if was {
		g = clone(g)
		choices := []int{}
		for len(choices) < 3 && len(g.Deck) > 0 {
			choices = append(choices, draw(&g))
		}
		plan := 0
		budget := 0
		if deepFinalActive && len(g.Deck)+len(choices)-1 <= deepSearchLimit {
			budget = 1
		}
		dr := selectSageEffects(&g, p, choices, c, -1, budget, &plan)
		var q Counts
		for _, n := range g.Deck {
			q[n]++
		}
		// Sage reshuffles the remaining deck. Enumerate each possible new order.
		orders(q, len(g.Deck), w, func(deck []int, ww float64) {
			z := g
			z.Deck = deck
			v := makeView(&z, p, dr, Counts{})
			v.RootSage = true
			u := plan
			if u == 0 {
				u = continuationAction(v, c)
			}
			exactPlayBudget(z, p, dr, u, c, was, ww, out, continuationBudget(v), nil)
		})
	} else {
		dr := draw(&g)
		observeOwnDraw(&g, p, dr)
		v := makeView(&g, p, dr, Counts{})
		u := continuationAction(v, c)
		exactPlayBudget(g, p, dr, u, c, was, w, out, continuationBudget(v), nil)
	}
}
func exactOutcomes(v View, c Config) [2]Outcome {
	if v.Left < 0 || v.Left > 5 || total(v.Extra) != 0 {
		panic("endgame: requires 0-5 cards and finalized draw")
	}
	var out [2]Outcome
	cache := make(effectCache)
	exactWorlds(v, func(g Game, w float64) {
		for i, u := range v.Pair {
			if u == 10 {
				continue
			}
			exactPlayBudget(clone(g), 0, v.Pair[1], u, c, v.RootSage, w, &out[i], finalRootBudget(v, effectSamples), cache)
		}
	})
	return out
}
func exactChoice(v View, c Config) int { return exactChoiceRecord(v, c, true) }
func exactChoiceRecord(v View, c Config, record bool) int {
	if forced, _ := safetyChoice(v, c); forced != 0 {
		return forced
	}
	a, b := v.Pair[0], v.Pair[1]
	if a == 10 {
		return b
	}
	if b == 10 || a == b {
		return a
	}
	z := exactOutcomes(v, c)
	if record && auditEndgame != nil {
		auditEndgame(v, z)
	}
	if math.Abs(z[0].Mass()-1) > 1e-8 || math.Abs(z[1].Mass()-1) > 1e-8 {
		panic("endgame: missing probability mass")
	}
	if math.Abs(z[0].Score()-z[1].Score()) < 1e-10 {
		return policy(v, c)
	}
	if z[0].Score() > z[1].Score() {
		return a
	}
	return b
}

func compareEndgame(games int, seed int64, roll int, out string) {
	old := endgameMode
	defer func() { endgameMode = old }()
	z := Result{Config: standard}
	start := time.Now()
	for i := 0; i < games; i++ {
		side := i % 2
		r := rand.New(rand.NewSource(seed + int64(i/2)*7919))
		g := newGame(r)
		for p := 0; !g.End; p = 1 - p {
			endgameMode = "sample"
			n := roll
			if p == side {
				endgameMode = "exact"
				n = 0
			}
			turn(&g, p, standard, r, n)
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
	data := struct {
		Seed                  int64
		Games, SampleRollouts int
		Seconds               float64
		Result                Result
	}{seed, games, roll, time.Since(start).Seconds(), z}
	b, _ := json.MarshalIndent(data, "", "  ")
	if err := os.WriteFile(out, b, 0644); err != nil {
		panic(err)
	}
	fmt.Printf("exact vs sampled: %dW %dL %dD score %.2f%% (%.2fs)\n", z.Wins, z.Losses, z.Draws, z.Score*100, data.Seconds)
}
