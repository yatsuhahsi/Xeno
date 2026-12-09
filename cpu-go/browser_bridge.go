package main

import (
	"encoding/json"
	"fmt"
	"time"
)

type BrowserObservation struct {
	Type                                                             string
	Self                                                             bool
	Left                                                             int
	Reserve                                                          bool
	D                                                                Counts
	Guard, EnemyGuard, EnemySage, OwnSage, Face, Revolution, WasSage bool
	Own, N, Effect, Rest                                             int
	Choices, Pair, Discarded                                         []int
}
type BrowserRequest struct {
	Trace                                                   []BrowserObservation
	Phase, DebugPhase                                       string
	Left                                                    int
	Reserve, Guard, EnemyGuard, EnemySage, Face, Revolution bool
	D                                                       Counts
	Hand, Choices, Pair                                     []int
	Effect, Plan, BudgetMS, DeepLimit                       int
	Fast                                                    bool
}
type BrowserResponse struct {
	Rank          int       `json:"rank,omitempty"`
	Index         int       `json:"index"`
	Plan          int       `json:"plan,omitempty"`
	DeepLimit     int       `json:"deepLimit"`
	Reason        string    `json:"reason"`
	Belief        Dist      `json:"belief"`
	OwnPublic     Dist      `json:"ownPublic"`
	ReserveBelief Dist      `json:"reserveBelief"`
	Scores        []float64 `json:"scores,omitempty"`
	Pair          [2]int    `json:"pair"`
	TimedOut      bool      `json:"timedOut"`
	Error         string    `json:"error,omitempty"`
}
type browserReplay struct {
	G        Game
	WasSage  bool
	LastView View
	Draw     int
}

func rankOf(d Dist) int {
	for i := 1; i <= 10; i++ {
		if d[i] >= 1-1e-10 {
			return i
		}
	}
	return 0
}

