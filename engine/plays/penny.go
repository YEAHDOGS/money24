package plays

import (
	"context"
	"fmt"
	"log"
	"math"
	"strings"
	"time"

	"github.com/YEAHDOGS/money24/engine/market"
)

const (
	// The penny desk buys cheap lottery tickets the way a person picks them: a name everybody trades,
	// whose daily RSI has just broken out, and an out-of-the-money contract a few days from expiry
	// that costs cents. The stake is a sliver of the account, so the stake itself is the risk and the
	// exits are the template's wide ones. Most such contracts expire worthless: the desk is here to
	// measure whether the few that pay cover the many that do not.
	PENNY_TIMEOUT       = 2 * time.Minute
	PENNY_DEFAULT_EVERY = 15 * time.Minute
	PENNY_EXPIRIES      = 2 // expiries read per name once its RSI has broken
	FOUND_BY_PENNY      = "penny"
	PENNY_CATEGORY      = "Penny breakout"
	PENNY_SOURCE        = "Daily candles and option chains"
	PENNY_THEME_PREFIX  = "penny:"
	PENNY_LOG_PREFIX    = "penny desk: "
	BREAK_UP            = "up"
	BREAK_DOWN          = "down"

	WHY_PENNY_CANDLES     = "candles: %v"
	WHY_PENNY_NO_BREAK    = "daily RSI %.0f: no break up through %.0f or down through %.0f in the last %d sessions"
	WHY_PENNY_NO_CONTRACT = "RSI broke %s (%.0f), but no %s %g%% to %g%% out of the money asks $%.2f or less on a %.0f%% spread"
	WHY_PENNY_DAY_FULL    = "%d penny plays opened today, the most the rulebook allows"
	WHY_PENNY_OPEN_FULL   = "%d penny plays are running, the most the rulebook allows"
	WHY_PENNY_DAY_LOSS    = "penny plays closed today lost $%.2f, past the $%.2f pause"
	WHY_PENNY_PICKED      = "RSI broke %s (%.0f): %s at %.2f, %.1f%% out of the money"
	EVIDENCE_PENNY_RSI    = "Daily RSI(14) broke %s through %.0f within the last %d sessions: now %.0f"
	EVIDENCE_PENNY_OI     = "%d contracts open on this strike, %d traded today"
	THESIS_PENNY          = "%s is one of the most traded names and its daily RSI just broke %s (%.0f). This contract is %.1f%% out of the money and asks $%.2f: a small stake that pays many times over on a big move, and is lost on anything less. Most contracts like it expire worthless."
)

// PENNY_BREAKS are the rules the desk trades through by design, each written on the play as broken:
// it buys cents-cheap contracts far from the money, days from expiry, on wide spreads.
var PENNY_BREAKS = map[string]bool{RULE_LOTTO: true, RULE_TIME: true, RULE_LIQUIDITY: true}

// PennyRules is the penny desk's part of the rulebook.
type PennyRules struct {
	On           bool     `json:"on"`
	Symbols      []string `json:"symbols"`       // the popular names it reads
	EveryMinutes int      `json:"every_minutes"` // how often it looks during the session
	RSIUp        float64  `json:"rsi_up"`        // daily RSI(14) crossing up through this is a breakout: calls
	RSIDown      float64  `json:"rsi_down"`      // crossing down through this is a breakdown: puts
	BreakDays    int      `json:"break_days"`    // the cross happened within this many sessions and still holds
	MinDays      int      `json:"min_days"`      // days to expiry, at least
	MaxDays      int      `json:"max_days"`      // and at most
	MinOTMPct    float64  `json:"min_otm_pct"`   // the strike is at least this far out of the money
	MaxOTMPct    float64  `json:"max_otm_pct"`   // and at most this far
	MaxPremium   float64  `json:"max_premium"`   // the most the contract may ask, in dollars a share
	MinBid       float64  `json:"min_bid"`       // the least it must bid: there is somebody to sell to
	MaxSpreadPct float64  `json:"max_spread_pct"`
	MinOpenInt   int      `json:"min_open_interest"` // contracts open, or traded today, on the strike
	StakePct     float64  `json:"stake_pct"`         // each play's share of the account: small, so it is a low-risk stake
	StopPct      float64  `json:"stop_pct"`          // wide: the stop has to sit under a penny contract's bid
	OpenWaitMin  int      `json:"open_wait_min"`
	CloseWaitMin int      `json:"close_wait_min"`
	MaxPerDay    int      `json:"max_per_day"`
	MaxOpen      int      `json:"max_open"`
	// MaxDayLossUSD pauses the desk for the day once penny plays closed today have lost this much. 0 never pauses.
	MaxDayLossUSD float64 `json:"max_day_loss_usd"`
}

