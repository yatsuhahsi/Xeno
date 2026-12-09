package main

import (
	"bufio"
	"encoding/json"
	"os"
	"testing"
	"time"
)

// Re-evaluate actual logged information sets, not the real hidden cards.
func TestAuditFocusV019(t *testing.T) {
	path := os.Getenv("AUDIT_FOCUS")
	if path == "" {
		t.Skip("set AUDIT_FOCUS to audit JSONL")
	}
	f, e := os.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	oldE, oldI := effectSamples, integratedEffects
	defer func() { effectSamples, integratedEffects = oldE, oldI }()
	effectSamples, integratedEffects = 24, true
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		var z AuditRow
		if e := json.Unmarshal(scanner.Bytes(), &z); e != nil {
			t.Fatal(e)
		}
		if os.Getenv("AUDIT_ONLY63") == "1" && z.Game != 63 {
			continue
		}
		if !(z.Game == 63 && z.Turn == 6 || z.Game == 7 && z.Turn == 6 || z.Game == 28 && z.Turn == 6 || z.Game == 16 && z.Turn == 1) {
			continue
		}
		v := z.View
		start := time.Now()
		n := 192
		if os.Getenv("AUDIT_ONLY63") == "1" {
			n = 96
		}
		out, se := forecast(v, standard, n)
		t.Logf("game=%d turn=%d pair=%v selected=%d base=%d scores=%.6f/%.6f SE=%.6f risk=%.6f/%.6f sec=%.3f", z.Game, z.Turn, v.Pair, z.Chosen, policy(v, standard), out[0].Score(), out[1].Score(), se, z.Threat[0].Total(), z.Threat[1].Total(), time.Since(start).Seconds())
	}
	if e := scanner.Err(); e != nil {
		t.Fatal(e)
	}
}
