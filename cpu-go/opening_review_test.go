package main

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"testing"
)

type reviewCase struct {
	Scenario string
	A, B     int
	Seed     int64
	Turn     int
	V        View
	History  string
}
type reviewResult struct {
	Case             reviewCase
	Basic, Chosen    int
	Proof            string
	Heuristic, Risks [2]float64
	Forecast         [2]Forecast
	SE               float64
	Flags            []string
}

var reviewNames = []string{"先攻初手", "後攻初手", "相手守護中", "相手手札確定", "自分手札確定", "6対決可能"}

func reviewKey(s string, a, b int) string { return fmt.Sprintf("%s/%d/%d", s, a, b) }
func TestOpeningReview(t *testing.T) {
	if os.Getenv("XENO_OPENING_REVIEW") != "1" {
		t.Skip("opt-in audit")
	}
	lookaheadSamples = 24
	effectSamples = 24
	integratedEffects = true
	forecastEnemyDepth = 2
	endgameMode = "exact"
	cases := map[string]reviewCase{}
	for seed := int64(810000); seed < 830000 && len(cases) < 216; seed++ {
		r := rand.New(rand.NewSource(seed))
		g := newGame(r)
		history := ""
		for ti := 0; !g.End && len(g.Deck) > 0; ti++ {
			p := ti % 2
			dr, was := drawForTurn(&g, p, standard, r, 0)
			v := makeView(&g, p, dr, Counts{})
			v.RootSage = was
			a, b := v.Pair[0], v.Pair[1]
			if a > b {
				a, b = b, a
			}
			if a != b && b < 10 && v.Left >= 6 && !was {
				names := []string{}
				if ti == 0 {
					names = append(names, reviewNames[0])
				}
				if ti == 1 {
					names = append(names, reviewNames[1])
				}
				if v.EnemyGuard && !v.OwnKnown && !v.EnemyKnown && v.D[6] == 0 {
					names = append(names, reviewNames[2])
				}
				if v.EnemyKnown && !v.OwnKnown && !v.EnemyGuard && v.D[6] == 0 {
					names = append(names, reviewNames[3])
				}
				if v.OwnKnown && !v.EnemyKnown && !v.EnemyGuard && v.D[6] == 0 {
					names = append(names, reviewNames[4])
				}
				if v.D[6] == 1 && !v.OwnKnown && !v.EnemyKnown && !v.EnemyGuard {
					names = append(names, reviewNames[5])
				}
				for _, s := range names {
					k := reviewKey(s, a, b)
					if _, ok := cases[k]; !ok {
						cases[k] = reviewCase{s, a, b, seed, ti, v, history}
					}
				}
			}
			u := policy(v, standard)
			if a != b && b != 10 && r.Float64() < .30 {
				if u == a {
					u = b
				} else {
					u = a
				}
			}
			play(&g, p, dr, u, standard, r, was)
			history += fmt.Sprintf("P%d:%d ", p, u)
			if !g.End && len(g.Deck) == 0 {
				finish(&g)
			}
		}
	}
	var ordered []reviewCase
	for _, s := range reviewNames {
		n := 0
		for a := 1; a <= 8; a++ {
			for b := a + 1; b <= 9; b++ {
				if z, ok := cases[reviewKey(s, a, b)]; ok {
					ordered = append(ordered, z)
					n++
				}
			}
		}
		fmt.Printf("%s: %d\n", s, n)
	}
	// Capture the actual forecastChoice callback, using the real v0.11 function.
	// Sequential to avoid races in the audit hook.
	var results []reviewResult
	for i, z := range ordered {
		v := z.V
		a, b := v.Pair[0], v.Pair[1]
		var f [2]Forecast
		var se float64
		auditForecast = func(_ View, ff [2]Forecast, s float64) { f = ff; se = s }
		u := forecastChoice(v, standard, 24)
		auditForecast = nil
		_, why := safetyChoice(v, standard)
		row := auditRow(v, standard, u)
		results = append(results, reviewResult{z, policy(v, standard), u, why, [2]float64{score(a, b, v, standard), score(b, a, v, standard)}, [2]float64{nextThreat(a, b, v, standard).Total(), nextThreat(b, a, v, standard).Total()}, f, se, row.Flags})
		if (i+1)%12 == 0 {
			fmt.Printf("completed %d/%d\n", i+1, len(ordered))
		}
		data, _ := json.MarshalIndent(results, "", "  ")
		if err := os.WriteFile("opening_review.json", data, 0644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestOpeningReviewFocused(t *testing.T) {
	if os.Getenv("XENO_OPENING_REVIEW_FOCUSED") != "1" {
		t.Skip("opt-in audit")
	}
	lookaheadSamples = 24
	effectSamples = 24
	integratedEffects = true
	forecastEnemyDepth = 2
	endgameMode = "exact"
	data, e := os.ReadFile("opening_review.json")
	if e != nil {
		t.Fatal(e)
	}
	var rows []reviewResult
	if e = json.Unmarshal(data, &rows); e != nil {
		t.Fatal(e)
	}
	var focused []reviewResult
	for _, z := range rows {
		c := z.Case
		k := reviewKey(c.Scenario, c.A, c.B)
		switch k {
		case "先攻初手/1/3", "先攻初手/2/6", "先攻初手/3/7", "先攻初手/4/9", "先攻初手/6/8", "先攻初手/6/9", "相手守護中/7/8":
		default:
			continue
		}
		v := c.V
		z.Forecast, z.SE = forecast(v, standard, 192)
		z.Chosen = forecastChoice(v, standard, 192)
		focused = append(focused, z)
		fmt.Printf("%s %v -> %d (%0.3f, %0.3f), SE %.3f\n", k, v.Pair, z.Chosen, z.Forecast[0].Score(), z.Forecast[1].Score(), z.SE)
	}
	data, e = json.MarshalIndent(focused, "", "  ")
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile("opening_review_focused.json", data, 0644); e != nil {
		t.Fatal(e)
	}
}
