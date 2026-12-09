package main

import (
	"encoding/json"
	"math/rand"
	"os"
	"testing"
	"time"
)

func TestSharedDeadline(t *testing.T) {
	oldNow, oldLimit, oldAfter, oldThinking, oldTiming := decisionNow, turnLimit, thinkingAfter, onThinking, onTurnTiming
	defer func() {
		decisionNow, turnLimit, thinkingAfter, onThinking, onTurnTiming = oldNow, oldLimit, oldAfter, oldThinking, oldTiming
	}()
	now := time.Unix(0, 0)
	decisionNow = func() time.Time { return now }
	turnLimit = 10 * time.Second
	thinkingAfter = 3 * time.Second
	var events []bool
	var timing TurnTiming
	onThinking = func(x bool) { events = append(events, x) }
	onTurnTiming = func(x TurnTiming) { timing = x }
	end := beginDecisionTurn()
	v := 4
	if !trySearch(func() { now = now.Add(4 * time.Second); checkDeadline(); v = 7 }) {
		t.Fatal("first search")
	}
	if trySearch(func() { now = now.Add(6 * time.Second); checkDeadline(); v = 9 }) {
		t.Fatal("should abort")
	}
	if v != 7 || pureDepth != 0 {
		t.Fatal(v, pureDepth)
	}
	end()
	if len(events) != 2 || !events[0] || events[1] || !timing.TimedOut || timing.Fallbacks != 1 || timing.Milliseconds != 10000 || turnClock != nil {
		t.Fatal(events, timing)
	}
}
func TestDeadlineSageProof(t *testing.T) {
	oldNow, oldLimit := decisionNow, turnLimit
	defer func() { decisionNow, turnLimit = oldNow, oldLimit }()
	now := time.Unix(0, 0)
	decisionNow = func() time.Time { return now }
	turnLimit = time.Second
	end := beginDecisionTurn()
	defer end()
	now = now.Add(time.Second)
	seen := []int{6, 10}
	g := finalSageFixture(7, 5, 1, seen, true)
	plan := 0
	dr := selectSageEffects(&g, 0, seen, standard, 0, 24, &plan)
	if dr != 6 || plan != 6 {
		t.Fatal(dr, plan)
	}
	if len(g.Deck) != 1 || g.Deck[0] != 10 {
		t.Fatal(g.Deck)
	}
}
func TestDeadlineConservation(t *testing.T) {
	oldL, oldE, oldI, oldLimit, oldTiming := lookaheadSamples, effectSamples, integratedEffects, turnLimit, onTurnTiming
	defer func() {
		lookaheadSamples, effectSamples, integratedEffects, turnLimit, onTurnTiming = oldL, oldE, oldI, oldLimit, oldTiming
	}()
	lookaheadSamples, effectSamples, integratedEffects, turnLimit = 24, 24, true, time.Millisecond
	timeouts, n := 0, 0
	onTurnTiming = func(x TurnTiming) {
		n++
		if x.TimedOut {
			timeouts++
		}
	}
	for i := int64(0); i < 100; i++ {
		r := rand.New(rand.NewSource(19000 + i))
		g := newGame(r)
		for p := 0; !g.End; p = 1 - p {
			turn(&g, p, standard, r, 0)
			d := g.D
			for _, x := range g.H {
				if x > 0 {
					d[x]++
				}
			}
			for _, x := range g.Deck {
				d[x]++
			}
			if g.Reserve > 0 {
				d[g.Reserve]++
			}
			if d != full {
				t.Fatal(i, d)
			}
			if turnClock != nil || pureDepth != 0 || deepFinalActive {
				t.Fatal("state leak")
			}
		}
	}
	t.Logf("turns=%d timeouts=%d", n, timeouts)
	if timeouts == 0 {
		t.Fatal("no deadline exercised")
	}
}

func TestSageHighRiskReview(t *testing.T) {
	data, e := os.ReadFile("sage_risk_fixtures.json")
	if e != nil {
		t.Fatal(e)
	}
	var vs []View
	if e = json.Unmarshal(data, &vs); e != nil {
		t.Fatal(e)
	}
	for _, v := range vs {
		if sagePriority(v, standard) != 0 {
			t.Fatal("Sage priority prevents comparison", v.Pair)
		}
		if policy(v, standard) != v.Pair[0] {
			t.Fatal("fallback ignores large risk gap", v.Pair)
		}
	}
}