// Deck and reserve are placeholders only. Forecasts generate worlds from observations.
func (b *browserReplay) sync(e BrowserObservation) {
	g := &b.G
	g.D = e.D
	g.Deck = make([]int, e.Left)
	g.Reserve = 0
	if e.Reserve {
		g.Reserve = 1
	}
	g.Guard = [2]bool{e.Guard, e.EnemyGuard}
	g.Sage[1] = e.EnemySage
	g.Face = e.Face
	g.Revolution = e.Revolution
}
func (b *browserReplay) observe(e BrowserObservation) {
	g := &b.G
	b.sync(e)
	switch e.Type {
	case "init":
		g.H[0] = e.Own
		g.B[0] = uniform(pool(g.D, e.Own))
		g.Public = [2]Dist{uniform(full), uniform(full)}
	case "begin":
		b.WasSage = e.WasSage
		b.Draw = 0
	case "draw":
		if e.Self {
			observeOwnDraw(g, 0, e.N)
			b.Draw = e.N
		}
	case "sage":
		if e.Self {
			observeSageChoices(g, 0, e.Choices)
			b.Draw = e.N
		}
	case "use":
		if e.Self {
			if b.Draw == 0 {
				panic("own draw missing")
			}
			v := makeView(g, 0, b.Draw, Counts{})
			v.RootSage = b.WasSage
			b.LastView = v
			ak := 0
			if g.Known[1] {
				ak = rankOf(g.Public[1])
			}
			pv := v
			pv.J = Joint{}
			pv.Enemy = g.Public[1]
			g.Public[0] = infer(g.Public[0], pool(g.D, ak), e.N, pv, ak, standard, b.WasSage)
			k := 0
			if g.Known[0] {
				k = rankOf(v.OwnPublic)
			}
			g.Known[0] = k != 0 && k != e.N
			if g.Known[0] {
				g.Public[0] = point(k)
			}
			g.H[0] = e.Own
			g.D[e.N]++
			g.B[0] = fit(g.B[0], pool(g.D, g.H[0]))
			b.Draw = 0
		} else {
			ak := 0
			if g.Known[0] {
				ak = g.H[0]
			}
			ov := View{D: g.D, Left: e.Left, Reserve: e.Reserve, Guard: e.EnemyGuard, EnemyGuard: e.Guard, EnemySage: e.OwnSage, Face: e.Face, Revolution: e.Revolution, OwnKnown: g.Known[1], EnemyKnown: g.Known[0], Enemy: g.Public[0], OwnPublic: g.Public[1], EnemyPublic: g.Public[0], RootSage: b.WasSage}
			pp := pool(g.D, g.H[0])
			k := 0
			if g.Known[1] {
				k = rankOf(g.Public[1])
			}
			if g.J[0].active() {
				j := g.J[0].enemyDiscard(pp, e.N, b.WasSage, func(a, c int) float64 {
					v := ov
					v.Pair = [2]int{a, c}
					v.Enemy = fit(ov.Enemy, pool(v.D, a, c))
					if ak > 0 {
						v.Enemy = point(ak)
					}
					keep := a
					if a == e.N {
						keep = c
					}
					return observedLikelihood(e.N, keep, v, standard)
				})
				if j.active() {
					setJoint(g, 0, j)
				} else {
					g.J[0] = Joint{}
					g.B[0] = infer(g.B[0], pp, e.N, ov, ak, standard, b.WasSage)
				}
			} else {
				g.B[0] = infer(g.B[0], pp, e.N, ov, ak, standard, b.WasSage)
			}
			g.Public[1] = infer(g.Public[1], pool(g.D, ak), e.N, ov, ak, standard, b.WasSage)
			g.Known[1] = k != 0 && k != e.N
			if g.Known[1] {
				g.Public[1] = point(k)
				g.B[0] = point(k)
				if g.J[0].active() {
					setJoint(g, 0, g.J[0].seenHand(k))
				}
			}
			g.D[e.N]++
		}
		fitPublicAfterAction(g)
	case "reveal":
		if e.Self {
			g.Known[0] = true
			g.Public[0] = point(e.N)
		} else {
			g.Known[1] = true
			g.Public[1] = point(e.N)
			g.B[0] = point(e.N)
			if g.J[0].active() {
				setJoint(g, 0, g.J[0].seenHand(e.N))
			}
		}
	case "swap":
		if g.J[0].active() {
			setJoint(g, 0, g.J[0].seenHand(e.Own).replaceHand(e.N))
		}
		g.H[0] = e.Own
		g.B[0] = point(e.N)
		g.Public = [2]Dist{point(e.Own), point(e.N)}
		g.Known = [2]bool{true, true}
	case "guessHit":
		// New host traces record a hit before resolving elimination/rebirth.
		guesser := 0
		if !e.Self {
			guesser = 1
		}
		observeSoldierGuess(g, guesser, e.N)
	case "miss":
		i := 1
		if e.Self {
			i = 0
		}
		// Miss trace identifies the target, not the guesser.
		observeSoldierGuess(g, 1-i, e.N)
		g.Public[i][e.N] = 0
		g.Public[i] = fit(g.Public[i], pool(g.D))
		if !e.Self {
			g.B[0][e.N] = 0
			g.B[0] = fit(g.B[0], pool(g.D, g.H[0]))
			if g.J[0].active() {
				setJoint(g, 0, g.J[0].notHand(e.N))
			}
		}
	case "forced":
		i := 1
		if e.Self {
			i = 0
		}
		k := 0
		if g.Known[i] {
			k = rankOf(g.Public[i])
		}
		if e.Effect == 5 {
			if !e.Self {
				pp := pool(g.D, g.H[0])
				g.B[0] = forcedBlind(g.B[0], pp, e.N)
				if g.J[0].active() {
					setJoint(g, 0, g.J[0].blindDrop(pp, e.N))
				}
			}
			g.Public[i] = forcedBlind(g.Public[i], pool(g.D), e.N)
			g.Known[i] = k != 0 && k != e.N
			if g.Known[i] {
				g.Public[i] = point(k)
				if !e.Self {
					g.B[0] = point(k)
					if g.J[0].active() {
						setJoint(g, 0, g.J[0].seenHand(k))
					}
				}
			}
		} else {
			if !e.Self && g.J[0].active() && len(e.Pair) == 2 {
				j := g.J[0].observedPair(pool(g.D, g.H[0]), e.Pair[0], e.Pair[1])
				setJoint(g, 0, j.replaceHand(e.Rest))
			}
			g.Public[i] = point(e.Rest)
			g.Known[i] = true
			if !e.Self {
				g.B[0] = point(e.Rest)
			}
		}
		if e.Self {
			g.H[0] = e.Rest
			b.Draw = 0
		}
		g.D[e.N]++
		fitPublicAfterAction(g)
	case "rebirth":
		i := 1
		if e.Self {
			i = 0
		}
		g.Known[i] = false
		g.Public[i] = uniform(pool(g.D))
		if e.Self {
			g.H[0] = e.Own
			g.B[0] = fit(g.B[0], pool(g.D, e.Own))
			if g.J[0].active() {
				setJoint(g, 0, g.J[0].ownReborn(e.Own))
			}
			b.Draw = 0
		} else {
			if g.J[0].active() {
				j := g.J[0]
				if len(e.Discarded) > 0 {
					j = j.seenHand(e.Discarded[len(e.Discarded)-1])
				}
				setJoint(g, 0, j.enemyReborn())
			}
			if g.J[0].active() {
				g.B[0] = g.J[0].hand()
			} else {
				g.B[0] = uniform(pool(g.D, g.H[0]))
			}
		}
		fitPublicAfterAction(g)
	}
}
func replayBrowser(q BrowserRequest) browserReplay {
	if len(q.Trace) == 0 || q.Trace[0].Type != "init" {
		panic("observation history missing; use a new round")
	}
	b := browserReplay{}
	for _, e := range q.Trace {
		b.observe(e)
	}
	b.sync(BrowserObservation{Left: q.Left, Reserve: q.Reserve, D: q.D, Guard: q.Guard, EnemyGuard: q.EnemyGuard, EnemySage: q.EnemySage, Face: q.Face, Revolution: q.Revolution})
	return b
}
func browserDecide(q BrowserRequest) (out BrowserResponse) {
	defer func() {
		if x := recover(); x != nil {
			out.Error = fmt.Sprint(x)
		}
	}()
	lookaheadSamples = 24
	effectSamples = 24
	integratedEffects = true
	forecastEnemyDepth = 2
	sageSamples = 96
	lastDeepLimit = -1
	if q.Fast {
		lookaheadSamples = 0
		effectSamples = 0
	}
	b := replayBrowser(q)
	g := &b.G
	turnLimit = time.Duration(q.BudgetMS) * time.Millisecond
	if turnLimit <= 0 {
		turnLimit = time.Millisecond
	}
	defer beginDecisionTurn()()
	defer func() {
		if turnClock != nil {
			out.TimedOut = turnClock.expired
		}
	}()
	out.Belief = g.B[0]
	out.OwnPublic = g.Public[0]
	if g.J[0].active() {
		out.ReserveBelief = g.J[0].reserveDist()
	}
	c := standard
	switch q.Phase {
	case "debug":
		// v2.9 compatibility: observational replay only, no action selection.
		if q.DebugPhase == "sage" && len(q.Choices) > 0 {
			observeSageChoices(g, 0, q.Choices)
		} else if q.DebugPhase == "play" && len(q.Hand) == 2 && b.Draw > 0 {
			// Draw is already conditioned by replay; makeView includes both own ranks.
			out.Belief = belief(makeView(g, 0, b.Draw, Counts{}))
		}
		if q.DebugPhase != "play" || len(q.Hand) != 2 || b.Draw == 0 {
			out.Belief = g.B[0]
		}
		out.OwnPublic = g.Public[0]
		if g.J[0].active() {
			out.ReserveBelief = g.J[0].reserveDist()
		}
		out.Reason = "観測情報の再生"
	case "play":
		if len(q.Hand) != 2 || b.Draw == 0 || !(q.Hand[0] == g.H[0] && q.Hand[1] == b.Draw || q.Hand[1] == g.H[0] && q.Hand[0] == b.Draw) {
			panic("hand/replay mismatch")
		}
		v := makeView(g, 0, b.Draw, Counts{})
		v.RootSage = b.WasSage
		out.Belief = belief(v)
		out.Pair = v.Pair
		use := policy(v, c)
		out.Reason = "基本戦略"
		if f, why := safetyChoice(v, c); f != 0 {
			use = f
			out.Reason = why
		} else if q.Plan > 0 && (q.Plan == v.Pair[0] || q.Plan == v.Pair[1]) && q.Plan != 10 {
			use = q.Plan
			lastDeepLimit = q.DeepLimit
			out.Reason = "賢者の選択時に計算済み"
		} else if p := sagePriority(v, c); p != 0 {
			use = p
			out.Reason = "賢者の使用優先"
		} else if !q.Fast && v.Pair[0] != v.Pair[1] && v.Pair[0] != 10 && v.Pair[1] != 10 {
			auditForecast = func(x View, f [2]Forecast, _ float64) {
				if x == v {
					out.Scores = []float64{f[0].Score(), f[1].Score()}
				}
			}
			auditEndgame = func(x View, f [2]Outcome) {
				if x == v {
					out.Scores = []float64{f[0].Score(), f[1].Score()}
				}
			}
			defer func() { auditForecast = nil; auditEndgame = nil }()
			if v.Left <= 5 {
				out.Reason = "終盤の全列挙"
				if v.Left <= deepContinuationLimit {
					use = stagedDeepChoice(v, c, use)
				} else {
					trySearch(func() { use = exactChoice(v, c) })
				}
			} else {
				out.Reason = "先読みと基本戦略の比較"
				use = forecastChoice(v, c, lookaheadSamples)
			}
		}
		out.Rank = use
		out.DeepLimit = lastDeepLimit
	case "sage":
		if len(q.Hand) != 1 || q.Hand[0] != g.H[0] || len(q.Choices) < 1 || len(q.Choices) > 3 {
			panic("invalid Sage observation")
		}
		if q.Fast {
			observeSageChoices(g, 0, q.Choices)
			ix, u := safeSageFallback(g, 0, q.Choices, c, 0)
			out.Index = ix
			out.Plan = u
			out.Reason = "賢者：確定勝敗と基本評価"
		} else {
			plan := 0
			chosen := selectSageEffects(g, 0, q.Choices, c, 0, effectSamples, &plan)
			// The simulator returns a card rank, not its visible choice index.
			out.Index = -1
			for i, n := range q.Choices {
				if n == chosen {
					out.Index = i
					break
				}
			}
			if out.Index < 0 {
				panic("Sage choice not in observed cards")
			}
			out.Plan = plan
			out.Reason = "賢者：取得札と使用札の組み合わせを比較"
		}
		out.DeepLimit = lastDeepLimit
		out.Rank = q.Choices[out.Index]
		out.Belief = g.B[0]
		if g.J[0].active() {
			out.ReserveBelief = g.J[0].reserveDist()
		}
	case "guess":
		if len(q.Hand) != 1 || q.Hand[0] != g.H[0] {
			panic("invalid guess hand")
		}
		v := b.LastView
		fallback := chooseGuess(v, g.H[0], c)
		ev := singleView(g, 0)
		out.Rank = fallback
		out.Reason = "兵士：手札推測と勝率"
		if f := effectProofGuess(ev); f != 0 {
			out.Rank = f
			out.Reason = "兵士：確定勝利"
		} else if !q.Fast {
			out.Rank = browserEffect(b.LastView, ev, 2, c, q.DeepLimit, fallback)
		}
	case "pick":
		if len(q.Hand) != 1 || q.Hand[0] != g.H[0] || len(q.Pair) != 2 || q.Effect != 1 && q.Effect != 9 {
			panic("invalid public execution")
		}
		a, z := q.Pair[0], q.Pair[1]
		if g.J[0].active() {
			setJoint(g, 0, g.J[0].observedPair(pool(g.D, g.H[0]), a, z))
		}
		v := dropView(g, 0, a, z)
		fallback := a
		if x, y := pickValue(g, 0, z, a, q.Effect, c), pickValue(g, 0, a, z, q.Effect, c); x > y || x == y && z < a {
			fallback = z
		}
		out.Rank = fallback
		out.Reason = "公開処刑：残る手札と勝率"
		if f := safeDrop(v, q.Effect); f != 0 {
			out.Rank = f
			out.Reason = "公開処刑：確定勝敗"
		} else if !q.Fast {
			out.Rank = browserEffect(b.LastView, v, q.Effect, c, q.DeepLimit, fallback)
		}
	default:
		panic("unsupported phase")
	}
	return
}
func browserEffect(root View, ev EffectView, effect int, c Config, limit, fallback int) int {
	// Mirror v0.26's effect continuation depth at the root play.
	if root.Left <= deepContinuationLimit || root.RootSage && useDeepSage(root.Left) {
		if limit == 0 {
			return effectCache(nil).choose(ev, effect, c, 1, fallback)
		}
		old := deepSearchLimit
		defer func() { deepSearchLimit = old }()
		deepSearchLimit = limit
		if limit < 0 {
			deepSearchLimit = 2
		}
		result := fallback
		trySearch(func() { withDeepFinal(func() { result = effectCache(nil).choose(ev, effect, c, 1, fallback) }) })
		return result
	}
	return effectCache(nil).choose(ev, effect, c, effectSamples, fallback)
}
func browserJSON(s string) string {
	var q BrowserRequest
	if err := json.Unmarshal([]byte(s), &q); err != nil {
		b, _ := json.Marshal(BrowserResponse{Error: err.Error()})
		return string(b)
	}
	z := browserDecide(q)
	b, err := json.Marshal(z)
	if err != nil {
		return `{"error":"invalid numeric result"}`
	}
	return string(b)
}
