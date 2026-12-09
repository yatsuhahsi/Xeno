package main

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"sort"
	"time"
)

// All fields here come from the decision's information set, never the real hidden hand.
type AuditRow struct {
	Game, Turn    int
	View          View
	Basic, Chosen int
	Proof         [2]int
	Heuristic     [2]float64
	Threat        [2]Threat
	Forecast      *[2]Forecast `json:",omitempty"`
	StandardError float64      `json:",omitempty"`
	Endgame       *[2]Outcome  `json:",omitempty"`
	Timing        *TurnTiming  `json:",omitempty"`
	Reason        string
	Flags         []string
	Notes         []string `json:",omitempty"`
}

var auditDecision func(View, Config, int)
var auditForecast func(View, [2]Forecast, float64)
var auditEndgame func(View, [2]Outcome)

func auditRow(v View, c Config, chosen int) AuditRow {
	a, b := v.Pair[0], v.Pair[1]
	z := AuditRow{View: v, Basic: policy(v, c), Chosen: chosen, Proof: [2]int{proofMask(v, a, b, c), proofMask(v, b, a, c)}, Heuristic: [2]float64{score(a, b, v, c), score(b, a, v, c)}}
	forced, why := safetyChoice(v, c)
	z.Reason = why
	if why == "" {
		if z.Basic != chosen {
			z.Reason = "search_or_sage_override"
		} else {
			z.Reason = "baseline_or_search_agreement"
		}
	}
	if forced != 0 && forced != chosen {
		z.Flags = append(z.Flags, "proof_violation")
	}
	if a == b || a == 10 || b == 10 || v.Left == 0 {
		return z
	}
	z.Threat = [2]Threat{nextThreat(a, b, v, c), nextThreat(b, a, v, c)}
	i := 0
	if chosen == b {
		i = 1
	}
	k := v.Pair[1-i]
	chosenRisk, alternativeRisk := z.Threat[i].Total(), z.Threat[1-i].Total()
	if chosenRisk >= .30 && chosenRisk-alternativeRisk >= .20 && why == "" {
		z.Flags = append(z.Flags, "risk_gap_review")
	}
	// A blocked exchange is an opportunity, not an obligation. Preserve
	// the note even when keeping 8 demonstrably reduces estimated danger.
	if v.Left >= 6 && v.EnemyGuard && k == 8 && chosen != 8 && v.D[2] < 2 {
		if alternativeRisk-chosenRisk >= .10 {
			z.Notes = append(z.Notes, "guarded_eight_retained_lower_risk")
		} else {
			z.Flags = append(z.Flags, "guarded_eight_review")
		}
	}
	if v.Left >= 6 && !v.EnemyGuard && chosen == 2 {
		_, h := bestGuess(belief(v), v.Reserve)
		if h < c.Hit {
			z.Notes = append(z.Notes, "soldier_below_configured_hit")
			if (k == 3 || k == 4 || k == 7) && alternativeRisk-chosenRisk <= .10 && !(v.OwnKnown && a == 2) {
				z.Flags = append(z.Flags, "blind_soldier_review")
			}
		}
	}
	if v.Face && v.D[6] == 0 && !v.EnemyGuard && chosen == 6 && v.EnemyKnown && belief(v)[2] > .999 && k != 10 {
		if chosenRisk >= .85 && alternativeRisk >= .85 && chosenRisk-alternativeRisk < .10 {
			z.Notes = append(z.Notes, "face_both_actions_high_risk")
		} else {
			z.Flags = append(z.Flags, "face_known_soldier_review")
		}
	}
	// Using Death against a low rank is not itself a mistake. Only the
	// generic risk/proof checks apply to that choice.

	return z
}
func runAudit(games int, seed int64, roll int, path string) {
	f, e := os.Create(path)
	if e != nil {
		panic(e)
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	start := time.Now()
	counts := map[string]int{}
	reasons := map[string]int{}
	notes := map[string]int{}
	rows := 0
	gameNo, turnNo := 0, 0
	var forecastResult *[2]Forecast
	var endgameResult *[2]Outcome
	var se float64
	var times []float64
	var pending *AuditRow
	var thinking, timedOut, overLimit, fallbacks int
	var oldTiming = onTurnTiming
	defer func() { onTurnTiming = oldTiming }()
	onTurnTiming = func(t TurnTiming) {
		times = append(times, t.Milliseconds)
		if t.Thinking {
			thinking++
		}
		if t.TimedOut {
			timedOut++
		}
		if t.Milliseconds > float64(turnLimit)/float64(time.Millisecond) {
			overLimit++
		}
		fallbacks += t.Fallbacks
		if pending != nil {
			pending.Timing = &t
			if e := enc.Encode(pending); e != nil {
				panic(e)
			}
			pending = nil
		}
	}
	var fv, ev View
	auditForecast = func(v View, f [2]Forecast, s float64) { forecastResult = &f; se = s; fv = v }
	auditEndgame = func(v View, o [2]Outcome) { endgameResult = &o; ev = v }
	auditDecision = func(v View, c Config, u int) {
		z := auditRow(v, c, u)
		z.Game = gameNo
		z.Turn = turnNo
		turnNo++
		rows++
		reasons[z.Reason]++
		if forecastResult != nil && fv == v {
			z.Forecast = forecastResult
			z.StandardError = se
		}
		if endgameResult != nil && ev == v {
			z.Endgame = endgameResult
		}
		forecastResult = nil
		endgameResult = nil
		for _, flag := range z.Flags {
			counts[flag]++
		}
		for _, note := range z.Notes {
			notes[note]++
		}
		if turnClock != nil {
			pending = &z
		} else if e := enc.Encode(z); e != nil {
			panic(e)
		}
	}
	defer func() { auditDecision = nil; auditForecast = nil; auditEndgame = nil }()
	for i := 0; i < games; i++ {
		gameNo = i
		turnNo = 0
		r := rand.New(rand.NewSource(seed + int64(i)))
		g := newGame(r)
		for p := 0; !g.End; p = 1 - p {
			turn(&g, p, standard, r, roll)
		}
	}
	sort.Float64s(times)
	quantile := func(p float64) float64 {
		if len(times) == 0 {
			return 0
		}
		return times[int(float64(len(times)-1)*p)]
	}
	summary := struct {
		Games, Rows                                                        int
		Seed                                                               int64
		Seconds                                                            float64
		Reasons, Flags, Notes                                              map[string]int
		Lookahead, Effects, Depth                                          int
		Endgame                                                            string
		TimedTurns, ThinkingTurns, TimeoutTurns, OverLimitTurns, Fallbacks int
		MedianMS, P95MS, MaxMS                                             float64
	}{games, rows, seed, time.Since(start).Seconds(), reasons, counts, notes, lookaheadSamples, effectSamples, forecastEnemyDepth, endgameMode, len(times), thinking, timedOut, overLimit, fallbacks, quantile(.5), quantile(.95), quantile(1)}
	b, _ := json.MarshalIndent(summary, "", "  ")
	if e := os.WriteFile(path+".summary.json", b, 0644); e != nil {
		panic(e)
	}
	fmt.Println(string(b))
}
