package news

import "testing"

// One company's week is one saga, a story with no single subject follows a louder one it shares
// its words with, and a story belongs to the market its headlines name.
func TestSagasAndMarkets(t *testing.T) {
	r, err := loadStoryReader(nil)
	if err != nil {
		t.Fatal(err)
	}
	stories := []Story{
		{ID: 1, Tags: []string{"NVDA", "POLITICS"}, Words: []string{"nvidia", "boss", "lied"}},
		{ID: 2, Tags: []string{"POLITICS", "NVDA"}, Words: []string{"nvidia", "chief", "congress"}},
		{ID: 3, Tags: []string{"FED"}, Words: []string{"rate", "hike", "boj", "ueda"}, About: []Place{{ID: "JP", N: 4}, {ID: "US", N: 1}}},
		{ID: 4, Tags: []string{"FED", "JPY"}, Words: []string{"boj", "ueda", "hike", "yen"}, From: []Place{{ID: "US", N: 9}}},
		{ID: 5, Tags: []string{"FED"}, Words: []string{"rbi", "rate", "rupee"}, About: []Place{{ID: "IN", N: 2}}},
		{ID: 6, Tags: []string{"BTC"}, Words: []string{"bitcoin", "sinks"}},
	}
	r.sagas(stories)
	want := []string{"tag:NVDA", "tag:NVDA", "story:3", "story:3", "story:5", "tag:BTC"}
	for i, s := range stories {
		if s.Saga != want[i] {
			t.Errorf("story %d: saga %q, want %q", s.ID, s.Saga, want[i])
		}
	}
	stories[0].About = []Place{{ID: "CN", N: 5}}
	for id, market := range map[int]string{0: "us", 2: "japan", 3: "us", 4: "india", 5: ""} {
		if got := r.market(stories[id]); got != market {
			t.Errorf("story %d: market %q, want %q", stories[id].ID, got, market)
		}
	}
	if len(r.markets) != 6 {
		t.Errorf("markets.json lists %d markets, want 6", len(r.markets))
	}
}
