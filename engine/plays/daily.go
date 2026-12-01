package plays

import (
	"cmp"
	"math"
	"slices"
	"time"
	_ "time/tzdata" // New York days resolve the same on Windows, Linux and bare containers
)

const (
	DAILY_ROUTE = "GET /api/plays/daily"
	DAILY_ZONE  = "America/New_York" // a day here is a New York calendar day, weekends included
	DAILY_DAY   = "2006-01-02"
	DAILY_BASIS = "paper"
)

// DailyPlay is one play as a day shows it: what it cost, and what it made or lost on that day.
type DailyPlay struct {
	ID       string    `json:"id"`
	Title    string    `json:"title"`
	FoundBy  string    `json:"found_by,omitempty"`
	Category string    `json:"category,omitempty"`
	OpenedAt time.Time `json:"opened_at,omitzero"`
	ClosedAt time.Time `json:"closed_at,omitzero"`
	Qty      float64   `json:"qty"`
	Entry    float64   `json:"entry"`
	CostUSD  float64   `json:"cost_usd"`
	Opened   bool      `json:"opened"`            // the entry filled on this day
	Closed   bool      `json:"closed"`            // the trade closed on this day
	Sold     bool      `json:"sold"`              // part of it was sold on this day, before the close
	PnLUSD   float64   `json:"pnl_usd"`           // realized on this day; in the open list, realized so far
	PnLPct   float64   `json:"pnl_pct,omitempty"` // the whole trade, once it closed
	TradeUSD float64   `json:"trade_usd"`         // the whole trade's dollars, on the line of the day it closed
	Reason   string    `json:"reason,omitempty"`  // why it closed
}

// DailyDay is one New York day: what opened, what closed, and the dollars realized on it.
type DailyDay struct {
	Date        string      `json:"date"`
	Opened      int         `json:"opened"`
	Closed      int         `json:"closed"`
	Wins        int         `json:"wins"`
	Losses      int         `json:"losses"`
	RealizedUSD float64     `json:"realized_usd"`
	RunningUSD  float64     `json:"running_usd"` // every day up to and including this one
	Plays       []DailyPlay `json:"plays"`
}

// Daily is the paper record by day, newest first. It reads the plays' own fills and results, so each
// play's dollars are the ones the scoreboard sums. It holds every traded play; the scoreboard holds
// only the plays a desk found, so the two totals differ by the hand-made ones.
type Daily struct {
	At          time.Time   `json:"at"`
	Zone        string      `json:"zone"`
	Basis       string      `json:"basis"`
	RealizedUSD float64     `json:"realized_usd"`
	OpenCostUSD float64     `json:"open_cost_usd"`
	Closed      int         `json:"closed"`
	Wins        int         `json:"wins"`
	Losses      int         `json:"losses"`
	Open        []DailyPlay `json:"open"`
	Days        []DailyDay  `json:"days"`
}

// BuildDaily groups every traded play by the New York day its money moved. A rung sold on Tuesday
// counts on Tuesday; the close counts what the rungs before it had not already counted.
func BuildDaily(all []Play, now time.Time) Daily {
	// The zone data is built in (the import above); should it ever fail, the answer names the zone it used.
	zone, err := time.LoadLocation(DAILY_ZONE)
	if err != nil {
		zone = time.UTC
	}
	out := Daily{At: now.UTC(), Zone: zone.String(), Basis: DAILY_BASIS, Open: []DailyPlay{}, Days: []DailyDay{}}
	days := make(map[string]*DailyDay)
	// row returns the play's line on the day of at, making the day and the line on first use.
	row := func(at time.Time, base DailyPlay) (*DailyDay, *DailyPlay) {
		date := at.In(zone).Format(DAILY_DAY)
		day := days[date]
		if day == nil {
			day = &DailyDay{Date: date}
			days[date] = day
		}
		for i := range day.Plays {
			if day.Plays[i].ID == base.ID {
				return day, &day.Plays[i]
			}
		}
		day.Plays = append(day.Plays, base)
		return day, &day.Plays[len(day.Plays)-1]
	}

	for _, p := range all {
		void := p.Result != nil && p.Result.Reason == REASON_VOID
		if p.Status == STATUS_DRAFT || void || (p.Filled == nil && p.ArmedAt.IsZero() && p.Result == nil) {
			continue
		}
		// On paper, arming is the entry: it fills whole, at its limit (Service.paper). A play armed before
		// fills were recorded has no Filled, so its armed time and expected cost stand in, as in record().
		base := DailyPlay{ID: p.ID, Title: p.Title, FoundBy: p.FoundBy, Category: p.Category,
			OpenedAt: p.ArmedAt, Qty: p.Qty, Entry: p.Entry, CostUSD: p.Qty * p.Entry * p.Multiplier()}
		if p.Filled != nil {
			base.OpenedAt, base.Qty, base.Entry, base.CostUSD = p.Filled.At, p.Filled.Qty, p.Filled.Price, p.Filled.AmountUSD
		}
		if !base.OpenedAt.IsZero() {
			day, line := row(base.OpenedAt, base)
			line.Opened = true
			day.Opened++
		}
		// The close line repeats the whole trade's P&L, so it is taken out of the rungs here.
		rungs := p.Fills
		if p.Result != nil {
			rungs = slices.DeleteFunc(slices.Clone(p.Fills), func(f Fill) bool { return f.At.Equal(p.Result.At) })
		}
		sold := 0.0
		for _, f := range rungs {
			day, line := row(f.At, base)
			line.Sold = true
			line.PnLUSD += f.PnLUSD
			day.RealizedUSD += f.PnLUSD
			sold += f.PnLUSD
		}
		if p.Result == nil {
			base.PnLUSD = math.Round(sold*CENT) / CENT
			out.Open = append(out.Open, base)
			out.OpenCostUSD += base.CostUSD
			continue
		}
		day, line := row(p.Result.At, base)
		line.Closed, line.ClosedAt, line.PnLPct, line.Reason = true, p.Result.At, p.Result.PnLPct, p.Result.Reason
		line.TradeUSD = math.Round(p.Result.PnLUSD*CENT) / CENT
		line.PnLUSD += p.Result.PnLUSD - sold
		day.RealizedUSD += p.Result.PnLUSD - sold
		day.Closed++
		out.Closed++
		if p.Result.PnLUSD > 0 {
			day.Wins++
			out.Wins++
		}
		if p.Result.PnLUSD < 0 {
			day.Losses++
			out.Losses++
		}
	}

	for _, day := range days {
		out.Days = append(out.Days, *day)
	}
	slices.SortFunc(out.Days, func(a, b DailyDay) int { return cmp.Compare(a.Date, b.Date) })
	for i := range out.Days {
		day := &out.Days[i]
		out.RealizedUSD += day.RealizedUSD
		day.RealizedUSD = math.Round(day.RealizedUSD*CENT) / CENT
		day.RunningUSD = math.Round(out.RealizedUSD*CENT) / CENT
		slices.SortFunc(day.Plays, func(a, b DailyPlay) int { return cmp.Compare(a.ID, b.ID) })
		for j := range day.Plays {
			day.Plays[j].PnLUSD = math.Round(day.Plays[j].PnLUSD*CENT) / CENT
		}
	}
	slices.Reverse(out.Days)
	slices.SortFunc(out.Open, func(a, b DailyPlay) int { return cmp.Compare(a.ID, b.ID) })
	out.RealizedUSD = math.Round(out.RealizedUSD*CENT) / CENT
	out.OpenCostUSD = math.Round(out.OpenCostUSD*CENT) / CENT
	return out
}
