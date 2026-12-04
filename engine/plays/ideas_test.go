package plays

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/YEAHDOGS/money24/engine/aicli"
	"github.com/YEAHDOGS/money24/engine/market"
)

// ideaApps is a desk of AI apps that answer the idea desk's two questions from a script.
type ideaApps struct {
	fakeAdvisor
	thoughts map[string]string // app -> its proposals, as JSON
	votes    map[string]string // app -> its votes, as JSON
	asks     int
}

func (a *ideaApps) Snapshot() aicli.Snapshot {
	snap := aicli.Snapshot{}
	for app := range a.thoughts {
		snap.Apps = append(snap.Apps, aicli.AppStatus{App: aicli.App{ID: app, Name: app}, Installed: true, State: aicli.STATE_OK})
	}
	return snap
}

func (a *ideaApps) Ask(_ context.Context, app string, q aicli.Question) aicli.Answer {
	a.mu.Lock()
	a.asks++
	a.mu.Unlock()
	answer := a.thoughts[app]
	if strings.Contains(q.Prompt, "<candidates>") {
		answer = a.votes[app]
	}
	return aicli.Answer{App: app, Model: "test", State: aicli.STATE_OK, JSON: json.RawMessage(answer)}
}

// ideaNews is a newsd holding one story with a primary source and two tied stocks.
func ideaNews(t *testing.T, now time.Time) *httptest.Server {
	t.Helper()
	story := map[string]any{"id": 7, "first_seen": now.Add(-2 * time.Hour), "title": "NSA advises immediate transition to post-quantum cryptography",
		"articles": 3, "outlets": 3, "attention": map[string]any{"score": 30, "last_hour": 2, "trend": "steady"},
		"validity": map[string]any{"score": 70, "primary": true},
		"links": []map[string]any{
			{"symbol": "CRWD", "relation": "sector", "sign": 1, "why": "Endpoint security leader", "quoted": true, "move_pct": 2.7, "rel_volume": 1},
			{"symbol": "BTC-USD", "relation": "macro", "sign": -1, "why": "Its signatures are the kind at risk", "quoted": true, "move_pct": -1},
		}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/stories", func(w http.ResponseWriter, _ *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"stories": []any{story}})
	})
	mux.HandleFunc("GET /api/stories/{id}", func(w http.ResponseWriter, _ *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"events": []map[string]string{{"title": "Agencies told to replace old encryption now"}}})
	})
	mux.HandleFunc("GET /api/events", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("[]")) })
	mux.HandleFunc("GET /api/moves", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte(`{"moves":[]}`)) })
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func ideaService(t *testing.T, apps *ideaApps, now time.Time, ticks map[string]market.Tick) *Service {
	t.Helper()
	store, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return &Service{Store: store, HTTP: http.DefaultClient, NewsURL: ideaNews(t, now).URL, AI: apps,
		ticks: func(_ context.Context, symbols []string) ([]market.Tick, error) {
			out := []market.Tick{}
			for _, s := range symbols {
				if q, ok := ticks[s]; ok {
					out = append(out, q)
				}
			}
			return out, nil
		}}
}

func stock(symbol string, price, changePct float64) market.Tick {
	return market.Tick{Symbol: symbol, Price: price, ChangePct: changePct, Type: TYPE_EQUITY, State: market.STATE_REGULAR}
}

