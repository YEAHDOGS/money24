package plays

import (
	"strings"
	"testing"
)

// No play reaches the account without a full plan, whatever the rulebook lets paper trade through.
func TestNoTradeWithoutAFullPlan(t *testing.T) {
	ask := 0.0
	s := entryService(t, &ask)
	whole := aalPut()
	whole.ID = NewID(TEST_NOW)
	if len(whole.Locks) != len(DefaultLocks()) || whole.Locks[0].Stop != whole.Entry || whole.Locks[0].At <= whole.Entry {
		t.Fatalf("a drafted play's locks: %+v at entry %g", whole.Locks, whole.Entry)
	}
	bare := whole
	bare.Locks = nil
	unexplained := whole
	unexplained.FoundBy, unexplained.Thesis = FOUND_BY_FLOW, ""
	for missing, p := range map[string]Play{"profit locks": bare, "the reason for the trade": unexplained} {
		if _, err := s.paper(p, TEST_NOW); err == nil || !strings.Contains(err.Error(), missing) {
			t.Errorf("a play without %s: %v", missing, err)
		}
	}
	if err := s.Store.Save(whole); err != nil {
		t.Fatal(err)
	}
	if armed, err := s.paper(whole, TEST_NOW); err != nil || armed.Status != STATUS_ARMED {
		t.Fatalf("a play with a full plan was refused: %v", err)
	}
}

// Locks are priced from the entry: on the 9.68 call that ran to 14, the stop would have stood at 11.62.
func TestLocksPriceFromTheEntry(t *testing.T) {
	cents := func(v float64) float64 { return float64(int(v*CENT+0.5)) / CENT }
	locks := locksFor(9.68, DefaultLocks(), cents)
	want := []Lock{{At: 12.10, Stop: 9.68}, {At: 13.55, Stop: 11.62}, {At: 16.46, Stop: 13.55}}
	if len(locks) != len(want) {
		t.Fatalf("locks %+v", locks)
	}
	for i := range want {
		if locks[i] != want[i] {
			t.Errorf("lock %d: %+v, want %+v", i, locks[i], want[i])
		}
	}
	// A three-cent contract has no room for the upper locks: they are left out, not doubled up.
	if tiny := locksFor(0.03, DefaultLocks(), cents); len(tiny) != 2 || tiny[0] != (Lock{At: 0.04, Stop: 0.03}) {
		t.Errorf("locks on a three-cent contract: %+v", tiny)
	}
}
