package signals

import "testing"

const (
	TEST_LOCK_ENTRY = 9.68
	TEST_LOCK_STOP  = 4.84
	TEST_LOCK_EXIT  = 19.36
)

// The trade this exists for: a call bought at 9.68 that ran to 14 and came back. With locks it
// sells on the way down at a gain; without them it rode back under its entry.
func TestAProfitLockBanksARunThatComesBack(t *testing.T) {
	plan := Plan{Signal: Signal{Symbol: "NVDA", Right: "C"}, Qty: 1, Entry: TEST_LOCK_ENTRY, Stop: TEST_LOCK_STOP, CostUSD: 968,
		Targets: []Target{{Qty: 1, Price: TEST_LOCK_EXIT}},
		Locks:   []Lock{{At: 12.10, Stop: TEST_LOCK_ENTRY}, {At: 13.55, Stop: 11.62}, {At: 16.46, Stop: 13.55}}}
	p := &position{planID: 1, plan: plan, left: 1}
	tick := func(bid float64) []Entry {
		out := p.step(Quote{Bid: bid, Ask: bid + 0.05}, true, NOW)
		for _, e := range out {
			if e.Action == ACTION_LOCK {
				p.locked++
			}
		}
		return out
	}
	if out := tick(11.00); len(out) != 0 || p.stop(0) != TEST_LOCK_STOP {
		t.Fatalf("up 14%%: %+v, stop %g", out, p.stop(0))
	}
	if out := tick(14.00); len(out) != 2 || out[0].Action != ACTION_LOCK || p.stop(0) != 11.62 {
		t.Fatalf("up 45%%: %d lines, stop %g, want two locks and a stop of 11.62", len(out), p.stop(0))
	}
	if out := tick(12.50); len(out) != 0 {
		t.Fatalf("still over the locked stop: %+v", out)
	}
	out := tick(11.60)
	if len(out) != 1 || out[0].Action != ACTION_CLOSE || out[0].Result.Reason != REASON_STOP || out[0].Result.PnLUSD != 192 {
		t.Fatalf("back to the locked stop: %+v", out)
	}
}
