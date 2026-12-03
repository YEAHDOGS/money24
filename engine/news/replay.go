package news

import (
	"cmp"
	"fmt"
	"sort"
	"time"

	"github.com/YEAHDOGS/money24/engine/market"
)

const REPLAY_URL = "replay:%d" // a replayed headline has no address; this keeps each one apart

// ReplayHeadline is one headline as it ran: when, on which feed, from which outlet.
type ReplayHeadline struct {
	At     time.Time
	Feed   string // a source id from sources.json when it came from one of ours
	Source string
	Kind   string // news unless said
	Title  string
}

// Replay is what the service would have shown at one moment in the past.
type Replay struct {
	Stories []Story // loudest first
	Moves   []Move
}

// ReplayAt runs past headlines and quotes through the live grouping, tags, links, readings and move
// bars, as of at. A tuning event is replayed with it, so a miss that was fixed stays fixed
// (engine/tuning). Headlines later than at are left out.
func ReplayAt(headlines []ReplayHeadline, quotes []market.Tick, at time.Time) (Replay, error) {
	sources, err := LoadSources("")
	if err != nil {
		return Replay{}, err
	}
	tagger, err := LoadTagger("")
	if err != nil {
		return Replay{}, err
	}
	b, err := newStoryBook(sources)
	if err != nil {
		return Replay{}, err
	}
	sort.SliceStable(headlines, func(i, j int) bool { return headlines[i].At.Before(headlines[j].At) })
	for i, h := range headlines {
		if h.At.After(at) {
			continue
		}
		b.add(StoredEvent{ID: int64(i + 1), SeenAt: h.At, Event: Event{Feed: h.Feed, Source: h.Source,
			Kind: cmp.Or(h.Kind, KIND_NEWS), Title: h.Title, URL: fmt.Sprintf(REPLAY_URL, i), Tags: tagger.match(h.Title)}})
	}
	for _, q := range quotes {
		b.quotes[q.Symbol] = q
	}
	b.quotesAt = at
	for i, c := range b.refresh(at) {
		c.id = int64(i + 1)
		c.story.ID = c.id
	}
	return Replay{Stories: b.stories(), Moves: b.moves(at).Moves}, nil
}
