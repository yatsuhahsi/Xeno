package main

import (
	"math"
	"testing"
)

func TestSoldierSignal(t *testing.T) {
	for _, rank := range []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10} {
		d := Dist{}
		d[rank] = .2
		d[rank%10+1] = .8
		g := Game{B: [2]Dist{d, d}, Public: [2]Dist{d, d}}
		observeSoldierGuess(&g, 1, rank)
		want := .2 * soldierGuessFactor(rank) / (.8 + .2*soldierGuessFactor(rank))
		if math.Abs(g.B[0][rank]-want) > 1e-12 || math.Abs(g.Public[1][rank]-want) > 1e-12 || g.B[1] != d || g.Public[0] != d {
			t.Fatalf("rank %d: %+v want %v", rank, g, want)
		}
		// Confirmed hand always wins over behavioral evidence.
		g.Known[1] = true
		before := g.B[0]
		observeSoldierGuess(&g, 1, rank)
		if g.B[0] != before {
			t.Fatal("known hand changed")
		}
	}
}
func TestSoldierJoint(t *testing.T) {
	var j Joint
	j[7][1] = .1
	j[7][2] = .1
	j[8][1] = .4
	j[8][2] = .4
	g := Game{J: [2]Joint{j, {}}, B: [2]Dist{j.hand(), {}}, Public: [2]Dist{{}, j.hand()}}
	observeSoldierGuess(&g, 1, 7)
	if math.Abs(g.J[0].mass()-1) > 1e-12 || math.Abs(g.B[0][7]-(.05/.85)) > 1e-12 || g.J[0][7][3] != 0 {
		t.Fatal(g.J[0], g.B[0])
	}
	if g.J[0][7][1] != g.J[0][7][2] {
		t.Fatal("reserve row distorted")
	}
}
func TestSoldierReplay(t *testing.T) {
	d := Counts{}
	d[2] = 1
	base := BrowserObservation{Type: "init", Own: 4, Left: 15, Reserve: true}
	for _, kind := range []string{"miss", "guessHit"} {
		for _, self := range []bool{true, false} {
			b := browserReplay{}
			b.observe(base)
			before := b.G.B[0]
			old := b.G.Public[0]
			e := BrowserObservation{Type: kind, Self: self, Left: 14, Reserve: true, D: d, N: 7}
			b.observe(e)
			enemyGuess := (kind == "miss" && self) || (kind == "guessHit" && !self)
			if enemyGuess {
				if !(b.G.B[0][7] < before[7] && b.G.B[0][7] > 0) {
					t.Fatal(kind, self, b.G.B[0])
				}
			} else {
				if !(b.G.Public[0][7] < old[7]) {
					t.Fatal(kind, self, b.G.Public[0])
				}
			}
		}
	}
}
