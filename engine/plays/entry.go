package plays

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/YEAHDOGS/money24/engine/calendar"
)

const (
	// A draft never sits with no way in. It waits on an entry order: a limit (enter when the ask comes
	// down to the entry price) or a time (enter when the expected entry arrives).
	ENTRY_LIMIT = "limit"
	ENTRY_TIME  = "time"
	// A limit order rests this long from the play's creation, then lapses: a find from yesterday's
	// tape is not today's trade. A time order rests until its expected exit.
	ENTRY_REST    = 24 * time.Hour
	ENTRY_EVERY   = 5 * time.Minute  // each pass reloads every waiting play's market, from a free feed
	ENTRY_TIMEOUT = 90 * time.Second // one pass over every waiting play
	ENTRY_WATCHED = 12               // the newest waiting plays a pass reloads; older ones wait their turn
	// A play a desk found pays the ask while it is within this percent of its limit: resting at the
	// mid, 21 of the first 28 found plays never filled because the ask ran from them.
	ENTRY_CHASE_PCT = 10.0

	WHY_ENTRY_LAPSED  = "The entry order lapsed: the price never came to the limit."
	WHY_ENTRY_CLOCK   = "Waiting for the expected entry time."
	WHY_ENTRY_SESSION = "The market is closed: the order rests until it opens."
	WHY_ENTRY_QUOTE   = "No ask to check the limit against."
	WHY_ENTRY_ABOVE   = "The ask %s is above the limit %s."
	WHY_ENTRY_BLOCKED = "The price is there, but a rule blocks it: %s."
	PRICE_FORMAT      = "%.2f"
)

// EntryOrder is how a draft gets in: the order it waits on, and what is keeping it out right now.
type EntryOrder struct {
	Kind      string    `json:"kind"`                // ENTRY_LIMIT or ENTRY_TIME
	Since     time.Time `json:"since"`               // when the order started resting
	Until     time.Time `json:"until"`               // when it lapses
	CheckedAt time.Time `json:"checked_at,omitzero"` // the last pass that looked at it
	Ask       float64   `json:"ask,omitempty"`       // the ask on that pass
	Why       string    `json:"why,omitempty"`       // what is keeping it out
	Lapsed    bool      `json:"lapsed,omitempty"`    // it never filled, and no longer waits
}

type entryDesk struct {
	mu   sync.Mutex
	last EntryStatus
}

// EntryStatus is the entry watcher's last pass.
type EntryStatus struct {
	At      time.Time `json:"at"`
	NextAt  time.Time `json:"next_at"`
	Waiting int       `json:"waiting"`
	Entered int       `json:"entered"`
	Lapsed  int       `json:"lapsed"`
}

// entryOrder is the order a draft waits on: by the clock when its entry was planned for later, by
// price otherwise.
func entryOrder(p Play, now time.Time) EntryOrder {
	if p.ScheduleMode == SCHEDULE_PLANNED && !p.ExpectedEntryAt.IsZero() {
		return EntryOrder{Kind: ENTRY_TIME, Since: now.UTC(), Until: p.ExpectedExitAt}
	}
	until := p.CreatedAt.Add(ENTRY_REST)
	if exit := p.Failsafes.ExitBy; !exit.IsZero() && exit.Before(until) {
		until = exit
	}
	return EntryOrder{Kind: ENTRY_LIMIT, Since: now.UTC(), Until: until.UTC()}
}

// marketOpen is whether the play's market trades right now: coins always, the rest in the stock session.
func marketOpen(p Play, now time.Time) bool {
	return p.Contract.Market == MARKET_CRYPTO || calendar.StocksOpen(now)
}

// withMarket puts a fresh snapshot on a play and rebuilds the evidence read from it, as Refresh does.
func withMarket(q *Play, m Market) {
	q.Market = &m
	if q.Contract.Market == MARKET_CRYPTO {
		return // a coin play's evidence is the breakout it was opened on, not the daily read below
	}
	kept := q.Evidence[:0]
	for _, e := range q.Evidence {
		if !e.Auto {
			kept = append(kept, e)
		}
	}
	q.Evidence = append(autoEvidence(m, q.Contract.Right != RIGHT_PUT), kept...)
}

