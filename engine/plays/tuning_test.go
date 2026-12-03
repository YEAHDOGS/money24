package plays

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/YEAHDOGS/money24/engine/aicli"
	"github.com/YEAHDOGS/money24/engine/news"
	"github.com/YEAHDOGS/money24/engine/tuning"
)

// asFound returns a replayed story as the finder reads it off newsd: through its JSON.
func asFound(t *testing.T, s news.Story) foundStory {
	t.Helper()
	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	var found foundStory
	if err := json.Unmarshal(raw, &found); err != nil {
		t.Fatal(err)
	}
	return found
}

// Every tuning event is replayed through the live tagger, story grouping, link map, move bars and
// finder: the real headlines and quotes of the hour go in, and the engine has to reach the stock
// and the side that paid. A miss that was fixed stays fixed.
func TestTuningEvents(t *testing.T) {
	events, err := tuning.Events()
	if err != nil {
		t.Fatal(err)
	}
	if len(events) == 0 {
		t.Fatal("no tuning events on file")
	}
	for _, event := range events {
		for _, check := range event.Checks {
			t.Run(event.ID+" "+check.At.Format(time.RFC3339), func(t *testing.T) {
				headlines := []news.ReplayHeadline{}
				for _, h := range event.Headlines {
					headlines = append(headlines, news.ReplayHeadline{At: h.At, Feed: h.Feed, Source: h.Source, Title: h.Title})
				}
				replay, err := news.ReplayAt(headlines, check.Quotes, check.At)
				if err != nil {
					t.Fatal(err)
				}
				want := check.Expect
				if m := want.Move; m != nil {
					i := slices.IndexFunc(replay.Moves, func(found news.Move) bool { return found.Tag == m.Tag })
					if i < 0 {
						t.Fatalf("no %s chain on the move board: %+v", m.Tag, replay.Moves)
					}
					chain := replay.Moves[i]
					if m.Lead != "" && chain.Symbol != m.Lead {
						t.Errorf("the %s chain is led by %s, want %s", m.Tag, chain.Symbol, m.Lead)
					}
					for _, leg := range m.Legs {
						if !slices.ContainsFunc(chain.Legs, func(l news.MoveLeg) bool { return l.Symbol == leg }) {
							t.Errorf("the %s chain does not list %s: %+v", m.Tag, leg, chain.Legs)
						}
					}
				}
				if len(want.Tags) == 0 {
					return
				}
				// As the finder does on a pass: the stories loudest first, and the first that earns a play gets it.
				finder := DefaultFinder()
				right := map[string]string{"call": RIGHT_CALL, "put": RIGHT_PUT}[cmp.Or(want.Pick, &tuning.Pick{}).Right]
				seen := []string{}
				for _, story := range replay.Stories {
					if slices.ContainsFunc(want.Tags, func(tag string) bool { return !slices.Contains(story.Tags, tag) }) {
						continue
					}
					line := fmt.Sprintf("%q %v: validity %.0f, attention %.0f %s, angle %s %d/%d, reads %s on %s", story.Title, story.Tags, story.Validity.Score,
						story.Attention.Score, story.Attention.Trend, story.Angle.Label, story.Angle.Bullish, story.Angle.Bearish, story.Reading.Label, story.Reading.Symbol)
					bar := finder.MinAttention
					if story.Validity.Primary {
						bar = min(bar, finder.PrimaryAttention)
					}
					found := asFound(t, story)
					pick := finder.pick(found)
					if pick.Unsettled && want.AIAnswer != nil {
						pick = finder.withRead(found, storyRead{Agreed: true, Direction: want.AIAnswer.Direction, Tickers: want.AIAnswer.Tickers})
					}
					switch {
					case want.Primary && !story.Validity.Primary:
						line += "; holds no primary source"
					case want.Reading != "" && story.Reading.Label != want.Reading:
						line += "; wants a reading of " + want.Reading
					case want.Pick == nil:
						return
					case story.Attention.Score < bar:
						line += fmt.Sprintf("; too quiet for the finder's bar of %.0f", bar)
					case pick.Why != "" || !slices.Contains(want.Pick.Symbols, pick.Symbol) || pick.Right != right:
						line += fmt.Sprintf("; the finder picked %q %q (%s) from %+v", pick.Symbol, pick.Right, pick.Why, found.Links)
					default:
						t.Logf("%s: %s %s through %q", story.Title, pick.Symbol, want.Pick.Right, pick.Through)
						return
					}
					seen = append(seen, line)
				}
				t.Fatalf("no story carrying %v gives what the event expects (%+v). Stories: %v", want.Tags, want, strings.Join(seen, "; "))
			})
		}
	}
}

// A rulebook saved before the finder could play through links or ask the AI apps gets both on.
func TestFinderRulesPickUpNewSettings(t *testing.T) {
	old := Rules{Finder: &FinderRules{On: true, MinAttention: 50, MinValidity: 60, MinSided: 3}}
	got := old.merged().Finder
	if !got.ThroughLinks || !got.AIRead || got.PrimaryAttention != PRIMARY_ATTENTION || got.Rev != FINDER_REV {
		t.Fatalf("an older finder was not brought up to date: %+v", got)
	}
	got.ThroughLinks = false
	if again := (Rules{Finder: got}).merged().Finder; again.ThroughLinks {
		t.Fatal("a setting the owner turned off came back on")
	}
}

// The AI apps only choose among the stocks a story already links, and never against the price.
func TestFinderReadStaysOnTheMap(t *testing.T) {
	story := foundStory{Links: []foundLink{
		{Symbol: "CRWD", Relation: "sector", Quoted: true, MovePct: 2.7, RelVolume: 1},
		{Symbol: "BTC-USD", Relation: "macro", Quoted: true, MovePct: -4},
	}}
	finder := DefaultFinder()
	off := finder.withRead(story, storyRead{Agreed: true, Direction: aicli.DIRECTION_UP, Tickers: []string{"LHX", "BTC-USD"}})
	if off.Why == "" {
		t.Fatalf("a stock off the map was picked: %+v", off)
	}
	against := finder.withRead(story, storyRead{Agreed: true, Direction: aicli.DIRECTION_DOWN, Tickers: []string{"CRWD"}})
	if against.Why == "" {
		t.Fatalf("puts were picked on a stock that is rising: %+v", against)
	}
	on := finder.withRead(story, storyRead{Agreed: true, Direction: aicli.DIRECTION_UP, Tickers: []string{"LHX", "CRWD"}})
	if on.Symbol != "CRWD" || on.Right != RIGHT_CALL || on.Through != THROUGH_AI {
		t.Fatalf("want CRWD calls through the AI read, got %+v", on)
	}
	if split := finder.withRead(story, storyRead{}); split.Why == "" {
		t.Fatalf("a play was picked with no agreement: %+v", split)
	}
}
