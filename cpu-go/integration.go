package main

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"time"
)

// Root-only integration. Nested searches intentionally use the lightweight
// continuation policy, so a decision cannot recursively call itself.
var integratedEffects bool

type effectKey struct {
	View                     EffectView
	Effect, Budget, Fallback int
	Config                   Config
}
type effectCache map[effectKey]int

func (cache effectCache) choose(v EffectView, e int, c Config, budget, fallback int) int {
	key := effectKey{v, e, budget, fallback, c}
	if deepFinalActive && deepEffects != nil {
		cache = deepEffects
	}
	if x, ok := cache[key]; ok {
		return x
	}
	x := fallback
	if e == 2 {
		if f := effectProofGuess(v); f != 0 {
			return f
		}
	} else {
		if f := safeDrop(v, e); f != 0 {
			return f
		}
	}
	if !trySearch(func() {
		if e == 2 {
			x = bestEffectGuess(v, c, budget, fallback)
		} else {
			x = bestDrop(v, e, c, budget, fallback)
		}
	}) {
		return x
	}
	if cache != nil && len(cache) < 50000 {
		cache[key] = x
	}
	return x
}
func rootBudget(budget int) int {
	if integratedEffects {
		return budget
	}
	return 0
}

func compareIntegrated(games int, seed int64, budget int, out string) {
	old, oldEffects := integratedEffects, effectSamples
	defer func() { integratedEffects = old; effectSamples = oldEffects }()
	effectSamples = budget
	start := time.Now()
	z := Result{Config: standard}
	for i := 0; i < games; i++ {
		side := i % 2
		r := rand.New(rand.NewSource(seed + int64(i/2)*7919))
		g := newGame(r)
		for p := 0; !g.End; p = 1 - p {
			integratedEffects = p == side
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
	fmt.Printf("integrated vs separate: %dW %dL %dD score %.2f%% (%.2fs)\n", z.Wins, z.Losses, z.Draws, z.Score*100, data.Seconds)
}
