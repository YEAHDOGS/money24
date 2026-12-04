package plays

import (
	"context"
	"testing"
	"time"

	"github.com/YEAHDOGS/money24/engine/signals"
)

const (
	TEST_JOURNAL_ID  = 11
	TEST_BIG_ACCOUNT = 1000000.0
)

// entryDesk is a service whose market answers with the ask the test sets, and whose runner takes every plan.
func entryService(t *testing.T, ask *float64) *Service {
	t.Helper()
	store, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := &Service{Store: store, Paper: func(signals.Signal, signals.Plan) (int64, error) { return TEST_JOURNAL_ID, nil }}
	// An account big enough that the play cap is not what these tests are about.
	s.Funds = func(time.Time) Funds { return Funds{EquityUSD: TEST_BIG_ACCOUNT, BuyingPowerUSD: TEST_BIG_ACCOUNT} }
	s.snapshot = func(_ context.Context, _ Contract, now time.Time) Market {
		return Market{Bid: *ask - 0.02, Ask: *ask, Last: *ask, Spot: *ask, Source: "test", At: now}
	}
	return s
}

func TestALimitEntryWaitsForTheAskThenEnters(t *testing.T) {
	p, _ := coinPlay(TEST_WEEKDAY)
	p.FoundBy = "" // made by hand: the rulebook decides in paper(), as it does for a press of the button
	ask := p.Entry * 1.05
	s := entryService(t, &ask)
	if err := s.Store.Save(p); err != nil {
		t.Fatal(err)
	}

	st := s.checkEntries(t.Context(), TEST_WEEKDAY.Add(time.Minute))
	waiting, _ := s.Store.Play(p.ID)
	if st.Waiting != 1 || st.Entered != 0 || waiting.Status != STATUS_DRAFT {
		t.Fatalf("pass %+v, status %s: an ask over the limit must keep the play waiting", st, waiting.Status)
	}
	order := waiting.EntryOrder
	if order == nil || order.Kind != ENTRY_LIMIT || order.Why == "" || order.Ask != ask || !order.Until.Equal(p.CreatedAt.Add(ENTRY_REST)) {
		t.Fatalf("order %+v: want a limit order resting a day, with the ask and the reason it waits", order)
	}

	ask = p.Entry
	st = s.checkEntries(t.Context(), TEST_WEEKDAY.Add(2*time.Minute))
	entered, _ := s.Store.Play(p.ID)
	if st.Entered != 1 || entered.Status != STATUS_ARMED || entered.EntryOrder != nil || entered.JournalID != TEST_JOURNAL_ID {
		t.Fatalf("pass %+v, play status %s order %+v: the ask at the limit must enter it", st, entered.Status, entered.EntryOrder)
	}
	if entered.Filled == nil || entered.Filled.Price != p.Entry {
		t.Errorf("filled %+v: want the limit price %g", entered.Filled, p.Entry)
	}
}

func TestALimitEntryLapsesAfterADay(t *testing.T) {
	p, _ := coinPlay(TEST_WEEKDAY)
	ask := p.Entry
	s := entryService(t, &ask)
	if err := s.Store.Save(p); err != nil {
		t.Fatal(err)
	}
	st := s.checkEntries(t.Context(), TEST_WEEKDAY.Add(ENTRY_REST))
	lapsed, _ := s.Store.Play(p.ID)
	if st.Lapsed != 1 || lapsed.Status != STATUS_DRAFT || lapsed.EntryOrder == nil || !lapsed.EntryOrder.Lapsed || lapsed.EntryOrder.Why != WHY_ENTRY_LAPSED {
		t.Fatalf("pass %+v, order %+v: a day-old order must lapse, not fill", st, lapsed.EntryOrder)
	}
	if again := s.checkEntries(t.Context(), TEST_WEEKDAY.Add(ENTRY_REST+time.Hour)); again.Lapsed != 1 || again.Entered != 0 {
		t.Errorf("pass %+v: a lapsed order stays lapsed", again)
	}
}

