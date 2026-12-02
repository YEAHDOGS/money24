package plays

import (
	"testing"
	"time"
)

func TestMoneyPlanCountsFeesSettlementAndTax(t *testing.T) {
	exitBy := time.Date(2026, 12, 10, 20, 0, 0, 0, time.UTC) // Thursday 3 PM New York
	p := Play{Contract: Contract{Symbol: "NVDA", Market: MARKET_OPTION, Right: RIGHT_CALL, Strike: 147, Expiry: "2026-12-11"},
		Qty: 2, Entry: 9.68, Stop: 4.84, Ladder: []Rung{{Qty: 1, Price: 19.36}}, Runner: Runner{Qty: 1, Target: 30},
		Failsafes: Failsafes{ExitBy: exitBy}}
	plan := moneyPlan(p)
	if plan.Unit != UNIT_CONTRACT || plan.InUSD != 1936 || plan.EntryKind != ENTRY_LIMIT {
		t.Fatalf("in %v %s by %s: want $1,936 for two contracts at a limit", plan.InUSD, plan.Unit, plan.EntryKind)
	}
	// 1 x 19.36 x 100 + 1 x 30 x 100, less 4 cents a contract sold.
	if len(plan.Exits) != 2 || plan.BackUSD != 4935.92 || plan.GainUSD != 2999.92 {
		t.Errorf("exits %+v, back %v, gain %v: want $4,935.92 back and $2,999.92 gained", plan.Exits, plan.BackUSD, plan.GainUSD)
	}
	if plan.BackStopUSD != 967.92 || plan.LossUSD != 968.08 || plan.WorstUSD != 1936 {
		t.Errorf("stop back %v, loss %v, worst %v", plan.BackStopUSD, plan.LossUSD, plan.WorstUSD)
	}
	if plan.TaxUSD != 719.98 || plan.KeepUSD != 2279.94 {
		t.Errorf("tax %v keep %v: want 24%% of the gain set aside", plan.TaxUSD, plan.KeepUSD)
	}
	want := time.Date(2026, 12, 11, 9, 30, 0, 0, MARKET_TZ) // Friday's open: T+1
	if !plan.SettleAt.Equal(want) {
		t.Errorf("settles %v, want %v", plan.SettleAt, want)
	}
}

func TestMoneyPlanForACoinHasFeesInItsPricesAndSettlesAtOnce(t *testing.T) {
	p, _ := coinPlay(TEST_WEEKDAY)
	plan := moneyPlan(p)
	if plan.Unit != UNIT_COIN || !plan.FeesIncluded || !plan.SettleAt.IsZero() || plan.Stop.FeesUSD != 0 {
		t.Errorf("plan %+v: a coin's fee is in its prices and its sale money is free at once", plan)
	}
	if plan.LossUSD <= 0 || plan.GainUSD <= 0 || plan.InUSD <= 0 {
		t.Errorf("in %v gain %v loss %v: want all three positive", plan.InUSD, plan.GainUSD, plan.LossUSD)
	}
}
