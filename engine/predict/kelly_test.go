package predict

import (
	"math"
	"strings"
	"testing"
)

func TestKellyShare(t *testing.T) {
	cases := []struct{ p, c, want float64 }{
		{0.6, 0.5, 0.2},      // the lesson's even-money bet: f* = p − q = 0.2
		{0.9, 0.85, 1.0 / 3}, // a favorite with a five-cent edge
		{0.5, 0.5, 0},        // no edge
		{0.4, 0.5, 0},        // a losing bet is never sized up
		{0.7, 0, 0},          // a free contract is a bad quote, not a bet
		{0.99, DOLLAR, 0},    // no room to win
	}
	for _, c := range cases {
		if got := KellyShare(c.p, c.c); math.Abs(got-c.want) > 1e-9 {
			t.Errorf("KellyShare(%v, %v) = %v, want %v", c.p, c.c, got, c.want)
		}
	}
}

func TestStakeForCutsThinEdgesOnly(t *testing.T) {
	cfg := Config{Limits: Limits{StakeUSD: 20}}
	thin := candidate{ask: 0.80, prob: 0.82, hasProb: true}
	stake, note := stakeFor(cfg, thin, 0.5, 500)
	cost := 0.80 + feeEach(0.80)
	want := round(0.5*(0.82-cost)/(1-cost)*500, USD_DIGITS)
	if stake != want || stake >= 20 || !strings.Contains(note, "Kelly") {
		t.Fatalf("thin edge: stake %v note %q, want %v under the cap", stake, note, want)
	}
	wide := candidate{ask: 0.60, prob: 0.90, hasProb: true}
	if stake, note := stakeFor(cfg, wide, 0.5, 1000); stake != 20 || note != "" {
		t.Fatalf("wide edge: stake %v note %q, want the $20 cap", stake, note)
	}
	sideOnly := candidate{ask: 0.90}
	if stake, _ := stakeFor(cfg, sideOnly, 0.5, 1000); stake != 20 {
		t.Fatalf("a strategy with no chance keeps its stake, got %v", stake)
	}
	if stake, _ := stakeFor(cfg, thin, 0, 1000); stake != 20 {
		t.Fatalf("Kelly off keeps the stake, got %v", stake)
	}
}

func TestRulebookKellyFraction(t *testing.T) {
	rb := DefaultRulebook()
	if got := rb.kellyFraction(); got != DEFAULT_KELLY_FRACTION {
		t.Fatalf("default fraction %v", got)
	}
	rb.KellyFraction = nil
	if got := rb.kellyFraction(); got != DEFAULT_KELLY_FRACTION {
		t.Fatalf("an older rulebook without the field gets %v", got)
	}
	bad := 1.5
	rb.KellyFraction = &bad
	if _, err := rb.Build(); err == nil {
		t.Fatal("a fraction over 1 should not build")
	}
}
