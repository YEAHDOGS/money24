package plays

import (
	"math"
	"time"

	"github.com/YEAHDOGS/money24/engine/calendar"
)

// The money plan's estimates. The brokers Money 24 plans for (Robinhood, Webull, Alpaca) charge no
// commission to buy or sell stocks and options; what is left are the regulators' fees on a sale, passed on
// a few cents at a time, and taxes on the gain. Both are estimates: the page says so.
const (
	// Regulatory fees on selling an option (the FINRA trading activity fee and the options regulatory
	// fee), rounded up to stay on the safe side.
	OPTION_SELL_FEE_PER_CONTRACT = 0.04
	// On selling shares: the SEC's fee on the proceeds and FINRA's per-share fee, rounded up.
	STOCK_SELL_FEE_PCT       = 0.003
	STOCK_SELL_FEE_PER_SHARE = 0.0002
	// Short-term gains are taxed as income. A middle US bracket, until the account says otherwise.
	TAX_ESTIMATE_PCT = 24

	UNIT_CONTRACT = "contract"
	UNIT_SHARE    = "share"
	UNIT_COIN     = "coin"
	ENTRY_FILLED  = "filled"

	PLAN_EXIT       = "exit"
	PLAN_RUNNER     = "runner"
	PLAN_RUNNER_OUT = "runner_open" // a runner with no target rides to the stop or the clock
	PLAN_STOP       = "stop"
)

// PlanExit is one sale in the plan: how many, at what price, and the dollars back after fees.
type PlanExit struct {
	Kind     string  `json:"kind"`
	N        int     `json:"n,omitempty"` // exit 1, 2, ...
	Qty      float64 `json:"qty"`
	Price    float64 `json:"price"`
	GrossUSD float64 `json:"gross_usd"`
	FeesUSD  float64 `json:"fees_usd"`
	NetUSD   float64 `json:"net_usd"`
}

// MoneyPlan is what a play does with the account's money, in order: what goes out to enter, what comes
// back at each exit after fees, what comes back at the stop, when the sale money settles, and the tax on
// a gain. The page reads it out in plain words; every dollar figure is worked out here.
type MoneyPlan struct {
	Market       string     `json:"market"`
	Unit         string     `json:"unit"`
	Qty          float64    `json:"qty"`
	Multiplier   float64    `json:"multiplier"`
	EntryPrice   float64    `json:"entry_price"`
	EntryKind    string     `json:"entry_kind"` // limit, time or filled
	EntryAt      time.Time  `json:"entry_at,omitzero"`
	EntryUntil   time.Time  `json:"entry_until,omitzero"` // a limit order lapses then
	CostUSD      float64    `json:"cost_usd"`
	FeesInUSD    float64    `json:"fees_in_usd"`
	InUSD        float64    `json:"in_usd"` // out of the account to enter
	Exits        []PlanExit `json:"exits"`
	Stop         PlanExit   `json:"stop"`
	ExitBy       time.Time  `json:"exit_by,omitzero"`
	BackUSD      float64    `json:"back_usd"`      // back into the account when every exit fills
	BackStopUSD  float64    `json:"back_stop_usd"` // back when the stop sells everything
	GainUSD      float64    `json:"gain_usd"`
	LossUSD      float64    `json:"loss_usd"`
	WorstUSD     float64    `json:"worst_usd"` // nothing comes back: a gap through the stop, a halt
	FeesIncluded bool       `json:"fees_included,omitempty"`
	SettleAt     time.Time  `json:"settle_at,omitzero"` // when sale money can be traded again; zero: at once
	TaxPct       float64    `json:"tax_pct"`
	TaxUSD       float64    `json:"tax_usd"`
	KeepUSD      float64    `json:"keep_usd"` // the gain after the tax estimate
}