// checkEntries runs one pass over every draft: each gets its entry order, and each order that is due
// (the ask at the limit, or the clock at the expected entry) is entered when no blocking rule fails.
func (s *Service) checkEntries(ctx context.Context, now time.Time) EntryStatus {
	st := EntryStatus{At: now.UTC(), NextAt: now.Add(ENTRY_EVERY).UTC()}
	drafts := slices.DeleteFunc(s.Store.Plays(), func(p Play) bool { return p.Status != STATUS_DRAFT })
	slices.SortFunc(drafts, func(a, b Play) int { return b.CreatedAt.Compare(a.CreatedAt) })
	watched := 0
	for _, p := range drafts {
		order := entryOrder(p, now)
		if p.EntryOrder != nil {
			order = *p.EntryOrder
		}
		if order.Lapsed {
			st.Lapsed++
			continue
		}
		before := p.Market
		due, why := s.entryDue(ctx, &p, &order, &watched, now)
		order.Why = why
		// Nothing new to say (a closed market, a full pass): the play file is left alone.
		if p.EntryOrder == nil || *p.EntryOrder != order || p.Market != before {
			market, lifted := p.Market, p
			s.Store.Update(p.ID, func(q *Play) {
				q.EntryOrder = &order
				q.Entry, q.Stop, q.StopsAfter, q.Ladder, q.Runner = lifted.Entry, lifted.Stop, lifted.StopsAfter, lifted.Ladder, lifted.Runner
				q.Locks = lifted.Locks
				if market != before {
					withMarket(q, *market)
				}
			})
		}
		if !due {
			if order.Lapsed {
				st.Lapsed++
			} else {
				st.Waiting++
			}
			continue
		}
		if _, err := s.paper(p, now); err != nil {
			s.Store.Update(p.ID, func(q *Play) { q.EntryOrder.Why = err.Error() })
			st.Waiting++
			continue
		}
		s.Store.Update(p.ID, func(q *Play) { q.EntryOrder = nil })
		st.Entered++
	}
	return st
}

// lift moves a waiting play's limit up to the ask and its whole bracket with it: the stop and every
// exit keep their distance from the entry in percent, so the play that trades is the play that was found.
func (p *Play) lift(ask float64) {
	ratio := ask / p.Entry
	scale := func(price float64) float64 {
		if p.Contract.Market == MARKET_CRYPTO {
			return price * ratio // a coin's price can be far under a cent
		}
		return math.Round(price*ratio*CENT) / CENT
	}
	p.Entry, p.Stop, p.Runner.Target = scale(p.Entry), scale(p.Stop), scale(p.Runner.Target)
	for i := range p.StopsAfter {
		p.StopsAfter[i] = scale(p.StopsAfter[i])
	}
	for i := range p.Ladder {
		p.Ladder[i].Price = scale(p.Ladder[i].Price)
	}
	for i := range p.Locks {
		p.Locks[i] = Lock{At: scale(p.Locks[i].At), Stop: scale(p.Locks[i].Stop)}
	}
}

// entryDue says whether a waiting play may be entered now, and when it may not, why. It reloads the
// play's market when a price has to be checked, and counts that against the pass's budget.
func (s *Service) entryDue(ctx context.Context, p *Play, order *EntryOrder, watched *int, now time.Time) (bool, string) {
	if !now.Before(order.Until) {
		order.Lapsed = true
		return false, WHY_ENTRY_LAPSED
	}
	if order.Kind == ENTRY_TIME && now.Before(p.ExpectedEntryAt) {
		return false, WHY_ENTRY_CLOCK
	}
	if !marketOpen(*p, now) {
		return false, WHY_ENTRY_SESSION
	}
	if *watched >= ENTRY_WATCHED {
		return false, order.Why
	}
	*watched++
	snapshot := s.Resolver.Snapshot
	if s.snapshot != nil {
		snapshot = s.snapshot
	}
	m := snapshot(ctx, p.Contract, now)
	withMarket(p, m) // p is the pass's own copy: the rules below read the fresh market
	order.CheckedAt, order.Ask = now.UTC(), m.Ask
	if order.Kind == ENTRY_LIMIT && m.Ask <= 0 {
		return false, WHY_ENTRY_QUOTE
	}
	if order.Kind == ENTRY_LIMIT && m.Ask > p.Entry {
		if p.FoundBy == "" || m.Ask > p.Entry*(1+ENTRY_CHASE_PCT/PERCENT) {
			return false, fmt.Sprintf(WHY_ENTRY_ABOVE, fmt.Sprintf(PRICE_FORMAT, m.Ask), fmt.Sprintf(PRICE_FORMAT, p.Entry))
		}
		p.lift(m.Ask)
	}
	// A play a desk found never trades through a block; one made by hand follows the rulebook in paper().
	if p.FoundBy == "" {
		return true, ""
	}
	blocked := []string{}
	for _, check := range Build(*p, s.Store.Rules(), Book{Others: s.Store.Plays(), Now: now}).Checks {
		if check.Status == CHECK_FAIL {
			blocked = append(blocked, check.ID)
		}
	}
	if len(blocked) > 0 {
		return false, fmt.Sprintf(WHY_ENTRY_BLOCKED, strings.Join(blocked, ", "))
	}
	return true, ""
}

// RunEntries works the waiting entry orders until ctx ends: once at the start, then every ENTRY_EVERY.
func (s *Service) RunEntries(ctx context.Context) {
	for {
		pass, cancel := context.WithTimeout(ctx, ENTRY_TIMEOUT)
		st := s.checkEntries(pass, time.Now())
		cancel()
		s.entries.mu.Lock()
		s.entries.last = st
		s.entries.mu.Unlock()
		select {
		case <-ctx.Done():
			return
		case <-time.After(ENTRY_EVERY):
		}
	}
}

// EntryStatus is the entry watcher's last pass.
func (s *Service) EntryStatus() EntryStatus {
	s.entries.mu.Lock()
	defer s.entries.mu.Unlock()
	return s.entries.last
}
