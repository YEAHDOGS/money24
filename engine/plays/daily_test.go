package plays

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

const (
	DAILY_TEST_COST  = 200
	DAILY_TEST_RUNG  = 50
	DAILY_TEST_TOTAL = 120
)

// A traded play that opened Monday 10:00 New York.
func dailyPlay(id string) Play {
	p := Play{ID: id, Title: id, Status: STATUS_ARMED, FoundBy: FOUND_BY_FLOW, Qty: 2, Entry: 1,
		Contract: Contract{Symbol: "AAL", Market: MARKET_OPTION, Right: RIGHT_PUT}, ArmedAt: TEST_NOW}
	p.Filled = &Filled{At: TEST_NOW, Price: 1, Qty: 2, AmountUSD: DAILY_TEST_COST}
	return p
}

func TestDailySplitsRungsAndCloseAcrossDays(t *testing.T) {
	tuesday, wednesday := TEST_NOW.Add(24*time.Hour), TEST_NOW.Add(48*time.Hour)
	p := dailyPlay("a")
	p.Status = STATUS_CLOSED
	// The close line carries the whole trade, the Tuesday rung included.
	p.Fills = []Fill{{At: tuesday, Qty: 1, Price: 1.5, Reason: REASON_TARGET, PnLUSD: DAILY_TEST_RUNG},
		{At: wednesday, Qty: 1, Price: 1.7, Reason: REASON_TARGET, PnLUSD: DAILY_TEST_TOTAL}}
	p.Result = &Result{At: wednesday, PnLUSD: DAILY_TEST_TOTAL, PnLPct: 60, Reason: REASON_TARGET}

	got := BuildDaily([]Play{p}, wednesday.Add(time.Hour))
	if got.RealizedUSD != DAILY_TEST_TOTAL || got.Closed != 1 || got.Wins != 1 || got.Losses != 0 || len(got.Open) != 0 {
		t.Fatalf("totals: %+v", got)
	}
	if len(got.Days) != 3 {
		t.Fatalf("want Monday, Tuesday and Wednesday, got %d days", len(got.Days))
	}
	wed, tue, mon := got.Days[0], got.Days[1], got.Days[2]
	if mon.Date != "2026-11-16" || mon.Opened != 1 || mon.RealizedUSD != 0 || !mon.Plays[0].Opened {
		t.Errorf("monday: %+v", mon)
	}
	if tue.RealizedUSD != DAILY_TEST_RUNG || tue.RunningUSD != DAILY_TEST_RUNG || tue.Closed != 0 || !tue.Plays[0].Sold || mon.Plays[0].Sold {
		t.Errorf("tuesday: %+v", tue)
	}
	if wed.RealizedUSD != DAILY_TEST_TOTAL-DAILY_TEST_RUNG || wed.RunningUSD != DAILY_TEST_TOTAL || wed.Closed != 1 || wed.Wins != 1 || !wed.Plays[0].Closed || wed.Plays[0].TradeUSD != DAILY_TEST_TOTAL {
		t.Errorf("wednesday: %+v", wed)
	}
}

func TestDailyUsesNewYorkDaysAndSkipsWhatNeverTraded(t *testing.T) {
	// 01:00 UTC on the 17th is still Monday evening the 16th in New York.
	lateMonday := time.Date(2026, 11, 17, 1, 0, 0, 0, time.UTC)
	loser := dailyPlay("b")
	loser.Status = STATUS_CLOSED
	loser.Fills = []Fill{{At: lateMonday, Qty: 2, Price: 0.5, Reason: REASON_STOP, PnLUSD: -100}}
	loser.Result = &Result{At: lateMonday, PnLUSD: -100, PnLPct: -50, Reason: REASON_STOP}
	open := dailyPlay("c")
	open.Fills = []Fill{{At: lateMonday, Qty: 1, Price: 1.5, Reason: REASON_TARGET, PnLUSD: DAILY_TEST_RUNG}}
	draft := Play{ID: "d", Status: STATUS_DRAFT}
	void := dailyPlay("e")
	void.Status, void.Result = STATUS_CLOSED, &Result{At: lateMonday, Reason: REASON_VOID}

	got := BuildDaily([]Play{loser, open, draft, void}, lateMonday.Add(time.Hour))
	if len(got.Days) != 1 || got.Days[0].Date != "2026-11-16" {
		t.Fatalf("want one New York day, the 16th: %+v", got.Days)
	}
	day := got.Days[0]
	if day.Opened != 2 || day.Closed != 1 || day.Losses != 1 || day.Wins != 0 || day.RealizedUSD != -DAILY_TEST_RUNG || len(day.Plays) != 2 {
		t.Errorf("day: %+v", day)
	}
	if len(got.Open) != 1 || got.Open[0].ID != "c" || got.Open[0].PnLUSD != DAILY_TEST_RUNG || got.OpenCostUSD != DAILY_TEST_COST {
		t.Errorf("open: %+v cost %v", got.Open, got.OpenCostUSD)
	}
	if got.RealizedUSD != -DAILY_TEST_RUNG {
		t.Errorf("realized %v, want the stop loss less the open play's rung", got.RealizedUSD)
	}
}