// sellFees is the regulators' cut of one sale, by what is sold. A coin's fee is already in its prices.
func sellFees(p Play, qty, price float64) float64 {
	switch p.Contract.Market {
	case MARKET_OPTION:
		return qty * OPTION_SELL_FEE_PER_CONTRACT
	case MARKET_CRYPTO:
		return 0
	}
	return qty*price*STOCK_SELL_FEE_PCT/PERCENT + qty*STOCK_SELL_FEE_PER_SHARE
}

// sale is one exit at its price, with the dollars back after fees.
func sale(p Play, kind string, n int, qty, price float64) PlanExit {
	gross := qty * price * p.Multiplier()
	fees := sellFees(p, qty, price)
	return PlanExit{Kind: kind, N: n, Qty: qty, Price: price, GrossUSD: cents(gross), FeesUSD: cents(fees), NetUSD: cents(gross - fees)}
}

func cents(v float64) float64 { return math.Round(v*CENT) / CENT }

// moneyPlan works out the play's money plan.
func moneyPlan(p Play) MoneyPlan {
	plan := MoneyPlan{Market: p.Contract.Market, Unit: UNIT_SHARE, Qty: p.Qty, Multiplier: p.Multiplier(), EntryPrice: p.Entry,
		ExitBy: p.Failsafes.ExitBy, TaxPct: TAX_ESTIMATE_PCT, FeesIncluded: p.Contract.Market == MARKET_CRYPTO}
	switch p.Contract.Market {
	case MARKET_OPTION:
		plan.Unit = UNIT_CONTRACT
	case MARKET_CRYPTO:
		plan.Unit = UNIT_COIN
	}

	plan.EntryKind, plan.EntryAt = ENTRY_LIMIT, p.ExpectedEntryAt
	switch {
	case p.Filled != nil:
		plan.EntryKind, plan.EntryAt, plan.EntryPrice, plan.Qty = ENTRY_FILLED, p.Filled.At, p.Filled.Price, p.Filled.Qty
	case p.EntryOrder != nil && p.EntryOrder.Kind == ENTRY_TIME:
		plan.EntryKind = ENTRY_TIME
	case p.EntryOrder != nil:
		plan.EntryUntil = p.EntryOrder.Until
	}
	plan.CostUSD = cents(plan.EntryPrice * plan.Qty * plan.Multiplier)
	plan.InUSD = cents(plan.CostUSD + plan.FeesInUSD)

	// Every rung, then the runner: at its target, or, with none, valued at the last rung's price it rides past.
	last := p.Entry
	for i, r := range p.Ladder {
		if r.Qty <= 0 || r.Price <= 0 {
			continue
		}
		plan.Exits = append(plan.Exits, sale(p, PLAN_EXIT, i+1, r.Qty, r.Price))
		last = r.Price
	}
	if p.Runner.Qty > 0 {
		kind, at := PLAN_RUNNER, p.Runner.Target
		if at <= 0 {
			kind, at = PLAN_RUNNER_OUT, last
		}
		plan.Exits = append(plan.Exits, sale(p, kind, 0, p.Runner.Qty, at))
	}
	plan.Stop = sale(p, PLAN_STOP, 0, plan.Qty, p.Stop)

	for _, e := range plan.Exits {
		plan.BackUSD += e.NetUSD
	}
	plan.BackUSD = cents(plan.BackUSD)
	plan.BackStopUSD = plan.Stop.NetUSD
	plan.GainUSD = cents(plan.BackUSD - plan.InUSD)
	plan.LossUSD = cents(plan.InUSD - plan.BackStopUSD)
	plan.WorstUSD = plan.InUSD
	if plan.GainUSD > 0 {
		plan.TaxUSD = cents(plan.GainUSD * TAX_ESTIMATE_PCT / PERCENT)
	}
	plan.KeepUSD = cents(plan.GainUSD - plan.TaxUSD)

	// Stocks and options settle the next trading day (T+1): a cash account can trade the sale money then.
	if p.Contract.Market != MARKET_CRYPTO && !plan.ExitBy.IsZero() {
		plan.SettleAt = calendar.NextSettlement(plan.ExitBy)
	}
	return plan
}