// One app names a stock the map does not hold; both apps would take it; it is suggested, with an
// alert. The stock nobody would take is not an idea, and the one a single app takes waits.
func TestIdeasSuggestWhatTwoAppsTake(t *testing.T) {
	now := time.Date(2026, 12, 2, 17, 15, 0, 0, time.UTC)
	apps := &ideaApps{
		thoughts: map[string]string{
			"one": `{"ideas":[{"ref":"S7","ticker":"LAES","direction":"up","chain":"Post-quantum chips are its whole story.","horizon_days":3,"odds":50,"priced":30,"kill":"No bid by tomorrow."},
				{"ref":"S99","ticker":"ZZZZ","direction":"up","chain":"From a story that is not on the board.","horizon_days":3,"odds":90,"priced":0,"kill":"-"}]}`,
			"two": `{"ideas":[{"ref":"S7","ticker":"NET","direction":"up","chain":"Already ships post-quantum encryption.","horizon_days":5,"odds":41,"priced":5,"kill":"-"}]}`,
		},
		// The ballot, in order: LAES (one), NET (two), then CRWD from the map. BTC-USD has no options and is never on it.
		votes: map[string]string{
			"one": `{"votes":[{"n":1,"verdict":"take","direction":"up","odds":53,"priced":35,"why":"The most direct name."},
				{"n":2,"verdict":"skip","direction":"up","odds":37,"priced":10,"why":"Already known."},
				{"n":3,"verdict":"skip","direction":"up","odds":37,"priced":60,"why":"Weak link."}]}`,
			"two": `{"votes":[{"n":1,"verdict":"take","direction":"up","odds":57,"priced":35,"why":"Momentum traders buy it."},
				{"n":2,"verdict":"take","direction":"up","odds":47,"priced":10,"why":"Room to catch up."},
				{"n":3,"verdict":"skip","direction":"up","odds":30,"priced":85,"why":"Mostly made."}]}`,
		},
	}
	s := ideaService(t, apps, now, map[string]market.Tick{"LAES": stock("LAES", 2.42, 1.2), "NET": stock("NET", 329.78, -0.8), "CRWD": stock("CRWD", 232.12, 2.7)})
	st := s.think(context.Background(), now)
	if st.State != IDEAS_THOUGHT || apps.asks != 4 {
		t.Fatalf("want one thinking pass of two rounds to two apps, got %s (%s) after %d asks", st.State, st.Why, apps.asks)
	}
	desk := s.IdeaStatus()
	if len(desk.Ballot) != 3 {
		t.Fatalf("want LAES, NET and CRWD on the ballot, got %+v", desk.Ballot)
	}
	if len(desk.Ideas) != 2 {
		t.Fatalf("want two ideas (LAES and NET), got %+v", desk.Ideas)
	}
	laes, net := desk.Ideas[0], desk.Ideas[1]
	if laes.Symbol != "LAES" || laes.Status != IDEA_SUGGESTED || laes.Direction != aicli.DIRECTION_UP || len(laes.Backers) != 2 || !laes.Primary {
		t.Fatalf("want LAES suggested by both apps from the primary story, got %+v", laes)
	}
	// 55 from the apps' odds, 10 for the primary source, 5 for the stock starting its way.
	if laes.Score != 70 {
		t.Fatalf("want a score of 70, got %.0f from %+v", laes.Score, laes.Parts)
	}
	if net.Symbol != "NET" || net.Status != IDEA_WATCHING || net.Why == "" {
		t.Fatalf("want NET waiting on a second app, got %+v", net)
	}
	alerts := s.Store.Alerts()
	if len(alerts) != 1 || alerts[0].Kind != ALERT_IDEA || alerts[0].Symbol != "LAES" {
		t.Fatalf("want one idea alert for LAES, got %+v", alerts)
	}
	if desk.Record.Suggested != 1 || desk.Record.Open != 1 {
		t.Fatalf("want one open suggestion on the record, got %+v", desk.Record)
	}

	// Five minutes on nothing is new: no asks, no second alert.
	later := now.Add(IDEAS_EVERY)
	if again := s.think(context.Background(), later); again.State != IDEAS_WAITING || apps.asks != 4 {
		t.Fatalf("want the desk to wait on an unchanged board, got %s after %d asks", again.State, apps.asks)
	}
	if len(s.Store.Alerts()) != 1 {
		t.Fatal("a suggestion alerted twice")
	}
}

