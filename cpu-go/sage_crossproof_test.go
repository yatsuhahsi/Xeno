package main

import (
	"math/rand"
	"testing"
)

// Search for a case where the fallback tie-break defeats a local proof across draws.
func TestSageCrossDrawProof(t *testing.T) {
	r := rand.New(rand.NewSource(180018))
	conflicts := 0
	for i := 0; i < 350; i++ {
		cards := countCards(full)
		r.Shuffle(len(cards), func(a, b int) { cards[a], cards[b] = cards[b], cards[a] })
		n := 2 + i%2
		res := cards[2]
		if i%3 == 0 {
			res = 0
		}
		seen := cards[3 : 3+n]
		g := finalSageFixture(cards[0], cards[1], res, seen, i%2 == 0)
		g.Guard[1] = i%5 == 0
		observeSageChoices(&g, 0, seen)
		win, nonloss := false, false
		for k := range seen {
			v := finalSageView(&g, seen, k)
			for _, u := range v.Pair {
				if u == 10 {
					continue
				}
				m := proofMask(v, u, v.Pair[0]+v.Pair[1]-u, standard)
				win = win || m == maskWin
				nonloss = nonloss || m != maskLoss
			}
		}
		for fb := range seen {
			ix, u := bestSage(&g, 0, seen, standard, 1, fb)
			v := finalSageView(&g, seen, ix)
			m := proofMask(v, u, v.Pair[0]+v.Pair[1]-u, standard)
			if win && m != maskWin || nonloss && m == maskLoss {
				conflicts++
				if conflicts <= 5 {
					t.Logf("own %d opp %d res %d seen %v known %t guard %t fallback %d selected %d/%d mask %d win %t", g.H[0], g.H[1], res, seen, g.Known[1], g.Guard[1], seen[fb], seen[ix], u, m, win)
				}
			}
		}
	}
	t.Logf("350 fixtures; cross-draw proof conflicts %d", conflicts)
	if conflicts > 0 {
		t.Fail()
	}
}

func TestSageSampleProofLossTie(t *testing.T) {
	p := []sagePlan{{Index: 0, Use: 6, Score: 0, ProvenLoss: true}, {Index: 1, Use: 3, Score: 0}}
	b, _ := rankSagePlans(p, 0, nil, 0, nil, standard)
	if b != 1 {
		t.Fatal("sampled zero was treated like proven loss")
	}
	p = append(p, sagePlan{Index: 2, Use: 2, Score: 1, ProvenWin: true})
	p[1].Score = 1
	b, _ = rankSagePlans(p, 1, nil, 0, nil, standard)
	if b != 2 {
		t.Fatal("sampled 100% displaced proven win")
	}
}

func TestSageCrossDrawExample(t *testing.T) {
	seen := []int{6, 10}
	g := finalSageFixture(7, 5, 1, seen, true)
	observeSageChoices(&g, 0, seen)
	for i := range seen {
		v := finalSageView(&g, seen, i)
		o := sageOutcomes(v, standard, 1)
		for k, u := range v.Pair {
			if u != 10 {
				t.Logf("draw=%d use=%d score=%.6f tier=%d", seen[i], u, o[k].Score(), sageProofTier(v, u, standard))
			}
		}
	}
	ix, u := bestSage(&g, 0, seen, standard, 1, 1)
	if seen[ix] != 6 || u != 6 {
		t.Fatal(ix, u)
	}
}