// New York changes its clock twice a year; a fill late in the evening stays on its own day either side.
func TestDailyKeepsNewYorkDaysAcrossClockChanges(t *testing.T) {
	// 2026-11-01 the clocks go back: 04:30 UTC on the 2nd is 23:30 on the 1st (it would be 00:30 on the old clock).
	afterFallBack := time.Date(2026, 11, 2, 4, 30, 0, 0, time.UTC)
	// 2026-03-08 the clocks go forward: 04:30 UTC on the 9th is 00:30 on the 9th (it would be 23:30 on the old clock).
	afterSpringForward := time.Date(2026, 3, 9, 4, 30, 0, 0, time.UTC)
	fall, spring := dailyPlay("f"), dailyPlay("s")
	fall.ArmedAt, fall.Filled.At = afterFallBack, afterFallBack
	spring.ArmedAt, spring.Filled.At = afterSpringForward, afterSpringForward

	got := BuildDaily([]Play{fall, spring}, afterFallBack.Add(time.Hour))
	if got.Zone != DAILY_ZONE || len(got.Days) != 2 || got.Days[0].Date != "2026-11-01" || got.Days[1].Date != "2026-03-09" {
		t.Errorf("zone %q days %+v", got.Zone, got.Days)
	}
}

// A rung and the close on one day, and a rung in the same instant as the close: the day shows the trade once.
func TestDailyCountsARungAndTheCloseOnOneDayOnce(t *testing.T) {
	later := TEST_NOW.Add(time.Hour)
	p := dailyPlay("g")
	p.Status = STATUS_CLOSED
	p.Fills = []Fill{{At: TEST_NOW.Add(time.Minute), Qty: 1, Price: 1.5, Reason: REASON_TARGET, PnLUSD: DAILY_TEST_RUNG},
		{At: later, Qty: 0.5, Price: 1.2, Reason: REASON_TARGET, PnLUSD: 10},
		{At: later, Qty: 0.5, Price: 1.7, Reason: REASON_TARGET, PnLUSD: DAILY_TEST_TOTAL}}
	p.Result = &Result{At: later, PnLUSD: DAILY_TEST_TOTAL, PnLPct: 60, Reason: REASON_TARGET}

	got := BuildDaily([]Play{p}, later.Add(time.Hour))
	if len(got.Days) != 1 || len(got.Days[0].Plays) != 1 {
		t.Fatalf("want one day with one line: %+v", got.Days)
	}
	day, line := got.Days[0], got.Days[0].Plays[0]
	if day.RealizedUSD != DAILY_TEST_TOTAL || got.RealizedUSD != DAILY_TEST_TOTAL || line.PnLUSD != DAILY_TEST_TOTAL || !line.Opened || !line.Sold || !line.Closed || day.Wins != 1 {
		t.Errorf("day %+v line %+v", day, line)
	}
}

func TestDailyRouteAnswersEmptyListsNotNull(t *testing.T) {
	store, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := &Service{Store: store}
	w := httptest.NewRecorder()
	s.Routes()[DAILY_ROUTE].ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/plays/daily", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status %d: %s", w.Code, w.Body)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(w.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	if string(raw["days"]) != "[]" || string(raw["open"]) != "[]" || string(raw["basis"]) != `"paper"` {
		t.Errorf("empty record: %s", w.Body)
	}
}