// DefaultPenny is how the penny desk runs until the rulebook says otherwise.
func DefaultPenny() *PennyRules {
	return &PennyRules{On: true, Symbols: []string{"NVDA", "TSLA", "AAPL", "AMD", "META", "AMZN", "MSFT", "GOOGL", "PLTR", "CRWD", "PANW",
		"NFLX", "AVGO", "MU", "INTC", "SMCI", "COIN", "HOOD", "SOFI", "MSTR", "UBER", "BA", "DIS", "F", "RIVN", "NIO"},
		EveryMinutes: 15, RSIUp: 60, RSIDown: 40, BreakDays: 3, MinDays: 1, MaxDays: 9, MinOTMPct: 2, MaxOTMPct: 15,
		MaxPremium: 0.30, MinBid: 0.03, MaxSpreadPct: 40, MinOpenInt: 100, StakePct: 2, StopPct: 70,
		OpenWaitMin: 15, CloseWaitMin: 15, MaxPerDay: 4, MaxOpen: 6, MaxDayLossUSD: 40}
}

// pennyPick is one cheap contract on a name whose RSI just broke.
type pennyPick struct {
	Symbol string
	Right  string
	Expiry string
	Row    market.OptionRow
	OTMPct float64
	RSI    float64
	Broke  string // BREAK_UP or BREAK_DOWN
}

func (p pennyPick) label() string {
	return fmt.Sprintf("%s %g%s %s", p.Symbol, p.Row.Strike, p.Right, p.Expiry)
}

// rsiBreak says which way the daily RSI broke within the last BreakDays sessions, and the RSI now.
// It broke up when it is at or over RSIUp now and was under it on one of those sessions.
func rsiBreak(closes []float64, f PennyRules) (string, float64) {
	now := rsi(closes, RSI_PERIOD)
	if now == 0 {
		return "", 0
	}
	for back := 1; back <= f.BreakDays && back < len(closes); back++ {
		was := rsi(closes[:len(closes)-back], RSI_PERIOD)
		switch {
		case was == 0:
			return "", now
		case now >= f.RSIUp && was < f.RSIUp:
			return BREAK_UP, now
		case now <= f.RSIDown && was > f.RSIDown:
			return BREAK_DOWN, now
		}
	}
	return "", now
}

// pennyRow is the cheapest way onto the break: the strike nearest the money that is still out of it
// by the desk's band, asks no more than maxAsk and has somebody on both sides.
func pennyRow(rows []market.OptionRow, spot float64, call bool, maxAsk float64, f PennyRules) (market.OptionRow, float64, bool) {
	var best market.OptionRow
	bestOTM := math.Inf(1)
	for _, row := range rows {
		otm := (row.Strike/spot - 1) * PERCENT
		if !call {
			otm = -otm
		}
		if otm < f.MinOTMPct || otm > f.MaxOTMPct || otm >= bestOTM {
			continue
		}
		// Yahoo's open interest is a day old and sometimes blank: today's volume shows a market as well.
		if row.Bid < f.MinBid || row.Ask < row.Bid || row.Ask > maxAsk || max(row.OpenInterest, row.Volume) < f.MinOpenInt {
			continue
		}
		if (row.Ask-row.Bid)/row.Ask*PERCENT > f.MaxSpreadPct {
			continue
		}
		best, bestOTM = row, otm
	}
	return best, bestOTM, !math.IsInf(bestOTM, 1)
}

