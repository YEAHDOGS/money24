package plays

import (
	"context"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/YEAHDOGS/money24/engine/aicli"
	"github.com/YEAHDOGS/money24/engine/news"
	"github.com/YEAHDOGS/money24/engine/tuning"
)

const (
	// M24_IDEAS_LIVE=1 puts every tuning event's board to the AI apps signed in on this machine and
	// prints what they propose. It spends the owner's plans, so it never runs on its own.
	ENV_IDEAS_LIVE = "M24_IDEAS_LIVE"
	// M24_IDEAS_BOARD names a saved newsd /api/stories answer whose stories are mixed into each
	// board as the noise of an ordinary day.
	ENV_IDEAS_BOARD = "M24_IDEAS_BOARD"
	// M24_IDEAS_EVENT keeps the run to the events whose id holds this text.
	ENV_IDEAS_EVENT   = "M24_IDEAS_EVENT"
	IDEAS_LIVE_BUDGET = 4 * time.Minute
)

// A saved board is newer than the events it stands behind: a story on it that touches one of them
// would tell the apps how the event ended.
var IDEAS_LIVE_LEAKS = []string{"nsa", "quantum", "bitcoin", "crypto", "huang", "nvidia", "faa", "airline", "ground stop"}

// TestIdeasLive is the honest check of the idea desk: the real headlines of the hour a tuning event
// began, among a day's unrelated stories, in front of the real apps.
func TestIdeasLive(t *testing.T) {
	if os.Getenv(ENV_IDEAS_LIVE) == "" {
		t.Skip("set " + ENV_IDEAS_LIVE + "=1 to ask the AI apps signed in on this machine")
	}
	noise := []foundStory{}
	if path := os.Getenv(ENV_IDEAS_BOARD); path != "" {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var board struct {
			Stories []foundStory `json:"stories"`
		}
		if err := json.Unmarshal(raw, &board); err != nil {
			t.Fatal(err)
		}
		for _, st := range board.Stories {
			// Unrelated to any event: a story with no tag is the day's ordinary noise.
			if len(st.Tags) == 0 && !slices.ContainsFunc(IDEAS_LIVE_LEAKS, func(w string) bool { return strings.Contains(strings.ToLower(st.Title), w) }) {
				st.Links = nil
				noise = append(noise, st)
			}
		}
	}
	events, err := tuning.Events()
	if err != nil {
		t.Fatal(err)
	}
	asker := aicli.Asker{Apps: aicli.Selected(aicli.Apps()), WorkRoot: t.TempDir()}
	for _, event := range events {
		if only := os.Getenv(ENV_IDEAS_EVENT); only != "" && !strings.Contains(event.ID, only) {
			continue
		}
		check := event.Checks[0]
		headlines := []news.ReplayHeadline{}
		for _, h := range event.Headlines {
			headlines = append(headlines, news.ReplayHeadline{At: h.At, Feed: h.Feed, Source: h.Source, Title: h.Title})
		}
		replay, err := news.ReplayAt(headlines, check.Quotes, check.At)
		if err != nil {
			t.Fatal(err)
		}
		stories := []foundStory{}
		for _, st := range replay.Stories {
			stories = append(stories, asFound(t, st))
		}
		for i, st := range noise {
			st.FirstSeen = check.At.Add(-time.Duration(i+1) * 20 * time.Minute)
			stories = append(stories, st)
		}
		moves := []moveChain{}
		raw, _ := json.Marshal(replay.Moves)
		if err := json.Unmarshal(raw, &moves); err != nil {
			t.Fatal(err)
		}
		board := boardInputs{Stories: freshStories(stories, check.At), Moves: moves}.board(nil, check.At)
		t.Logf("\n===== %s\n%s", event.ID, board.Text)
		ask := func(q aicli.Question) map[string]aicli.Answer {
			q.Timeout = IDEAS_LIVE_BUDGET
			out := map[string]aicli.Answer{}
			for _, ans := range asker.AskAll(context.Background(), q, nil) {
				if ans.State != aicli.STATE_MISSING {
					out[ans.App] = ans
					t.Logf("--- %s (%s) %s in %dms %s", ans.App, ans.Model, ans.State, ans.Millis, firstWords(ans.Error))
				}
			}
			return out
		}
		proposals, models := map[string][]aicli.Thought{}, map[string]string{}
		for app, ans := range ask(aicli.IdeasQuestion(board.Text)) {
			proposals[app], _ = aicli.ReadThoughts(ans.JSON)
			models[app] = ans.Model
			for _, th := range proposals[app] {
				t.Logf("    %s proposes %s %s %s, %d days, odds %.0f, priced %.0f: %s", app, th.Ref, th.Ticker, th.Direction, th.HorizonDays, th.Odds, th.Priced, th.Chain)
			}
		}
		cands := ballot(board, proposals)
		if len(cands) == 0 {
			t.Logf("    nothing to vote on")
			continue
		}
		t.Logf("ballot:\n%s", ballotText(board, cands))
		votes := map[string][]aicli.Vote{}
		for app, ans := range ask(aicli.VoteQuestion(board.Text, ballotText(board, cands))) {
			votes[app], _ = aicli.ReadVotes(ans.JSON, len(cands))
			for _, v := range votes[app] {
				t.Logf("    %s votes %d %s %s %s odds %.0f priced %.0f: %s", app, v.N, cands[v.N-1].Symbol, v.Verdict, v.Direction, v.Odds, v.Priced, v.Why)
			}
		}
		for _, tl := range tally(cands, votes, models, check.At) {
			x := Idea{Symbol: tl.Symbol, Direction: tl.Side, Status: IDEA_WATCHING, Backers: tl.Backers, Asked: tl.Asked,
				Primary: board.Refs[tl.Ref].Primary, OnMap: tl.OnMap, DayPct: tl.DayPct}
			x.score(check.At)
			t.Logf(">>> %s %s: %s, score %.0f, %d of %d take it. %s", x.Symbol, x.Direction, x.Status, x.Score, len(x.Backers), x.Asked, x.Why)
		}
	}
}

// firstWords keeps a long error to one readable line.
func firstWords(s string) string {
	return s[:min(len(s), 200)]
}