func TestATimeEntryWaitsForItsClock(t *testing.T) {
	p, _ := coinPlay(TEST_WEEKDAY)
	p.FoundBy = ""
	p.ScheduleMode, p.ExpectedEntryAt = SCHEDULE_PLANNED, TEST_WEEKDAY.Add(4*time.Hour)
	p.ExpectedExitAt = p.Failsafes.ExitBy
	ask := p.Entry * 2 // a time entry does not wait on the price
	s := entryService(t, &ask)
	if err := s.Store.Save(p); err != nil {
		t.Fatal(err)
	}
	st := s.checkEntries(t.Context(), TEST_WEEKDAY.Add(time.Hour))
	early, _ := s.Store.Play(p.ID)
	if st.Waiting != 1 || early.EntryOrder == nil || early.EntryOrder.Kind != ENTRY_TIME || early.EntryOrder.Why != WHY_ENTRY_CLOCK {
		t.Fatalf("pass %+v, order %+v: before its time a planned play waits on the clock", st, early.EntryOrder)
	}
	st = s.checkEntries(t.Context(), TEST_WEEKDAY.Add(4*time.Hour+time.Minute))
	if entered, _ := s.Store.Play(p.ID); st.Entered != 1 || entered.Status != STATUS_ARMED {
		t.Fatalf("pass %+v, status %s: at its time a planned play enters", st, entered.Status)
	}
}

func TestAFoundPlayNeverEntersThroughABlock(t *testing.T) {
	p, _ := coinPlay(TEST_WEEKDAY)
	ask := p.Entry
	s := entryService(t, &ask)
	p.Stop = p.Entry * 0.5 // a stop this far away risks more than the rulebook lets one play lose
	if err := s.Store.Save(p); err != nil {
		t.Fatal(err)
	}
	st := s.checkEntries(t.Context(), TEST_WEEKDAY.Add(time.Minute))
	held, _ := s.Store.Play(p.ID)
	if st.Entered != 0 || held.Status != STATUS_DRAFT || held.EntryOrder == nil || held.EntryOrder.Why == "" {
		t.Fatalf("pass %+v, status %s, order %+v: a blocked find must wait and say which rule holds it", st, held.Status, held.EntryOrder)
	}
}

// One play may never cost more than a tenth of the account, whoever made it and whatever the rules say.
func TestNoPlayCostsMoreThanATenthOfTheAccount(t *testing.T) {
	p, _ := coinPlay(TEST_WEEKDAY)
	ask := p.Entry
	s := entryService(t, &ask)
	if err := s.Store.Save(p); err != nil {
		t.Fatal(err)
	}
	cost := p.Qty * p.Entry * p.Multiplier()
	s.Funds = func(time.Time) Funds { return Funds{EquityUSD: cost * 5, BuyingPowerUSD: cost * 5} }
	if _, err := s.paper(p, TEST_WEEKDAY); err == nil {
		t.Fatalf("a play costing $%.2f entered a $%.2f account", cost, cost*5)
	}
	s.Funds = func(time.Time) Funds { return Funds{EquityUSD: cost * 10, BuyingPowerUSD: cost * 10} }
	if _, err := s.paper(p, TEST_WEEKDAY); err != nil {
		t.Fatalf("a play costing a tenth of the account was refused: %v", err)
	}
}

// A play a desk found pays the ask while it is close to its limit, instead of resting at the mid until it lapses.
func TestAFoundPlayPaysTheAskInsideItsBand(t *testing.T) {
	p, _ := coinPlay(TEST_WEEKDAY)
	limit := p.Entry
	ask := limit * 1.2
	s := entryService(t, &ask)
	if err := s.Store.Save(p); err != nil {
		t.Fatal(err)
	}
	if st := s.checkEntries(context.Background(), TEST_WEEKDAY.Add(time.Minute)); st.Entered != 0 {
		t.Fatalf("entered with the ask 20%% past the limit: %+v", st)
	}
	ask = limit * 1.05
	st := s.checkEntries(context.Background(), TEST_WEEKDAY.Add(2*time.Minute))
	got, _ := s.Store.Play(p.ID)
	if st.Entered != 1 || got.Entry <= limit {
		t.Fatalf("pass %+v, entry %.4f against a limit of %.4f: the play pays the ask 5%% past its limit (%s)", st, got.Entry, limit, got.EntryOrder.Why)
	}
}
