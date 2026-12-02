package digest

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/YEAHDOGS/money24/engine/aicli"
)

const TEST_DAY = "2026-12-01"

// newsServer answers the archive's story groups for TEST_DAY.
func newsServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != GROUPS_PATH || r.URL.Query().Get("day") != TEST_DAY {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, `{"groups":[{"key":"1","name":"Warren Buffett dies at 96","n":110},{"key":"2","name":"Cyber Monday sales hit a record","n":99},
			{"key":"3","name":"Nvidia CEO testifies to Congress","n":65},{"key":"none","name":"","n":900}]}`)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestWriteFallsThroughAppsAndKeepsTheLimits(t *testing.T) {
	long := strings.Repeat("word ", WORDS_LONG+50)
	asked := []string{}
	ask := func(_ context.Context, app string, q aicli.Question) aicli.Answer {
		asked = append(asked, app)
		if app == "claude" {
			return aicli.Answer{App: app, State: aicli.STATE_SIGN_IN}
		}
		if !strings.Contains(q.Prompt, "1. Warren Buffett dies at 96 (110 articles)") || strings.Contains(q.Prompt, "900 articles") {
			t.Errorf("prompt does not list the day's stories as asked:\n%s", q.Prompt)
		}
		body, _ := json.Marshal(map[string]any{"short": strings.Repeat("big ", 30), "medium": "Buffett died. Shoppers spent a record.", "long": long, "top": []string{"a", "b", "c", "d", "e", "f"}})
		return aicli.Answer{App: app, Model: "test-model", State: aicli.STATE_OK, JSON: body}
	}
	w, err := New(t.TempDir(), newsServer(t).URL, []string{"claude", "opencode"}, ask)
	if err != nil {
		t.Fatal(err)
	}
	d, err := w.Write(t.Context(), TEST_DAY)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(asked, ",") != "claude,opencode" || d.App != "opencode" || d.Stories != 3 {
		t.Errorf("asked %v, written by %s from %d stories: want the signed-out app skipped and three stories", asked, d.App, d.Stories)
	}
	if n := len(WORD.FindAllString(d.Short, -1)); n > WORDS_SHORT {
		t.Errorf("short summary has %d words, limit %d", n, WORDS_SHORT)
	}
	if n := len(WORD.FindAllString(d.Long, -1)); n > WORDS_LONG {
		t.Errorf("long summary has %d words, limit %d", n, WORDS_LONG)
	}
	if len(d.Top) != TOP_MAX {
		t.Errorf("top has %d, want %d", len(d.Top), TOP_MAX)
	}

	routes := w.Routes()
	rec := httptest.NewRecorder()
	routes[ROUTE_DAY].ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/news/digest?day="+TEST_DAY, nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"app":"opencode"`) {
		t.Errorf("day route: %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	routes[ROUTE_RANGE].ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/news/digests?from=2026-11-25&to=2026-12-02", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), TEST_DAY) {
		t.Errorf("range route: %d %s", rec.Code, rec.Body.String())
	}
}

func TestMissingSkipsTodayAndWrittenDays(t *testing.T) {
	w, err := New(t.TempDir(), "http://unused", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 2, 15, 0, 0, 0, time.UTC) // Dec 2, morning in New York
	got := w.missing(now)
	if len(got) != BACKFILL_DAYS || got[0] != TEST_DAY {
		t.Fatalf("missing %v: want %d days starting yesterday (%s)", got, BACKFILL_DAYS, TEST_DAY)
	}
}
