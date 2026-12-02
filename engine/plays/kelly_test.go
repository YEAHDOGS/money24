package plays

import (
	"math"
	"testing"
)

func TestKellyShareMatchesTheLesson(t *testing.T) {
	cases := []struct {
		name        string
		probs, rets []float64
		want        float64
	}{
		{"even money at 60%", []float64{0.4, 0.6}, []float64{-1, 1}, 0.2},
		{"2 to 1 at 40%", []float64{0.6, 0.4}, []float64{-1, 2}, 0.1},
		{"no edge", []float64{0.5, 0.5}, []float64{-1, 1}, 0},
		{"a losing bet", []float64{0.7, 0.3}, []float64{-1, 1}, 0},
		{"cannot lose: the whole bankroll, no more", []float64{0.5, 0.5}, []float64{0.1, 0.2}, KELLY_MAX_SHARE},
	}
	for _, c := range cases {
		if got := kellyShare(c.probs, c.rets); math.Abs(got-c.want) > 1e-6 {
			t.Errorf("%s: kellyShare = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestKellyStopLossCapsTheShare(t *testing.T) {
	// Lose half the stake 70% of the time, quadruple it 30%: f* solves 0.7·(−0.5)/(1−0.5f) + 0.3·3/(1+3f) = 0.
	got := kellyShare([]float64{0.7, 0.3}, []float64{-0.5, 3})
	want := (0.3*3 - 0.7*0.5) / (0.7*0.5*3 + 0.3*3*0.5) // closed form for two outcomes
	if math.Abs(got-want) > 1e-6 {
		t.Fatalf("kellyShare = %v, want %v", got, want)
	}
}

func TestPlayReportCarriesKelly(t *testing.T) {
	p := aalPut()
	r := DOGSRules()
	rep := Build(p, r, Book{Now: TEST_NOW})
	k := rep.Kelly
	if !k.Known || k.Fraction != 0.5 {
		t.Fatalf("kelly %+v: want a known read at half Kelly", k)
	}
	if k.FullPct < 0 || k.FullPct > 100 || k.StakeUSD < 0 || k.StakeUSD > r.BankrollUSD {
		t.Fatalf("kelly %+v out of range", k)
	}
	var check *Check
	for i := range rep.Checks {
		if rep.Checks[i].ID == RULE_KELLY {
			check = &rep.Checks[i]
		}
	}
	if check == nil || check.Blocking || check.Detail == "" {
		t.Fatalf("kelly_size check missing or blocking: %+v", check)
	}
	over := k.FullPct <= 0 || rep.Payoff.CostUSD > k.StakeUSD
	if over != (check.Status == CHECK_WARN) {
		t.Fatalf("check %q disagrees with the read %+v at cost %.2f", check.Status, k, rep.Payoff.CostUSD)
	}
	r.BankrollUSD = 0
	if Build(p, r, Book{Now: TEST_NOW}).Kelly.Known {
		t.Fatal("no bankroll: nothing to size by")
	}
}
