package main

// Public marginals are a mirror of information available to both players.
// Never use the actual hidden hands or reserve when cleaning their support.
var publicBeliefFit = true

func fitPublicAfterAction(g *Game) {
	if !publicBeliefFit || g.End {
		return
	}
	prior := g.Public
	for p := 0; p < 2; p++ {
		q := pool(g.D)
		if g.Known[1-p] {
			for rank := 1; rank <= 10; rank++ {
				if prior[1-p][rank] >= 1-1e-10 {
					q[rank]--
					break
				}
			}
		}
		g.Public[p] = fit(prior[p], q)
	}
}
