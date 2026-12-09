package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"testing"
	"time"
)

func TestFollowupV020(t *testing.T) {
	path := os.Getenv("FOLLOWUP_AUDIT")
	if path == "" {
		t.Skip("opt in")
	}
	game, _ := strconv.Atoi(os.Getenv("FOLLOWUP_GAME"))
	turnNo, _ := strconv.Atoi(os.Getenv("FOLLOWUP_TURN"))
	n, _ := strconv.Atoi(os.Getenv("FOLLOWUP_N"))
	if n == 0 {
		n = 48
	}
	f, e := os.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	effectSamples = 24
	integratedEffects = true
	for sc.Scan() {
		var z AuditRow
		if e = json.Unmarshal(sc.Bytes(), &z); e != nil {
			t.Fatal(e)
		}
		if z.Game != game || z.Turn != turnNo {
			continue
		}
		v := z.View
		start := time.Now()
		out, se := forecast(v, standard, n)
		fmt.Printf("%d,%d,%v,%d,%d,%.6f,%.6f,%.6f,%.6f,%.6f,%.3f\n", game, turnNo, v.Pair, z.Chosen, n, out[0].Score(), out[1].Score(), se, z.Threat[0].Total(), z.Threat[1].Total(), time.Since(start).Seconds())
		return
	}
	t.Fatal("not found")
}
