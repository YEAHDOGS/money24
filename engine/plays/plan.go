package plays

import (
	"fmt"
	"math"
	"strings"
	"time"
)

const (
	// No play trades without a full plan: why it is being made, where it gets in, where it loses,
	// where it sells, what protects a gain on the way, and what happens when the clock or the market
	// breaks. This is not a rule: nothing switches it off, and paper trades do not go through it.
	WHY_NO_PLAN = "no trade without a full plan. Missing: %s"
	// A hold longer than this needs a sideways exit; a shorter one ends on its time exit first.
	SIDEWAYS_NEEDED_AFTER = 24 * time.Hour
)

// Lock is a profit lock on a play: once the price has reached At, the stop is never under Stop again.
type Lock struct {
	At   float64 `json:"at"`
	Stop float64 `json:"stop"`
}

// TemplateLock makes a play's locks: once it is up GainPct, the stop keeps KeepPct of gain. A
// KeepPct of 0 is the entry: from there the play cannot lose.
type TemplateLock struct {
	GainPct float64 `json:"gain_pct"`
	KeepPct float64 `json:"keep_pct"`
}

// DefaultLocks protect a run that comes back: up a quarter and the play cannot lose, up 40% and it
// keeps 20%, up 70% and it keeps 40%. They exist because a call that ran from 9.68 to 14 with one
// exit at 19.36 came back under its entry with nothing sold.
func DefaultLocks() []TemplateLock {
	return []TemplateLock{{GainPct: 25, KeepPct: 0}, {GainPct: 40, KeepPct: 20}, {GainPct: 70, KeepPct: 40}}
}

// locksFor prices a template's locks from an entry. A lock that rounds to nothing (a contract worth
// a few cents has no room between its trigger and its stop) is left out.
func locksFor(entry float64, locks []TemplateLock, tick func(float64) float64) []Lock {
	out := []Lock{}
	for _, l := range locks {
		lock := Lock{At: tick(entry * (1 + l.GainPct/PERCENT)), Stop: tick(entry * (1 + l.KeepPct/PERCENT))}
		if lock.At > entry && lock.Stop < lock.At && (len(out) == 0 || lock.At > out[len(out)-1].At) {
			out = append(out, lock)
		}
	}
	return out
}

// planGaps is what a play's plan is missing, in words. Empty: the plan is whole.
func planGaps(p Play) []string {
	missing := []string{}
	if p.FoundBy != "" && strings.TrimSpace(p.Thesis) == "" {
		missing = append(missing, "the reason for the trade")
	}
	if p.Stop <= 0 || p.Stop >= p.Entry {
		missing = append(missing, "stop loss below the entry")
	}
	if len(p.Ladder) == 0 {
		missing = append(missing, "ladder exits")
	}
	if p.Runner.Qty > 0 && p.Runner.Target <= p.Entry {
		missing = append(missing, "runner target")
	}
	// A coin play's stop climbs its own ladder, tuned in the crypto backtest.
	if len(p.Locks) == 0 && p.Contract.Market != MARKET_CRYPTO {
		missing = append(missing, "profit locks")
	}
	f := p.Failsafes
	if f.ExitBy.IsZero() {
		missing = append(missing, "time exit")
	}
	if f.SidewaysMinutes <= 0 && f.ExitBy.Sub(p.CreatedAt) > SIDEWAYS_NEEDED_AFTER {
		missing = append(missing, "sideways exit")
	}
	if f.NoQuoteMinutes <= 0 {
		missing = append(missing, "glitch plan")
	}
	if f.GapPct <= 0 || strings.TrimSpace(f.Calamity) == "" {
		missing = append(missing, "calamity plan")
	}
	sold := p.Runner.Qty
	for _, x := range p.Ladder {
		sold += x.Qty
	}
	if p.Qty <= 0 || math.Abs(sold-p.Qty) > QTY_DUST {
		missing = append(missing, fmt.Sprintf("exits for every unit (%g of %g planned)", sold, p.Qty))
	}
	return missing
}
