package predict

import (
	"fmt"
)

const (
	// Kelly sizing (hft.md, lesson 20): a contract bought at c, fee included, that pays $1 wins
	// (1 − c) / c per dollar staked, so the share of the bankroll that grows it fastest is
	// f* = p − q/b = (p − c) / (1 − c). The chance p is the strategy's estimate, and an estimate that
	// runs high pushes past Kelly, where growth turns to ruin; so the desk bets a fraction of it.
	// Half keeps about three quarters of the growth with far smaller drawdowns.
	DEFAULT_KELLY_FRACTION = 0.5
	KELLY_FRACTION_MAX     = 1.0
	NOTE_KELLY             = "%.0f%% Kelly of $%.0f: $%.2f, under the $%.2f stake"
)

// KellyShare is the growth-optimal share of a bankroll for a contract that wins with chance p and
// costs c, fee included, paying a dollar. It is 0 when there is no edge.
func KellyShare(p, c float64) float64 {
	if c <= 0 || c >= DOLLAR || p <= c {
		return 0
	}
	return (p - c) / (DOLLAR - c)
}

// kellyFraction is the share of full Kelly the desk bets: the default when the rulebook is silent,
// 0 when it turns Kelly off.
func (rb Rulebook) kellyFraction() float64 {
	if rb.KellyFraction == nil {
		return DEFAULT_KELLY_FRACTION
	}
	return *rb.KellyFraction
}

// stakeFor is what the desk puts on a pick: the strategy's stake, cut to the rulebook's fraction of
// Kelly on the desk's money when the strategy gives a chance. The note says why it was cut.
// Strategies that only name a side keep their fixed stake: Kelly needs a chance to size by.
func stakeFor(c Config, pick candidate, fraction, equityUSD float64) (float64, string) {
	most := c.Limits.StakeUSD
	if fraction <= 0 || !pick.hasProb || equityUSD <= 0 {
		return most, ""
	}
	share := KellyShare(pick.prob, pick.ask+feeEach(pick.ask))
	kelly := round(fraction*share*equityUSD, USD_DIGITS)
	if kelly >= most {
		return most, ""
	}
	return kelly, fmt.Sprintf(NOTE_KELLY, fraction*PERCENT, equityUSD, kelly, most)
}
