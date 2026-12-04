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
)

// playCap is the most one play may cost right now: MAX_PLAY_PCT of the account's equity.
func (s *Service) playCap(now time.Time) float64 {
	funds := Funds{EquityUSD: s.Store.Rules().BankrollUSD}
	if s.Funds != nil {
		funds = s.Funds(now)
	}
	return funds.EquityUSD * MAX_PLAY_PCT / PERCENT
}

// template is the rulebook's play template with its budget held under the play cap, so a desk
// neither picks a contract nor sizes a position the cap would refuse.
func (s *Service) template(rules Rules, now time.Time) Template {
	t := rules.Template
	t.BudgetUSD = math.Min(t.BudgetUSD, s.playCap(now))
	return t
}
