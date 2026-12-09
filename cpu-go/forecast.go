package main

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
	"math"
	"math/rand"
	"os"
	"time"
)

// Zero is the old policy. CLI enables a configurable budget. Simulated turns
// never call this root search again, preventing recursive inference/search.
var lookaheadSamples int

// Number of enemy turns with detailed policy; later turns use baseline.
var forecastEnemyDepth = 2

type Forecast struct {
	Samples                                                                                  int
	Wins, Draws, Losses                                                                      int
	LossAtRoot, LossFirstEnemy, LossOwnNext, LossSecondEnemy                                 int
	AliveAfterFirst, AliveAfterSecond, KnownAfterOwnNext, KnownAtSecond, ChangedAfterOwnNext int
	RebirthBeforeSecond                                                                      int
	EnemyTurns, OwnTurns                                                                     int
	LossLaterDetailed, DetailedSteps                                                         int
}

func (f Forecast) Score() float64 {
	return (float64(f.Wins) + .5*float64(f.Draws)) / float64(f.Samples)
}

// Root seed depends on the information set only, not the actual deck or RNG.
func forecastSeed(v View) int64 { h := fnv.New64a(); fmt.Fprintf(h, "%#v", v); return int64(h.Sum64()) }

func immediateWin(v View, use, keep int, c Config) bool { return proofMask(v, use, keep, c) == maskWin }

// For the near horizon, use the detailed one-turn risk model, including the
// hypothetical opponent's own beliefs. Opponent actions remain uncertain.
func forecastTurn(g *Game, p int, c Config, r *rand.Rand) {
	if len(g.Deck) == 0 {
		finish(g)
		return
	}
	dr, was := drawForTurn(g, p, c, r, 0)
	v := makeView(g, p, dr, Counts{})
	v.RootSage = was
	a, b := v.Pair[0], v.Pair[1]
	use := policy(v, c)
	if forced, _ := safetyChoice(v, c); p == 1 && forced == 0 && a != b && a != 10 && b != 10 {
		sa, sb := score(a, b, v, c), score(b, a, v, c)
		prob := .5 + (c.Rational-.5)*clamp((sa-sb)/.12, -1, 1)
		if r.Float64() < prob {
			use = a
		} else {
			use = b
		}
	}
	play(g, p, dr, use, c, r, was)
	if !g.End && len(g.Deck) == 0 {
		finish(g)
	}
}

func forecastTrial(v View, use int, c Config, seed int64, f *Forecast) float64 {
	return forecastTrialCached(v, use, c, seed, f, nil)
}
func forecastTrialCached(v View, use int, c Config, seed int64, f *Forecast, cache effectCache) float64 {
	r := rand.New(rand.NewSource(seed))
	g := world(v, r)
	f.Samples++
	reserve := g.Reserve
	playWithEffectsCached(&g, 0, v.Pair[1], use, c, r, v.RootSage, -1, rootBudget(effectSamples), cache)
	if !g.End && len(g.Deck) == 0 {
		finish(&g)
	}
	if g.End && g.Winner == 1 {
		f.LossAtRoot++
	}
	kept := g.H[0]
	for step := 0; step < 2*forecastEnemyDepth-1; step++ {
		p := 1 - step%2
		if g.End {
			break
		}
		if p == 1 {
			f.EnemyTurns++
		} else {
			f.OwnTurns++
		}
		forecastTurn(&g, p, c, r)
		f.DetailedSteps++
		if g.End && g.Winner == 1 {
			switch step {
			case 0:
				f.LossFirstEnemy++
			case 1:
				f.LossOwnNext++
			case 2:
				f.LossSecondEnemy++
			default:
				f.LossLaterDetailed++
			}
		}
		if step == 0 && !g.End {
			f.AliveAfterFirst++
		}
		if step == 1 && !g.End {
			if g.Known[0] {
				f.KnownAfterOwnNext++
			}
			if g.H[0] != kept {
				f.ChangedAfterOwnNext++
			}
		}
		if step == 2 && !g.End {
			f.AliveAfterSecond++
			if g.Known[0] {
				f.KnownAtSecond++
			}
		}
	}
	if reserve > 0 && g.Reserve == 0 {
		f.RebirthBeforeSecond++
	}
	// Beyond the configured enemy turns, use the lightweight baseline to the actual
	// end of the simulated game, not an uncalibrated additive 'win probability'.
	// The detailed horizon always ends on an enemy turn. If terminal, skip.
	for p := 0; !g.End; p = 1 - p {
		turn(&g, p, c, r, -1)
	}
	switch g.Winner {
	case 0:
		f.Wins++
		return 1
	case -1:
		f.Draws++
		return .5
	default:
		f.Losses++
		return 0
	}
}

