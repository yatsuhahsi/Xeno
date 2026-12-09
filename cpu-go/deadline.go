package main

import "time"

// Single-threaded simulator. The clock is shared across draw/Sage, action and
// effect choices in one live turn. Simulated turns never reset it.
var turnLimit = 10 * time.Second
var thinkingAfter = 3 * time.Second
var turnClock *decisionClock
var pureDepth int
var onThinking func(bool)
var onTurnTiming func(TurnTiming)
var decisionNow = time.Now

type decisionClock struct {
	start             time.Time
	limit             time.Duration
	thinking, expired bool
	fallbacks         int
}
type TurnTiming struct {
	Milliseconds       float64
	Thinking, TimedOut bool
	Fallbacks          int
}
type searchDeadline struct{}

func beginDecisionTurn() func() {
	if turnClock != nil || turnLimit <= 0 {
		return func() {}
	}
	c := &decisionClock{start: decisionNow(), limit: turnLimit}
	turnClock = c
	return func() {
		elapsed := decisionNow().Sub(c.start)
		if c.thinking && onThinking != nil {
			onThinking(false)
		}
		turnClock = nil
		if onTurnTiming != nil {
			onTurnTiming(TurnTiming{float64(elapsed) / float64(time.Millisecond), c.thinking, c.expired, c.fallbacks})
		}
	}
}

// Reserve a small margin for applying the already selected legal action.
func checkDeadline() {
	c := turnClock
	if c == nil || pureDepth == 0 {
		return
	}
	elapsed := decisionNow().Sub(c.start)
	if !c.thinking && thinkingAfter > 0 && elapsed >= thinkingAfter {
		c.thinking = true
		if onThinking != nil {
			onThinking(true)
		}
	}
	margin := 50 * time.Millisecond
	if c.limit < 2*margin {
		margin = c.limit / 10
	}
	if elapsed >= c.limit-margin {
		c.expired = true
		panic(searchDeadline{})
	}
}

// Catch only at a live, pure decision boundary, never inside a simulated
// world. Failed evaluations cannot publish a partial score or mutate live state.
func trySearch(f func()) (ok bool) {
	if turnClock == nil || pureDepth > 0 {
		f()
		return true
	}
	pureDepth++
	defer func() {
		pureDepth--
		if x := recover(); x != nil {
			if _, yes := x.(searchDeadline); !yes {
				panic(x)
			}
			turnClock.fallbacks++
			ok = false
		}
	}()
	checkDeadline()
	f()
	return true
}

// Safety-aware fallback across every observed Sage draw, including when
// the deadline expires before the first complete numerical comparison.
func safeSageFallback(g *Game, p int, choices []int, c Config, fallback int) (int, int) {
	ix, use, tier, best := fallback, 0, -1, -1e99
	for i, n := range choices {
		var extra Counts
		for j, x := range choices {
			if i != j {
				extra[x]++
			}
		}
		v := makeView(g, p, n, extra)
		v.Left += len(choices) - 1
		v.RootSage = true
		for _, u := range v.Pair {
			if !sagePlanAllowed(v, c, u) {
				continue
			}
			t := sageProofTier(v, u, c)
			s := score(u, v.Pair[0]+v.Pair[1]-u, v, c)
			if t > tier || t == tier && (s > best || s == best && i == fallback) {
				ix, use, tier, best = i, u, t, s
			}
		}
	}
	return ix, use
}
