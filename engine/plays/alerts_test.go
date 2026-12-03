package plays

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// A chain past its bar alerts once, stays quiet while it sits there, and speaks again only when its
// lead has gone twice as far. A lone instrument is not a chain.
func TestMoveAlertsOncePerChain(t *testing.T) {
	lead := -5.0
	newsd := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, `{"moves":[
			{"tag":"BTC","symbol":"BTC-USD","move_pct":%g,"session":"regular","story":"Bitcoin sinks",
			 "legs":[{"symbol":"BTC-USD","move_pct":%g},{"symbol":"MSTR","move_pct":-11.5},{"symbol":"IBIT","move_pct":-5.1}]},
			{"tag":"DOGE","symbol":"DOGE-USD","move_pct":-9,"session":"regular","legs":[{"symbol":"DOGE-USD","move_pct":-9}]}]}`, lead, lead)
	}))
	defer newsd.Close()
	store, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	pushed := []string{}
	svc := &Service{Store: store, HTTP: newsd.Client(), NewsURL: newsd.URL,
		Notify: func(_ context.Context, text string) error { pushed = append(pushed, text); return nil }}
	now := time.Date(2026, 12, 3, 8, 5, 0, 0, time.UTC)
	for _, step := range []struct {
		lead float64
		want int
	}{{-5, 1}, {-7, 1}, {-10.4, 2}, {-11, 2}} {
		lead = step.lead
		now = now.Add(ALERTS_EVERY)
		if err := svc.watchMoves(context.Background(), now); err != nil {
			t.Fatal(err)
		}
		if got := len(store.Alerts()); got != step.want {
			t.Fatalf("with bitcoin at %g%%: %d alerts on file, want %d", step.lead, got, step.want)
		}
	}
	first := pushed[0]
	if len(pushed) != 2 || !strings.Contains(first, "BTC-USD -5.0%") || !strings.Contains(first, "MSTR -11.5%") || !strings.Contains(first, "Bitcoin sinks") {
		t.Fatalf("the phone got %q", pushed)
	}
	if again, err := OpenStore(store.dir); err != nil || len(again.Alerts()) != 2 || !again.Alerts()[0].Pushed {
		t.Fatalf("alerts did not survive a restart: %v %+v", err, again.Alerts())
	}
}