// pennyFind reads one name: its daily RSI, and when that just broke, the cheap contract on the break.
func (s *Service) pennyFind(ctx context.Context, symbol string, f PennyRules, maxAsk float64, now time.Time) (pennyPick, string) {
	chart, err := s.Resolver.Market.Chart(ctx, symbol, CHART_RANGE, CHART_INTERVAL)
	if err != nil {
		return pennyPick{}, fmt.Sprintf(WHY_PENNY_CANDLES, err)
	}
	closes := make([]float64, 0, len(chart.Candles))
	for _, k := range chart.Candles {
		closes = append(closes, k.C)
	}
	broke, rsiNow := rsiBreak(closes, f)
	if broke == "" {
		return pennyPick{}, fmt.Sprintf(WHY_PENNY_NO_BREAK, rsiNow, f.RSIUp, f.RSIDown, f.BreakDays)
	}
	pick := pennyPick{Symbol: symbol, Right: RIGHT_CALL, RSI: rsiNow, Broke: broke}
	if broke == BREAK_DOWN {
		pick.Right = RIGHT_PUT
	}
	near, err := s.Resolver.Market.Chain(ctx, symbol, 0)
	if err != nil {
		return pennyPick{}, fmt.Sprintf(WHY_FLOW_CHAIN, err)
	}
	read := 0
	for _, e := range near.Expiries {
		days := float64(e-now.Unix()) / DAY_SECONDS
		if days < float64(f.MinDays) || days > float64(f.MaxDays) || read >= PENNY_EXPIRIES {
			continue
		}
		read++
		time.Sleep(FLOW_REQUEST_GAP)
		chain, err := s.Resolver.Market.Chain(ctx, symbol, e)
		if err != nil || chain.Spot <= 0 {
			continue
		}
		rows := chain.Calls
		if pick.Right == RIGHT_PUT {
			rows = chain.Puts
		}
		row, otm, ok := pennyRow(rows, chain.Spot, pick.Right == RIGHT_CALL, maxAsk, f)
		if !ok {
			continue
		}
		pick.Row, pick.OTMPct, pick.Expiry = row, otm, time.Unix(chain.Expiry, 0).UTC().Format(market.EXPIRY_LAYOUT)
		return pick, ""
	}
	if read == 0 {
		return pennyPick{}, fmt.Sprintf(WHY_FLOW_NO_EXPIRY, f.MinDays, f.MaxDays)
	}
	side := map[string]string{RIGHT_CALL: SIDE_CALLS, RIGHT_PUT: SIDE_PUTS}[pick.Right]
	return pennyPick{}, fmt.Sprintf(WHY_PENNY_NO_CONTRACT, broke, rsiNow, side, f.MinOTMPct, f.MaxOTMPct, maxAsk, f.MaxSpreadPct)
}

// openPenny drafts the play for one pick at the ask and trades it, unless a rule other than the
// ones the desk breaks by design blocks it.
func (s *Service) openPenny(ctx context.Context, pick pennyPick, rules Rules, now time.Time) (Play, string, string) {
	f := rules.Penny
	c := Contract{Symbol: pick.Symbol, Market: MARKET_OPTION, Right: pick.Right, Strike: pick.Row.Strike, Expiry: pick.Expiry}
	t := s.template(rules, now)
	t.BudgetUSD, t.StopPct = math.Min(t.BudgetUSD, t.AccountUSD*f.StakePct/PERCENT), f.StopPct
	m := s.Resolver.Snapshot(ctx, c, now)
	p := Draft(c, m, t, now)
	if m.Ask <= 0 || p.Entry <= 0 {
		return Play{}, FINDER_SKIPPED, WHY_ENTRY_QUOTE
	}
	// Nobody sells a penny contract at its mid: the desk pays the ask, and the bracket moves with it.
	p.lift(m.Ask)
	p.Stake, _ = stakeOf(p.Entry*p.Qty*p.Multiplier(), t.AccountUSD, t.Stakes)
	p.ID, p.FoundBy, p.Category, p.Theme = NewID(now), FOUND_BY_PENNY, PENNY_CATEGORY, PENNY_THEME_PREFIX+pick.Symbol
	p.Thesis = fmt.Sprintf(THESIS_PENNY, pick.Symbol, pick.Broke, pick.RSI, pick.OTMPct, m.Ask)
	level := f.RSIUp
	if pick.Broke == BREAK_DOWN {
		level = f.RSIDown
	}
	p.Evidence = append(p.Evidence,
		Evidence{Kind: EV_TECHNICAL, Stance: STANCE_FOR, Source: PENNY_SOURCE, Verified: true, At: now.UTC(), Value: pick.RSI,
			Label: fmt.Sprintf(EVIDENCE_PENNY_RSI, pick.Broke, level, f.BreakDays, pick.RSI)},
		Evidence{Kind: EV_INTEREST, Stance: STANCE_FOR, Source: PENNY_SOURCE, Verified: true, At: now.UTC(), Value: float64(pick.Row.OpenInterest),
			Label: fmt.Sprintf(EVIDENCE_PENNY_OI, pick.Row.OpenInterest, pick.Row.Volume)})
	if err := s.Store.Save(p); err != nil {
		return Play{}, FINDER_SKIPPED, err.Error()
	}
	blocked := []string{}
	for _, check := range Build(p, rules, Book{Others: s.Store.Plays(), Now: now}).Checks {
		if check.Status == CHECK_FAIL && !PENNY_BREAKS[check.ID] {
			blocked = append(blocked, check.ID)
		}
	}
	if len(blocked) > 0 {
		return p, FINDER_DRAFTED, WHY_BLOCKED + strings.Join(blocked, ", ")
	}
	armed, err := s.paper(p, now)
	if err != nil {
		return p, FINDER_DRAFTED, err.Error()
	}
	return armed, FINDER_OPENED, ""
}

