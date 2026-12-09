package main

// A soldier declaration is soft evidence about the declaring player's retained
// card, not about the new card they may subsequently draw. Never inspect the
// actual retained rank; never override confirmed information or zero support.
var guessSignalInference = true

func soldierGuessFactor(rank int) float64 {
	if rank == 9 || rank == 10 {
		return .05
	}
	return .25
}

func observeSoldierGuess(g *Game, guesser, rank int) {
	if !guessSignalInference || rank < 1 || rank > 10 || guesser < 0 || guesser > 1 || g.Known[guesser] {
		return
	}
	f := soldierGuessFactor(rank)
	// Public mirror: only the public marginal is used.
	d := g.Public[guesser]
	d[rank] *= f
	g.Public[guesser] = norm(d)
	// The other player has a private posterior, possibly a hand/reserve joint.
	observer := 1 - guesser
	if g.J[observer].active() {
		j := g.J[observer]
		for r := range j[rank] {
			j[rank][r] *= f
		}
		setJoint(g, observer, j.normalized())
	} else {
		d = g.B[observer]
		d[rank] *= f
		g.B[observer] = norm(d)
	}
}
