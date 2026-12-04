package plays

import (
	"math"
	"testing"

	"github.com/YEAHDOGS/money24/engine/market"
)

const (
	TEST_FLAT_DAYS  = 30
	TEST_FLAT_CLOSE = 240.0
	TEST_PENNY_SPOT = 250.0
	TEST_PENNY_ASK  = 0.18 // one contract inside a 2% stake of a $920 account
	TEST_PENNY_OTM  = 6.0  // the 265 strike over a 250 stock
)

// A name that drifted for a month and then ran for two days has an RSI that just broke up; one that
// kept drifting has not, and one that broke a week ago is old news.
func TestRSIBreak(t *testing.T) {
	f := *DefaultPenny()
	flat := []float64{}
	for i := range TEST_FLAT_DAYS {
		flat = append(flat, TEST_FLAT_CLOSE+float64(i%2)) // up a dollar, down a dollar
	}
	if broke, now := rsiBreak(flat, f); broke != "" {
		t.Errorf("a flat month broke %q at RSI %.0f", broke, now)
	}
	ran := append(append([]float64{}, flat...), 246, 252)
	if broke, now := rsiBreak(ran, f); broke != BREAK_UP || now < f.RSIUp {
		t.Errorf("two up days: broke %q at RSI %.0f, want up", broke, now)
	}
	old := append(append([]float64{}, ran...), 253, 254, 255, 256, 257)
	if broke, now := rsiBreak(old, f); broke != "" {
		t.Errorf("a break five sessions old still counts: %q at RSI %.0f", broke, now)
	}
	fell := append(append([]float64{}, flat...), 234, 228)
	if broke, _ := rsiBreak(fell, f); broke != BREAK_DOWN {
		t.Errorf("two down days: broke %q, want down", broke)
	}
}

// The desk takes the strike nearest the money that is cheap enough, far enough out and has a market.
func TestPennyRowIsTheNearestCheapStrike(t *testing.T) {
	f := *DefaultPenny()
	rows := []market.OptionRow{
		{Strike: 252.5, Bid: 1.10, Ask: 1.20, OpenInterest: 4000}, // 1% out: inside the band's floor, and dear
		{Strike: 260, Bid: 0.40, Ask: 0.45, OpenInterest: 3000},   // 4% out, but over the stake
		{Strike: 265, Bid: 0.14, Ask: 0.17, OpenInterest: 2500},   // the pick
		{Strike: 270, Bid: 0.07, Ask: 0.09, OpenInterest: 2000},   // cheaper, further: not needed
		{Strike: 267.5, Bid: 0.02, Ask: 0.16, OpenInterest: 900},  // no real bid
		{Strike: 300, Bid: 0.03, Ask: 0.04, OpenInterest: 5000},   // 20% out: past the band
	}
	row, otm, ok := pennyRow(rows, TEST_PENNY_SPOT, true, TEST_PENNY_ASK, f)
	if !ok || row.Strike != 265 || math.Abs(otm-TEST_PENNY_OTM) > PRICE_TICK {
		t.Fatalf("picked %+v (%.1f%% out, ok %v), want the 265", row, otm, ok)
	}
	if _, _, ok := pennyRow(rows[:2], TEST_PENNY_SPOT, true, TEST_PENNY_ASK, f); ok {
		t.Error("picked a contract that costs more than the stake")
	}
	puts := []market.OptionRow{{Strike: 235, Bid: 0.12, Ask: 0.15, OpenInterest: 800}, {Strike: 265, Bid: 0.12, Ask: 0.15, OpenInterest: 800}}
	if row, _, ok := pennyRow(puts, TEST_PENNY_SPOT, false, TEST_PENNY_ASK, f); !ok || row.Strike != 235 {
		t.Errorf("put pick %+v, want the 235", row)
	}
}