func forecast(v View, c Config, n int) ([2]Forecast, float64) {
	if v.Left <= 5 || total(v.Extra) != 0 || n < 1 || v.Pair[0] == v.Pair[1] || v.Pair[0] == 10 || v.Pair[1] == 10 {
		panic("forecast requires early/midgame with two distinct legal choices and finalized draw")
	}
	var f [2]Forecast
	r := rand.New(rand.NewSource(forecastSeed(v)))
	sum, sq := 0., 0.
	cache := make(effectCache)
	for i := 0; i < n; i++ {
		checkDeadline()
		seed := r.Int63()
		a := forecastTrialCached(v, v.Pair[0], c, seed, &f[0], cache)
		b := forecastTrialCached(v, v.Pair[1], c, seed, &f[1], cache)
		d := a - b
		sum += d
		sq += d * d
	}
	se := 1.
	if n > 1 {
		se = math.Sqrt(max(0, (sq-sum*sum/float64(n))/float64(n-1)) / float64(n))
	}
	return f, se
}
func forecastChoice(v View, c Config, n int) int {
	a, b := v.Pair[0], v.Pair[1]
	base := policy(v, c)
	if forced, _ := safetyChoice(v, c); forced != 0 {
		return forced
	}
	if preferred := sagePriority(v, c); preferred != 0 {
		return preferred
	}
	var f [2]Forecast
	var se float64
	if !trySearch(func() { f, se = forecast(v, c, n) }) {
		return base
	}
	delta := f[0].Score() - f[1].Score()
	// Conservative provisional threshold: do not change a heuristic decision for
	// a small/noisy estimated difference. This is not a statistical guarantee.
	// If noisy samples would overturn the baseline, confirm on an expanded,
	// reproducible paired sample. Only the disputed case pays the extra cost.
	contradicts := (delta > 0 && base == b) || (delta < 0 && base == a)
	if contradicts && math.Abs(delta) > max(.04, se) && math.Abs(delta) <= max(.10, 2*se) && n < 96 {
		more := min(96, max(48, float64(n*2)))
		trySearch(func() { f, se = forecast(v, c, int(more)) })
		delta = f[0].Score() - f[1].Score()
	}
	if auditForecast != nil {
		auditForecast(v, f, se)
	}
	if math.Abs(delta) <= max(.04, 2*se) {
		return base
	}
	if delta > 0 {
		return a
	}
	return b
}

func compareForecast(games int, seed int64, n int, out string) {
	old := lookaheadSamples
	defer func() { lookaheadSamples = old }()
	start := time.Now()
	result := Result{Config: standard}
	for i := 0; i < games; i++ {
		side := i % 2
		r := rand.New(rand.NewSource(seed + int64(i/2)*7919))
		g := newGame(r)
		for p := 0; !g.End; p = 1 - p {
			lookaheadSamples = 0
			if p == side {
				lookaheadSamples = n
			}
			turn(&g, p, standard, r, 0)
		}
		if g.Winner == side {
			result.Wins++
		} else if g.Winner == -1 {
			result.Draws++
		} else {
			result.Losses++
		}
	}
	result.Score = (float64(result.Wins) + .5*float64(result.Draws)) / float64(games)
	data := struct {
		Seed           int64
		Games, Samples int
		Endgame        string
		Seconds        float64
		Result         Result
	}{seed, games, n, endgameMode, time.Since(start).Seconds(), result}
	b, _ := json.MarshalIndent(data, "", "  ")
	if err := os.WriteFile(out, b, 0644); err != nil {
		panic(err)
	}
	fmt.Printf("forecast vs baseline: %dW %dL %dD score %.2f%% (%.2fs)\n", result.Wins, result.Losses, result.Draws, result.Score*100, data.Seconds)
}
