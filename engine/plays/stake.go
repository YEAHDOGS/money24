package plays

import (
	"math"
	"time"
)

const (
	// MAX_PLAY_PCT is the most of the account one play may cost. It is not a rule: nothing switches
	// it off and no desk trades through it. It exists because a found play once put $968 of a
	// $1,000 account into one contract.
	MAX_PLAY_PCT     = 10.0
	WHY_PLAY_TOO_BIG = "this play costs $%.2f: one play may cost at most %g%% of the account, $%.2f"
	// A play's risk is its stake against the account. Under the first stake tier it is low.
	RISK_LOW    = "low"
	RISK_MEDIUM = "medium"
	RISK_HIGH   = "high"
)

// Stake is a play's risk: what it costs as a share of the account, and the risk level that share
// puts it in. The level picks how tight the play's stop and exits are.
type Stake struct {
	PctOfAccount float64 `json:"pct_of_account"`
	Risk         string  `json:"risk"`
}

// StakeTier tightens the bracket of a play that costs FromPct of the account or more: the bigger
// the bet, the sooner it takes its money. Below the first tier the template's own bracket stands.
type StakeTier struct {
	FromPct       float64   `json:"from_pct"`
	Risk          string    `json:"risk"`
	StopPct       float64   `json:"stop_pct"`
	GainPcts      []float64 `json:"gain_pcts"` // the ladder's exits in order, in place of the template's
	RunnerGainPct float64   `json:"runner_gain_pct"`
}

// DefaultStakes are the medium and high tiers: a play at most of the cap sells at +20% and +40%.
func DefaultStakes() []StakeTier {
	return []StakeTier{
		{FromPct: 3, Risk: RISK_MEDIUM, StopPct: 35, GainPcts: []float64{40, 100}, RunnerGainPct: 250},
		{FromPct: 7, Risk: RISK_HIGH, StopPct: 25, GainPcts: []float64{20, 40}, RunnerGainPct: 100},
	}
}

// stakeOf is the risk of a play costing cost in an account worth account. Nil with no account.
func stakeOf(cost, account float64, tiers []StakeTier) (*Stake, *StakeTier) {
	if account <= 0 || cost <= 0 {
		return nil, nil
	}
	stake := &Stake{PctOfAccount: math.Round(cost/account*PERCENT*10) / 10, Risk: RISK_LOW}
	var tier *StakeTier
	for i := range tiers {
		if stake.PctOfAccount >= tiers[i].FromPct && (tier == nil || tiers[i].FromPct >= tier.FromPct) {
			tier, stake.Risk = &tiers[i], tiers[i].Risk
		}
	}
	return stake, tier
}

// staked is the template for a play costing cost, with the stop and exits of its stake tier, and
// the play's stake. The ladder keeps its shares of the position; only the distances change.
func (t Template) staked(cost float64) (Template, *Stake) {
	stake, tier := stakeOf(cost, t.AccountUSD, t.Stakes)
	if tier == nil {
		return t, stake
	}
	t.StopPct, t.RunnerGainPct = tier.StopPct, tier.RunnerGainPct
	ladder := make([]TemplateRung, len(t.Ladder))
	for i, rung := range t.Ladder {
		ladder[i] = rung
		if i < len(tier.GainPcts) {
			ladder[i].GainPct = tier.GainPcts[i]
		}
	}
	t.Ladder = ladder
	return t, stake
}

// account is what the plays account is worth right now: the paper account's equity, or the
// rulebook's bankroll when no account is connected.
func (s *Service) account(now time.Time) float64 {
	if s.Funds == nil {
		return s.Store.Rules().BankrollUSD
	}
	return s.Funds(now).EquityUSD
}

// template is the rulebook's play template sized against the account: its budget held under the
// play cap, so a desk neither picks a contract nor sizes a position the cap would refuse, and the
// account it measures each play's stake against.
func (s *Service) template(rules Rules, now time.Time) Template {
	t := rules.Template
	t.AccountUSD = s.account(now)
	t.BudgetUSD = math.Min(t.BudgetUSD, t.AccountUSD*MAX_PLAY_PCT/PERCENT)
	return t
}
