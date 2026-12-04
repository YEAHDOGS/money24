package plays

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/YEAHDOGS/money24/engine/market"
)

const (
	// M24_PENNY_LIVE=1 reads every name on the penny desk's list from the live market and prints what
	// the desk would do with each right now. It opens nothing.
	ENV_PENNY_LIVE    = "M24_PENNY_LIVE"
	PENNY_LIVE_BUDGET = 3 * time.Minute
	PENNY_LIVE_ASK    = 0.18 // one contract inside a 2% stake of a $920 account
)

// TestPennyLive shows the penny desk's read of today's market: which names' RSI just broke, and the
// contract it would buy on each.
func TestPennyLive(t *testing.T) {
	if os.Getenv(ENV_PENNY_LIVE) == "" {
		t.Skip("set " + ENV_PENNY_LIVE + "=1 to read the live market")
	}
	ctx, cancel := context.WithTimeout(context.Background(), PENNY_LIVE_BUDGET)
	defer cancel()
	s := &Service{Resolver: Resolver{Market: market.NewClient()}}
	f := *DefaultPenny()
	for _, symbol := range f.Symbols {
		pick, why := s.pennyFind(ctx, symbol, f, PENNY_LIVE_ASK, time.Now())
		if why != "" {
			t.Logf("%-5s skip: %s", symbol, why)
			continue
		}
		t.Logf("%-5s PICK: RSI broke %s (%.0f): %s bid %.2f ask %.2f, %.1f%% out, %d open, %d traded",
			symbol, pick.Broke, pick.RSI, pick.label(), pick.Row.Bid, pick.Row.Ask, pick.OTMPct, pick.Row.OpenInterest, pick.Row.Volume)
	}
}
