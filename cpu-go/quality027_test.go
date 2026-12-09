package main

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"strconv"
	"testing"
)

// Paired deal, swapped assignment. Inference mode switches globally per turn.
func TestQuality027(t *testing.T) {
	s := os.Getenv("QUALITY_027")
	if s == "" {
		t.Skip()
	}
	seed, e := strconv.ParseInt(s, 10, 64)
	if e != nil {
		t.Fatal(e)
	}
	lookaheadSamples, effectSamples, integratedEffects = 24, 24, true
	endgameMode = "exact"
	f, e := os.Create(fmt.Sprintf("results/q027_%d.csv", seed))
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	w := csv.NewWriter(f)
	defer w.Flush()
	w.Write([]string{"seed", "game", "new_side", "player", "left_after_draw", "pair", "chosen", "ms", "thinking", "timeout", "flags", "model", "prediction", "winner", "view", "actual_before", "actual_after", "alternatives"})
	w.Flush()
	for game := 0; game < 1; game++ {
		r := rand.New(rand.NewSource(seed))
		g := newGame(r)
		rows := [][]string{}
		side := game
		for p := 0; !g.End; p = 1 - p {
			inferenceMode = 26
			var ev, fv, v View
			var z [2]Outcome
			var ff [2]Forecast
			eg, fg := false, false
			var u int
			var timing TurnTiming
			auditEndgame = func(x View, o [2]Outcome) { ev = x; z = o; eg = true }
			auditForecast = func(x View, o [2]Forecast, _ float64) { fv = x; ff = o; fg = true }
			auditDecision = func(x View, _ Config, a int) { v = x; u = a }
			onTurnTiming = func(x TurnTiming) { timing = x }
			before := clone(g)
			turn(&g, p, standard, r, 0)
			if u == 0 || u == 10 || (u != v.Pair[0] && u != v.Pair[1]) {
				t.Fatal("illegal action", v, u)
			}
			row := auditRow(v, standard, u)
			for _, flag := range row.Flags {
				if flag == "proof_violation" {
					t.Fatal(flag, v)
				}
			}
			d := g.D
			for _, n := range g.H {
				if n > 0 {
					d[n]++
				}
			}
			if g.Reserve > 0 {
				d[g.Reserve]++
			}
			for _, n := range g.Deck {
				d[n]++
			}
			if d != full {
				t.Fatal("conservation", d)
			}
			model, pred := "", ""
			j := 0
			if u == v.Pair[1] {
				j = 1
			}
			if eg && ev == v && closeFloat(z[j].Mass(), 1) {
				model = "exact"
				pred = fmt.Sprint(z[j].Score())
			} else if fg && fv == v {
				model = "forecast"
				pred = fmt.Sprint(ff[j].Score())
			}
			vb, _ := json.Marshal(v)
			bb, _ := json.Marshal(before)
			ab, _ := json.Marshal(g)
			alt := ""
			if model == "exact" {
				q, _ := json.Marshal(z)
				alt = string(q)
			} else if model == "forecast" {
				q, _ := json.Marshal(ff)
				alt = string(q)
			}
			rows = append(rows, []string{s, fmt.Sprint(game), fmt.Sprint(side), fmt.Sprint(p), fmt.Sprint(v.Left), fmt.Sprint(v.Pair), fmt.Sprint(u), fmt.Sprint(timing.Milliseconds), fmt.Sprint(timing.Thinking), fmt.Sprint(timing.TimedOut), fmt.Sprint(row.Flags), model, pred, "", string(vb), string(bb), string(ab), alt})
			t.Logf("game=%d p=%d left=%d ms=%.0f", game, p, v.Left, timing.Milliseconds)
		}
		for _, row := range rows {
			row[13] = fmt.Sprint(g.Winner)
			w.Write(row)
		}
		w.Flush()
		if w.Error() != nil {
			t.Fatal(w.Error())
		}
		t.Logf("completed game=%d winner=%d", game, g.Winner)
	}
}