// An idea whose stock has already run is spent, and one moving the other way waits.
func TestIdeasLeaveWhatIsOver(t *testing.T) {
	now := time.Date(2026, 12, 2, 17, 15, 0, 0, time.UTC)
	both := func() string {
		return `{"votes":[{"n":1,"verdict":"take","direction":"up","odds":60,"priced":20,"why":"Yes."},{"n":2,"verdict":"take","direction":"up","odds":60,"priced":20,"why":"Yes."},{"n":3,"verdict":"skip","direction":"up","odds":10,"priced":20,"why":"No."}]}`
	}
	apps := &ideaApps{
		thoughts: map[string]string{
			"one": `{"ideas":[{"ref":"S7","ticker":"LAES","direction":"up","chain":"a","horizon_days":3,"odds":50,"priced":30,"kill":"-"},{"ref":"S7","ticker":"NET","direction":"up","chain":"b","horizon_days":3,"odds":50,"priced":30,"kill":"-"}]}`,
			"two": `{"ideas":[]}`,
		},
		votes: map[string]string{"one": both(), "two": both()},
	}
	s := ideaService(t, apps, now, map[string]market.Tick{"LAES": stock("LAES", 3.2, 24), "NET": stock("NET", 320, -3.1), "CRWD": stock("CRWD", 232, 2.7)})
	s.think(context.Background(), now)
	got := map[string]Idea{}
	for _, x := range s.IdeaStatus().Ideas {
		got[x.Symbol] = x
	}
	if got["LAES"].Status != IDEA_SPENT {
		t.Fatalf("a stock already up 24%% was not left alone: %+v", got["LAES"])
	}
	if got["NET"].Status != IDEA_WATCHING || !strings.Contains(got["NET"].Why, "other way") {
		t.Fatalf("a stock falling 3%% against a call idea was suggested: %+v", got["NET"])
	}
	if len(s.Store.Alerts()) != 0 {
		t.Fatalf("nothing was worth an alert, got %+v", s.Store.Alerts())
	}
}

// A suggestion is measured from the price a person could have acted on, and its horizon decides it.
func TestIdeaOutcome(t *testing.T) {
	at := time.Date(2026, 12, 2, 17, 15, 0, 0, time.UTC)
	x := Idea{Symbol: "LAES", Direction: aicli.DIRECTION_DOWN, Status: IDEA_SUGGESTED, PriceAt: 100, ExpiresAt: expiry(at, 2)}
	if want := time.Date(2026, 12, 4, 21, 0, 0, 0, time.UTC); !x.ExpiresAt.Equal(want) {
		t.Fatalf("two sessions after Wed Dec 2 close on Fri Dec 4 at 4 PM New York, got %s", x.ExpiresAt)
	}
	x.reprice(stock("LAES", 95, -5), at.Add(time.Hour))
	if x.SincePct != 5 || x.BestPct != 5 || x.Status != IDEA_SUGGESTED {
		t.Fatalf("a put idea whose stock fell 5%% is 5%% its way: %+v", x)
	}
	x.reprice(stock("LAES", 101, 1), x.ExpiresAt.Add(time.Minute))
	if x.Status != IDEA_EXPIRED || x.Outcome != IDEA_HIT {
		t.Fatalf("it went 5%% its way before it expired: want a hit, got %+v", x)
	}
	if fri := expiry(time.Date(2026, 12, 4, 17, 0, 0, 0, time.UTC), 1); fri.Weekday() != time.Monday {
		t.Fatalf("one session after a Friday is Monday, got %s", fri.Weekday())
	}
	// Outside the session the move made there counts: down 2% on the day, then 10% more after the close.
	price, day := livePrice(market.Tick{Price: 98, ChangePct: -2, ExtPct: -10, State: "POST"})
	if price > 88.21 || price < 88.19 || day > -11.79 || day < -11.81 {
		t.Fatalf("want 88.20 and -11.8%%, got %.2f and %.2f%%", price, day)
	}
}
