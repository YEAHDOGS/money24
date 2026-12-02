package plays

import (
	"math"
)

const (
	RULE_KELLY       = "kelly_size" // the stake stays under a fraction of Kelly at the DOGS odds
	P_KELLY_FRACTION = "kelly_fraction"
	// Kelly (hft.md, lesson 20) maximizes the expected log of wealth, Σ pᵢ·log(1 + f·rᵢ), over the
	// share f of the bankroll staked. Its slope falls as f grows, so halving finds the top.
	KELLY_STEPS     = 60
	KELLY_MAX_SHARE = 1.0  // never more than the whole bankroll: no leverage
	KELLY_HEADROOM  = 1e-9 // a share that could lose the whole bankroll stays just under it
)

// Kelly is the stake that grows the bankroll fastest at the DOGS odds, worked from the play's own
// scenarios: stopped out, each rung sold and the rest stopped, everything sold. The odds are the
// market's touch odds moved by the evidence score, so the edge Kelly sees is the evidence's.
type Kelly struct {
	Known    bool    `json:"known"`     // false: no bankroll, cost, rungs or volatility to size by
	FullPct  float64 `json:"full_pct"`  // f*, the growth-optimal share of the bankroll, percent
	Fraction float64 `json:"fraction"`  // the share of f* the rulebook allows (0.5 is half Kelly)
	StakeUSD float64 `json:"stake_usd"` // Fraction × f* × bankroll
	Units    float64 `json:"units"`     // what that stake buys at the entry
	EdgePct  float64 `json:"edge_pct"`  // expected return per dollar staked at the DOGS odds, percent
}

// kellyShare is the f in [0, 1] that maximizes Σ pᵢ·log(1 + f·rᵢ); 0 when the bet loses on average.
func kellyShare(probs, rets []float64) float64 {
	slope := func(f float64) float64 {
		s := 0.0
		for i, p := range probs {
			s += p * rets[i] / (1 + f*rets[i])
		}
		return s
	}
	if slope(0) <= 0 {
		return 0
	}
	worst := 0.0
	for _, r := range rets {
		worst = math.Min(worst, r)
	}
	hi := KELLY_MAX_SHARE
	if worst < 0 {
		hi = math.Min(hi, (1-KELLY_HEADROOM)/-worst)
	}
	if slope(hi) >= 0 {
		return hi
	}
	lo := 0.0
	for range KELLY_STEPS {
		mid := (lo + hi) / 2
		if slope(mid) > 0 {
			lo = mid
			continue
		}
		hi = mid
	}
	return lo
}

// kelly sizes a play by Kelly. Scenario k (k rungs sold, the rest stopped out) happens when rung k
// is touched and rung k+1 is not; each rung's DOGS odds are capped at the odds ceiling and never
// above the rung before it. Returns are per dollar staked, after the size's expected slippage.
// Like the expected value, it assumes the stop fills: the calamity scenario is left out.
func kelly(p Play, r Rules, pay Payoff, levels []Level, o Odds, s Sizing) Kelly {
	k := Kelly{Fraction: r.param(RULE_KELLY, P_KELLY_FRACTION)}
	rungs := len(pay.Scenarios) - 2 // stop, rungs:1..n (the last one named all), zero
	if pay.CostUSD <= 0 || r.BankrollUSD <= 0 || pay.VolSource == "none" || rungs < 1 || len(levels) < rungs+2 {
		return k
	}
	mult, ceiling, prev := MULT_BASE+o.Score/SCORE_MAX, ODDS_CEILING/PERCENT, 1.0
	touch := make([]float64, rungs)
	for i := range touch {
		if l := levels[i+1]; l.Reachable {
			touch[i] = math.Min(prev, math.Min(ceiling, l.ChancePct/PERCENT*mult))
		}
		prev = touch[i]
	}
	probs, rets := make([]float64, rungs+1), make([]float64, rungs+1)
	edge := 0.0
	for j := range probs {
		hi, lo := 1.0, 0.0
		if j > 0 {
			hi = touch[j-1]
		}
		if j < rungs {
			lo = touch[j]
		}
		probs[j] = hi - lo
		rets[j] = (pay.Scenarios[j].PnLUSD - s.EstSlipUSD) / pay.CostUSD
		edge += probs[j] * rets[j]
	}
	share := kellyShare(probs, rets)
	k.Known = true
	k.EdgePct = math.Round(edge*PERCENT*10) / 10
	k.FullPct = math.Round(share*PERCENT*10) / 10
	k.StakeUSD = math.Round(k.Fraction*share*r.BankrollUSD*CENT) / CENT
	if unit := p.Entry * p.Multiplier(); unit > 0 {
		k.Units = math.Floor(k.StakeUSD / unit)
		if p.Contract.Market == MARKET_CRYPTO {
			k.Units = math.Floor(k.StakeUSD/unit*CRYPTO_QTY_SCALE) / CRYPTO_QTY_SCALE
		}
	}
	return k
}
