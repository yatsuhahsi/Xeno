package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"testing"
	"time"
)

func TestDeeperForecast(t *testing.T) {
	old := forecastEnemyDepth
	defer func() { forecastEnemyDepth = old }()
	v := endView(2, 8, 4, 1, []int{1, 3, 4, 5, 6, 7, 9, 10})
	v.EnemyKnown = false
	v.Enemy = uniform(pool(v.D, 2, 8))
	v.EnemyGuard = true
	forecastEnemyDepth = 3
	f, se := forecast(v, standard, 48)
	g, se2 := forecast(v, standard, 48)
	if f != g || se != se2 {
		t.Fatal("not reproducible")
	}
	for _, x := range f {
		if x.Wins+x.Losses+x.Draws != 48 || x.DetailedSteps > 5*48 || x.DetailedSteps != x.EnemyTurns+x.OwnTurns || x.LossAtRoot+x.LossFirstEnemy+x.LossOwnNext+x.LossSecondEnemy+x.LossLaterDetailed > x.Losses {
			t.Fatal(x)
		}
	}
	if f[0].EnemyTurns <= 48 || f[1].EnemyTurns <= 48 {
		t.Fatal("missing deeper turns", f)
	}
	t.Logf("depth 3 detailed turns: %d %d; scores %.3f %.3f", f[0].DetailedSteps, f[1].DetailedSteps, f[0].Score(), f[1].Score())
}

// One isolated process per configuration, since settings are global. Opponents
// and paired seeds are identical across candidate/depth runs.
func TestDepthComparison(t *testing.T) {
	id := os.Getenv("DEPTH_CANDIDATE")
	if id == "" {
		t.Skip("set DEPTH_CANDIDATE")
	}
	num := func(key string, fallback int) int {
		s := os.Getenv(key)
		if s == "" {
			return fallback
		}
		v, e := strconv.Atoi(s)
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	n := num("DEPTH_GAMES", 8)
	seed := int64(num("DEPTH_SEED", 20261206))
	forecastEnemyDepth = num("DEPTH_HORIZON", 3)
	lookaheadSamples = num("DEPTH_SAMPLES", 48)
	effectSamples = num("DEPTH_EFFECTS", 24)
	if n < 2 || n%2 != 0 {
		t.Fatal("even games required")
	}
	endgameMode = "exact"
	integratedEffects = true
	allStagesRollout = false
	raw, e := os.ReadFile("candidate_" + id + ".json")
	if e != nil {
		t.Fatal(e)
	}
	var c Config
	if e = json.Unmarshal(raw, &c); e != nil {
		t.Fatal(e)
	}
	opps := []Config{{.48, .65, .8, 1.3, 1.25, .7, .85}, {.92, .82, 1.6, .8, .7, 1.3, .92}, {.38, .72, 1.25, 1.2, 1.1, 1.6, .8}, standard}
	start := time.Now()
	z := Result{Config: c}
	scores := []float64{}
	for i := 0; i < n; i++ {
		side := i % 2
		opp := opps[(i/2)%len(opps)]
		cs := [2]Config{c, opp}
		if side == 1 {
			cs = [2]Config{opp, c}
		}
		w := runGame(seed+int64(i/2)*7919, cs, 0, 0)
		x := 0.
		if w == side {
			z.Wins++
			x = 1
		} else if w == -1 {
			z.Draws++
			x = .5
		} else {
			z.Losses++
		}
		scores = append(scores, x)
		z.Score = (float64(z.Wins) + .5*float64(z.Draws)) / float64(i+1)
		data := struct {
			ID                                          string
			Seed                                        int64
			Depth, Samples, Effects, Planned, Completed int
			Seconds                                     float64
			Result                                      Result
			Scores                                      []float64
		}{id, seed, forecastEnemyDepth, lookaheadSamples, effectSamples, n, i + 1, time.Since(start).Seconds(), z, scores}
		b, _ := json.MarshalIndent(data, "", "  ")
		path := fmt.Sprintf("depth_%s_d%d_s%d.json", id, forecastEnemyDepth, lookaheadSamples)
		if e = os.WriteFile(path, b, 0644); e != nil {
			t.Fatal(e)
		}
		fmt.Printf("%s depth=%d samples=%d game=%d/%d score=%.2f%% elapsed=%.1fs\n", id, forecastEnemyDepth, lookaheadSamples, i+1, n, z.Score*100, data.Seconds)
	}
}
