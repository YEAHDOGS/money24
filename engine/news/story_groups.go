package news

import (
	"fmt"
	"slices"
	"strings"
)

const (
	MARKETS_FILE = "markets.json"
	// A saga is every story on one subject: the board shows it as one row with the rest folded under
	// it, so one company's bad week cannot take the whole screen. Stories tagged with a single
	// instrument (a stock, a coin) are that instrument's saga; any other story follows a louder one
	// when they share a tag and enough of the words their headlines group on.
	SAGA_TAG    = "tag:%s"
	SAGA_STORY  = "story:%d"
	SAGA_SHARED = 3
	// MARKET_FLOOR is how many stories each market keeps on a board past its limit, however quiet.
	MARKET_FLOOR = 3
)

// MarketRegion is one stock market the board always shows: an entry of markets.json.
type MarketRegion struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Countries []string `json:"countries"`
}

// MarketCount is one market and how many open stories belong to it.
type MarketCount struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Stories int    `json:"stories"`
}

// subjects returns the tags that name one instrument: its direct link carries the tag's own symbol
// (NVDA, or BTC-USD for BTC). A theme (FED, CHIPS) or a tag played through a fund (USD) is not one.
func subjects(links map[string][]Link) map[string]bool {
	out := map[string]bool{}
	for tag, list := range links {
		for _, l := range list {
			out[tag] = out[tag] || (l.Relation == RELATION_SELF && strings.HasPrefix(l.Symbol, tag))
		}
	}
	return out
}

// market returns the market a story belongs to: the one its company is listed on, else the one its
// headlines name most, else the one its outlets publish from, else none. Ties go to the market
// listed first.
func (r *storyReader) market(s Story) string {
	for _, tag := range s.Tags {
		// A stock's tag is its own symbol; a coin's (BTC for BTC-USD) is listed nowhere.
		if r.subjects[tag] && slices.ContainsFunc(r.links[tag], func(l Link) bool { return l.Symbol == tag }) {
			return r.listed
		}
	}
	for _, places := range [][]Place{s.About, s.From} {
		counts := map[string]int{}
		for _, p := range places {
			if id := r.marketOf[p.ID]; id != "" {
				counts[id] += p.N
			}
		}
		best := ""
		for _, m := range r.markets {
			if counts[m.ID] > counts[best] {
				best = m.ID
			}
		}
		if best != "" {
			return best
		}
	}
	return ""
}

// sagas names the saga of each story on a board, in place. The stories arrive loudest first, so a
// saga's first story is its loudest and the one the rest follow.
func (r *storyReader) sagas(stories []Story) {
	heads := []int{} // stories with no single subject, which a quieter one may follow
	for i := range stories {
		s := &stories[i]
		for _, tag := range s.Tags {
			if r.subjects[tag] && s.Saga == "" {
				s.Saga = fmt.Sprintf(SAGA_TAG, tag)
			}
		}
		if s.Saga != "" {
			continue
		}
		words := slices.Sorted(slices.Values(s.Words))
		for _, h := range heads {
			head := stories[h]
			if sharesTag(s.Tags, head.Tags) && shared(words, slices.Sorted(slices.Values(head.Words))) >= SAGA_SHARED {
				s.Saga = head.Saga
				break
			}
		}
		if s.Saga == "" {
			s.Saga = fmt.Sprintf(SAGA_STORY, s.ID)
			heads = append(heads, i)
		}
	}
}
