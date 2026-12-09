package main

import (
	"math"
	"math/rand"
	"testing"
)

func TestSageKnowledgePersists(t *testing.T) {
	v := endView(3, 6, 4, 1, []int{2, 9, 5, 8})
	v.EnemyKnown = false
	g := Game{H: [2]int{3, 4}, D: v.D, Reserve: 1, Deck: []int{5, 8}, Face: true, Winner: -1}
	g.B[0] = uniform(pool(g.D, 3))
	g.Public = [2]Dist{uniform(pool(g.D)), uniform(pool(g.D))}
	g.B[1] = uniform(pool(g.D, 4))
	dr := selectSage(&g, 0, []int{6, 2, 9}, standard, 0)
	if !g.J[0].active() || g.J[1].active() {
		t.Fatal("private memory")
	}
	if g.J[0].reserveDist()[9] != 0 || g.J[0].hand()[9] != 0 {
		t.Fatal("observed unique 9 elsewhere")
	}
	view := makeView(&g, 0, dr, Counts{})
	m := 0.
	exactWorlds(view, func(w Game, p float64) {
		m += p
		if w.Reserve == 9 || w.H[1] == 9 {
			t.Fatal("invalid world")
		}
		if w.J[1].active() {
			t.Fatal("private memory leak")
		}
	})
	if math.Abs(m-1) > 1e-9 {
		t.Fatal(m)
	}
	for i := 0; i < 100; i++ {
		w := world(view, rand.New(rand.NewSource(int64(i))))
		if w.Reserve == 9 || w.H[1] == 9 {
			t.Fatal("sample invalid")
		}
	}
	// Observe a draw/discard without accessing which card was old.
	p := Counts{1: 1, 2: 1, 4: 1, 9: 1}
	var j Joint
	j[4][1] = 1
	z := j.enemyDiscard(p, 2, false, func(a, b int) float64 { return 1 })
	if z[4][1] != 1 || z.reserveDist()[9] != 0 {
		t.Fatal(z)
	}
}
func TestSageJointDrawAndRebirth(t *testing.T) {
	var j Joint
	j[4][1] = .5
	j[4][9] = .5
	p := Counts{1: 1, 4: 1, 9: 1}
	z := j.ownDraw(p, 9)
	if z[4][1] != 1 {
		t.Fatal(z)
	}
	if z.enemyReborn()[1][0] != 1 || z.ownReborn(1)[4][0] != 1 {
		t.Fatal("rebirth")
	}
	z = j.observedPair(p, 4, 9)
	if z[4][1] != 1 {
		t.Fatal(z)
	}
	z = j.blindDrop(p, 9)
	if z[4][1] != 1 {
		t.Fatal(z)
	}
}
func TestSageJointLiveSupport(t *testing.T) {
	seen := 0
	for i := int64(0); i < 200; i++ {
		r := rand.New(rand.NewSource(9000 + i))
		g := newGame(r)
		var active [2]bool
		for p := 0; !g.End; p = 1 - p {
			was := g.Sage[p]
			turn(&g, p, standard, r, -1)
			if was {
				active[p] = true
				seen++
			}
			if g.End {
				break
			}
			for a := 0; a < 2; a++ {
				if !active[a] {
					continue
				}
				j := g.J[a]
				if !j.active() {
					t.Fatalf("lost joint seed %d player %d", i, a)
				}
				if j[g.H[1-a]][g.Reserve] <= 0 {
					t.Fatalf("lost true support seed %d player %d H %v R %d D %v", i, a, g.H, g.Reserve, g.D)
				}
				if math.Abs(j.mass()-1) > 1e-9 {
					t.Fatal("mass")
				}
				if !j.fitPool(pool(g.D, g.H[a]), g.Reserve != 0).active() {
					t.Fatal("pool")
				}
			}
		}
	}
	if seen < 30 {
		t.Fatal(seen)
	}
	t.Logf("%d Sage activations in 200 games", seen)
}

func TestSageJointNextDrawRisk(t *testing.T) {
	v := endView(4, 10, 3, 1, []int{9})
	var j Joint
	j[3][1] = 1
	v.J = j
	if x := jointPossession(j, v, 9); x != 1 {
		t.Fatal(x)
	}
	j = Joint{}
	j[3][9] = 1
	v.J = j
	if x := jointPossession(j, v, 9); x != 0 {
		t.Fatal(x)
	}
}
