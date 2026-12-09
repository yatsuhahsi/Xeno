package main

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"math/rand"
	"os"
	"strconv"
	"testing"
	"time"
)

func rankAuditFixture(own, mode int) (Game, []int) {
	r := rand.New(rand.NewSource(int64(180000 + own*31 + mode)))
	q := full
	q[own]--
	take := func(x int) int {
		if q[x] <= 0 {
			panic("fixture multiplicity")
		}
		q[x]--
		return x
	}
	random := func() int { a := countCards(q); return take(a[r.Intn(len(a))]) }
	opp := 0
	if mode == 1 && q[8] > 0 {
		opp = take(8)
	} else {
		opp = random()
	}
	res := 0
	if mode != 1 {
		res = random()
	}
	seen := []int{}
	if mode == 1 {
		if q[2] > 0 {
			seen = append(seen, take(2))
		}
	}
	if mode == 2 {
		if q[4] > 0 {
			seen = append(seen, take(4))
		}
	}
	if mode == 3 {
		if q[10] > 0 {
			seen = append(seen, take(10))
		}
		if q[6] > 0 {
			seen = append(seen, take(6))
		}
	}
	for len(seen) < 3 {
		seen = append(seen, random())
	}
	deck := append([]int(nil), seen...)
	for len(deck) < 7+mode%2 {
		deck = append(deck, random())
	}
	g := partialSageFixture(own, opp, res, deck, mode == 1)
	if mode == 2 {
		g.Known[0] = true
		g.B[1] = point(own)
		g.Public[0] = point(own)
	}
	if mode == 3 {
		g.Guard[1] = true
	}
	return g, seen
}
func sageAuditFallback(g *Game, seen []int) int {
	ix := 0
	best := -1e9
	for i := range seen {
		v := finalSageView(g, seen, i)
		u := policy(v, standard)
		k := v.Pair[0] + v.Pair[1] - u
		s := score(u, k, v, standard)
		if s > best {
			ix = i
			best = s
		}
	}
	return ix
}
func TestSageRankAudit(t *testing.T) {
	old := integratedEffects
	defer func() { integratedEffects = old }()
	integratedEffects = true
	rank, _ := strconv.Atoi(os.Getenv("AUDIT_RANK"))
	if rank < 1 || rank > 10 {
		t.Skip("set AUDIT_RANK")
	}
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	w.Write([]string{"own", "mode", "deck_before", "seen", "enemy_known", "own_known", "guard", "draw", "use", "score", "proof", "chosen", "samples", "next_loss", "gap", "paired_se", "ms"})
	for mode := 0; mode < 4; mode++ {
		g, seen := rankAuditFixture(rank, mode)
		observeSageChoices(&g, 0, seen)
		fb := sageAuditFallback(&g, seen)
		start := time.Now()
		ix, u := adaptiveSage(&g, 0, seen, standard, 24, fb)
		report := lastSageReport
		if u == 10 || u != rank && u != seen[ix] {
			t.Fatal("illegal")
		}
		hasWin := false
		for i, x := range seen {
			v := finalSageView(&g, seen, i)
			for _, a := range v.Pair {
				if a != 10 && proofMask(v, a, rank+x-a, standard) == maskWin {
					hasWin = true
				}
			}
		}
		if hasWin && !report.Plans[report.Chosen].ProvenWin {
			t.Fatal("missed proven win", rank, mode)
		}
		for j, p := range report.Plans {
			v := finalSageView(&g, seen, p.Index)
			if len(p.Samples) != report.N || p.Score < 0 || p.Score > 1+1e-8 {
				t.Fatal("invalid score")
			}
			if proofMask(v, p.Use, rank+seen[p.Index]-p.Use, standard) == maskLoss && j == report.Chosen {
				t.Error("chosen proven loss", rank, mode)
			}
			w.Write([]string{fmt.Sprint(rank), fmt.Sprint(mode), fmt.Sprint(len(g.Deck) + 3), fmt.Sprint(seen), fmt.Sprint(g.Known[1]), fmt.Sprint(g.Known[0]), fmt.Sprint(g.Guard[1]), fmt.Sprint(seen[p.Index]), fmt.Sprint(p.Use), fmt.Sprintf("%.8f", p.Score), fmt.Sprint(p.ProvenWin), fmt.Sprint(j == report.Chosen), fmt.Sprint(report.N), fmt.Sprintf("%.8f", nextThreat(p.Use, rank+seen[p.Index]-p.Use, v, standard).Total()), fmt.Sprintf("%.8f", report.Gap), fmt.Sprintf("%.8f", report.SE), fmt.Sprintf("%.2f", float64(time.Since(start).Microseconds())/1000)})
		}
		t.Logf("rank %d mode %d seen %v -> %d/%d %.4f N=%d gap=%.4f", rank, mode, seen, seen[ix], u, report.Plans[report.Chosen].Score, report.N, report.Gap)
	}
	w.Flush()
	if e := w.Error(); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(fmt.Sprintf("rank_%02d.csv", rank), buf.Bytes(), 0644); e != nil {
		t.Fatal(e)
	}
}
