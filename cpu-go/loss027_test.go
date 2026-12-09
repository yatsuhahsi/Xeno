package main

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"
)

func TestLossReview027(t *testing.T) {
	if os.Getenv("LOSS_027") == "" {
		t.Skip()
	}
	lookaheadSamples, effectSamples, integratedEffects = 24, 24, true
	endgameMode = "exact"
	inferenceMode = 26
	path := "results/loss_027.csv"
	if os.Getenv("LOSS_FOLLOWUP") != "" {
		path = "results/loss_followup_light_027.csv"
	}
	f, e := os.Create(path)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	w := csv.NewWriter(f)
	defer w.Flush()
	w.Write([]string{"seed", "left", "pair", "chosen", "n", "score_a", "score_b", "paired_se", "risk_a", "risk_b", "completed", "seconds"})
	for _, file := range []string{"results/q027_270101.csv", "results/q027_270102.csv"} {
		z, e := os.Open(file)
		if e != nil {
			t.Fatal(e)
		}
		rr, e := csv.NewReader(z).ReadAll()
		z.Close()
		if e != nil {
			t.Fatal(e)
		}
		for _, x := range rr[1:] {
			if !(x[0] == "270101" && x[4] == "7" && x[3] == "0" || x[0] == "270102" && x[3] == "1" && (x[4] == "8" || x[4] == "6")) {
				continue
			}
			var v View
			if e := json.Unmarshal([]byte(x[14]), &v); e != nil {
				t.Fatal(e)
			}
			if os.Getenv("LOSS_FOLLOWUP") != "" && x[4] != "6" {
				continue
			}
			ns := []int{24, 96}
			if os.Getenv("LOSS_FOLLOWUP") != "" {
				ns = []int{8}
				effectSamples = 8
			}
			for _, n := range ns {
				var f [2]Forecast
				var se float64
				st := time.Now()
				done := beginDecisionTurn()
				ok := trySearch(func() { f, se = forecast(v, standard, n) })
				done()
				w.Write([]string{x[0], x[4], x[5], x[6], fmt.Sprint(n), fmt.Sprint(f[0].Score()), fmt.Sprint(f[1].Score()), fmt.Sprint(se), fmt.Sprint(nextThreat(v.Pair[0], v.Pair[1], v, standard).Total()), fmt.Sprint(nextThreat(v.Pair[1], v.Pair[0], v, standard).Total()), fmt.Sprint(ok), fmt.Sprint(time.Since(st).Seconds())})
				w.Flush()
				t.Logf("seed=%s pair=%s n=%d completed=%v scores=%v/%v", x[0], x[5], n, ok, f[0].Score(), f[1].Score())
			}
		}
	}
}
