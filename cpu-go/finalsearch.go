package main

// Bounded backward search for the last <=3 cards after a draw. The simulator
// is single-threaded; the scoped flag only changes the continuation of exact
// searches. Each new decision enumerates its OWN observation, not the hidden
// state of the outer trial. Every continuation consumes at least one deck card.
var deepFinalEnabled = true
var deepFinalActive bool

// Sage cutoff is measured AFTER drawing one card; 4 means five before Sage.
var deepSageLimit = 4

const deepContinuationLimit = 3

var deepSearchLimit = deepContinuationLimit
var deepWork, deepWorkLimit int
var lastDeepLimit int
var lastDeepFallback bool

const deepNodeCap = 60000

type deepWorkExceeded struct{}

func countDeepWork() {
	if deepFinalActive && deepWorkLimit > 0 {
		deepWork++
		if deepWork > deepWorkLimit {
			panic(deepWorkExceeded{})
		}
	}
}

// Search aborts only pure evaluation, never a live game mutation.
func boundedDeep(limit, cap int, f func()) (ok bool) {
	oldLimit, oldWork, oldCap := deepSearchLimit, deepWork, deepWorkLimit
	deepSearchLimit, deepWork, deepWorkLimit = limit, 0, cap
	defer func() {
		deepSearchLimit, deepWork, deepWorkLimit = oldLimit, oldWork, oldCap
		if x := recover(); x != nil {
			if _, isCap := x.(deepWorkExceeded); !isCap {
				panic(x)
			}
			ok = false
		}
	}()
	withDeepFinal(f)
	return true
}

type deepActionKey struct {
	V View
	C Config
}

var deepActions map[deepActionKey]int
var deepEffects effectCache

func useDeepSage(left int) bool {
	return deepFinalEnabled && endgameMode == "exact" && left <= deepSageLimit
}

func withDeepFinal(f func()) {
	old := deepFinalActive
	deepFinalActive = true
	if !old {
		deepActions = make(map[deepActionKey]int)
		deepEffects = make(effectCache)
	}
	defer func() {
		deepFinalActive = old
		if !old {
			deepActions = nil
			deepEffects = nil
		}
	}()
	f()
}
func finalRootBudget(v View, budget int) int {
	if deepFinalActive && v.Left <= 5 {
		return 1
	} // exact, not one sample
	return rootBudget(budget)
}
func continuationBudget(v View) int {
	if deepFinalActive && v.Left <= deepSearchLimit {
		return 1
	}
	return 0
}
func continuationAction(v View, c Config) int {
	if deepFinalActive && v.Left <= deepSearchLimit {
		key := deepActionKey{v, c}
		if x, ok := deepActions[key]; ok {
			return x
		}
		x := exactChoiceRecord(v, c, false)
		if len(deepActions) < 50000 {
			deepActions[key] = x
		}
		return x
	}
	return policyWith(v, c, false)
}
func deepChoice(v View, c Config) (u int) {
	lastDeepFallback = false
	for _, lim := range deepLimits(v.Left) {
		if boundedDeep(lim, deepNodeCap, func() { u = exactChoiceRecord(v, c, true) }) {
			lastDeepLimit = lim
			return
		}
		lastDeepFallback = true
	}
	lastDeepLimit = 0
	u = exactChoiceRecord(v, c, true)
	return
}
func deepSage(g *Game, p int, choices []int, c Config, fallback int) (ix, use int) {
	lastDeepFallback = false
	for _, lim := range deepLimits(len(g.Deck) + len(choices) - 1) {
		if boundedDeep(lim, deepNodeCap, func() { ix, use = bestSage(g, p, choices, c, 1, fallback) }) {
			lastDeepLimit = lim
			return
		}
		lastDeepFallback = true
	}
	lastDeepLimit = 0
	ix, use = bestSage(g, p, choices, c, 1, fallback)
	return
}

// The first subsequent ordinary turn has at most left-1 cards.
func deepLimits(left int) []int {
	if left <= 3 {
		return []int{2}
	}
	return []int{3, 2}
}

// Live root only: retain a complete shallow comparison before attempting the
// deeper search. An interrupted deeper comparison must not erase that plan.
// Each stage has its own pure deadline boundary but shares the turn clock.
func stagedDeepChoice(v View, c Config, fallback int) int {
	u := fallback
	lastDeepLimit = 0
	lastDeepFallback = false
	if !trySearch(func() { u = exactChoice(v, c) }) {
		lastDeepFallback = true
		return u
	}
	if !trySearch(func() { u = deepChoice(v, c) }) {
		lastDeepLimit = 0
		lastDeepFallback = true
	}
	return u
}
func stagedDeepSage(g *Game, p int, choices []int, c Config, fallback, ix, use int) (int, int) {
	lastDeepLimit = 0
	lastDeepFallback = false
	if !trySearch(func() { ix, use = bestSage(g, p, choices, c, 1, fallback) }) {
		lastDeepFallback = true
		return ix, use
	}
	if !trySearch(func() { ix, use = deepSage(g, p, choices, c, fallback) }) {
		lastDeepLimit = 0
		lastDeepFallback = true
	}
	return ix, use
}