// scanPenny runs one pass: every name whose RSI just broke gets its cheap contract, up to the day's
// and the desk's limits.
func (s *Service) scanPenny(ctx context.Context, now time.Time) FlowStatus {
	s.sync()
	rules := s.Store.Rules()
	f := rules.Penny
	every := PENNY_DEFAULT_EVERY
	if f != nil && f.EveryMinutes > 0 {
		every = time.Duration(f.EveryMinutes) * time.Minute
	}
	st := FlowStatus{At: now.UTC(), State: FINDER_LOOKING, Notes: []FlowNote{}, NextAt: now.Add(every).UTC(), EveryMs: every.Milliseconds()}
	if f == nil || !f.On || s.Resolver.Market == nil {
		st.State = FINDER_OFF
		return st
	}
	day := now.In(MARKET_TZ).Format(market.EXPIRY_LAYOUT)
	held, todays := map[string]bool{}, map[string]bool{}
	for _, p := range s.Store.Plays() {
		if p.FoundBy != FOUND_BY_PENNY {
			continue
		}
		if p.Status == STATUS_ARMED {
			held[p.Contract.Symbol] = true
			st.Open++
		}
		if p.CreatedAt.In(MARKET_TZ).Format(market.EXPIRY_LAYOUT) == day {
			todays[p.Contract.Symbol] = true
			st.Today++
		}
		if p.Result != nil && p.Result.At.In(MARKET_TZ).Format(market.EXPIRY_LAYOUT) == day {
			st.DayPnL += p.Result.PnLUSD
		}
	}
	switch {
	case !(FlowRules{OpenWaitMin: f.OpenWaitMin, CloseWaitMin: f.CloseWaitMin}).sessionOpen(now):
		st.State, st.Why = FINDER_CLOSED, WHY_FLOW_SESSION
	case f.MaxDayLossUSD > 0 && st.DayPnL <= -f.MaxDayLossUSD:
		st.State, st.Why = FINDER_PAUSED, fmt.Sprintf(WHY_PENNY_DAY_LOSS, -st.DayPnL, f.MaxDayLossUSD)
	}
	if st.State != FINDER_LOOKING {
		return st
	}
	// One contract has to fit inside the stake, or the play would not be the small bet it is meant to be.
	maxAsk := math.Min(f.MaxPremium, s.account(now)*f.StakePct/PERCENT/OPTION_MULT)
	for _, symbol := range f.Symbols {
		note := FlowNote{Symbol: symbol, Outcome: FINDER_SKIPPED}
		switch {
		case held[symbol]:
			note.Why = WHY_FLOW_HELD
		case todays[symbol]:
			note.Why = WHY_FLOW_TODAY
		case f.MaxPerDay > 0 && st.Today >= f.MaxPerDay:
			note.Why = fmt.Sprintf(WHY_PENNY_DAY_FULL, st.Today)
		case f.MaxOpen > 0 && st.Open >= f.MaxOpen:
			note.Why = fmt.Sprintf(WHY_PENNY_OPEN_FULL, st.Open)
		default:
			pick, why := s.pennyFind(ctx, symbol, *f, maxAsk, now)
			note.Why = why
			if why != "" {
				break
			}
			p, outcome, blocked := s.openPenny(ctx, pick, rules, now)
			note.Outcome, note.PlayID = outcome, p.ID
			note.Why = strings.TrimSuffix(fmt.Sprintf(WHY_PENNY_PICKED, pick.Broke, pick.RSI, pick.label(), pick.Row.Ask, pick.OTMPct)+"; "+blocked, "; ")
			if outcome != FINDER_SKIPPED {
				st.Today++
			}
			if outcome == FINDER_OPENED {
				st.Open++
			}
			log.Printf(PENNY_LOG_PREFIX+"%s %s %s", pick.label(), outcome, blocked)
		}
		st.Notes = append(st.Notes, note)
		if ctx.Err() != nil {
			break
		}
	}
	return st
}

// PennyStatus returns the penny desk's last pass, in the flow desk's shape.
func (s *Service) PennyStatus() FlowStatus {
	s.penny.mu.Lock()
	defer s.penny.mu.Unlock()
	return s.penny.last
}

// RunPenny looks for penny plays until ctx ends: once at the start, then as often as the rulebook says.
func (s *Service) RunPenny(ctx context.Context) {
	for {
		pass, cancel := context.WithTimeout(ctx, PENNY_TIMEOUT)
		st := s.scanPenny(pass, time.Now())
		cancel()
		s.penny.mu.Lock()
		s.penny.last = st
		s.penny.mu.Unlock()
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Duration(st.EveryMs) * time.Millisecond):
		}
	}
}
