package plays

import "testing"

const (
	TEST_ACCOUNT_USD = 1000.0
	TEST_SMALL_BUY   = 20.0  // 2% of the account: low risk
	TEST_MIDDLE_BUY  = 50.0  // 5%: medium
	TEST_BIG_BUY     = 100.0 // 10%, the cap: high
)

// The bigger a play is against the account, the tighter its stop and the sooner its exits.
func TestABiggerStakeExitsTighter(t *testing.T) {
	c := Contract{Symbol: "NVDA", Market: MARKET_OPTION, Right: RIGHT_CALL, Strike: 150, Expiry: "2026-12-18"}
	m := Market{Spot: 148, Bid: 0.09, Ask: 0.11, IV: 0.5}
	draft := func(budget float64) Play {
		tpl := DOGSRules().Template
		tpl.AccountUSD, tpl.BudgetUSD = TEST_ACCOUNT_USD, budget
		return Draft(c, m, tpl, TEST_NOW)
	}
	cases := []struct {
		budget          float64
		risk            string
		stop, firstExit float64
	}{
		{TEST_SMALL_BUY, RISK_LOW, 0.05, 0.20},
		{TEST_MIDDLE_BUY, RISK_MEDIUM, 0.07, 0.14}, // stop 35% under 0.10 rounds to 0.07 (0.065)
		{TEST_BIG_BUY, RISK_HIGH, 0.08, 0.12},      // stop 25% under 0.10 rounds to 0.08 (0.075)
	}
	for _, want := range cases {
		p := draft(want.budget)
		if p.Stake == nil || p.Stake.Risk != want.risk {
			t.Fatalf("budget $%g: stake %+v, want risk %s", want.budget, p.Stake, want.risk)
		}
		if p.Stop != want.stop || p.Ladder[0].Price != want.firstExit {
			t.Errorf("%s risk: stop %g and first exit %g, want %g and %g", want.risk, p.Stop, p.Ladder[0].Price, want.stop, want.firstExit)
		}
	}
	// No account to measure against: the template's own bracket, and no stake.
	if p := Draft(c, m, DOGSRules().Template, TEST_NOW); p.Stake != nil || p.Ladder[0].Price != 0.20 {
		t.Errorf("no account: stake %+v, first exit %g", p.Stake, p.Ladder[0].Price)
	}
	// A saved rulebook from before stakes gets the default tiers.
	old := DOGSRules()
	old.Template.Stakes = nil
	if got := len(old.merged().Template.Stakes); got != len(DefaultStakes()) {
		t.Errorf("merged rulebook has %d stake tiers", got)
	}
}
