package plays

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/YEAHDOGS/money24/engine/calendar"
)

const (
	// The board is what the idea desk shows the AI apps: every fresh notice, the stories the wires
	// are running now, what each is already tied to with its move, and what is moving on its own.
	IDEAS_STORIES_PATH = "/api/stories?lang=en&limit=200"
	IDEAS_NOTICES_PATH = "/api/events?primary=1&limit=300"
	IDEAS_FRESH        = 24 * time.Hour // a story first seen longer ago is yesterday's news, unless it is rising again
	IDEAS_NOTICE_FRESH = 12 * time.Hour
	IDEAS_NOTICE_OLD   = 24 * time.Hour // a notice published longer ago is a page the feed dug up, not news
	IDEAS_MAX_STORIES  = 30
	IDEAS_MAX_NOTICES  = 15
	IDEAS_MAX_MOVES    = 8
	IDEAS_ALSO         = 2   // further headlines shown under a story's title
	IDEAS_SUMMARY      = 220 // characters of a notice's own summary
	IDEAS_MAX_LINKS    = 6
	REF_STORY          = "S"
	REF_NOTICE         = "N"
	REF_MOVE           = "M"
	TREND_RISING       = "rising"
	BOARD_TIME         = "Mon Jan 2, 3:04 PM"
	BOARD_NOW          = "Now: %s New York. US stocks: %s.\n"
	BOARD_NOTICES      = "\nNOTICES (published by the body itself, newest first):\n"
	BOARD_STORIES      = "\nSTORIES (what is being written about now first):\n"
	BOARD_MOVES        = "\nMOVING ON ITS OWN (past the desk's bar, at any hour):\n"
	BOARD_EMPTY        = "nothing fresh"
)

// ideaNotice is one event a primary source published itself.
type ideaNotice struct {
	ID          int64      `json:"id"`
	SeenAt      time.Time  `json:"seen_at"`
	PublishedAt *time.Time `json:"published_at"`
	Source      string     `json:"source"`
	Title       string     `json:"title"`
	Summary     string     `json:"summary"`
}

// ideaRef is what a label on the board stands for, so an app's answer can be traced to its story.
type ideaRef struct {
	StoryID int64
	Title   string
	At      time.Time // when the desk first saw it
	Primary bool
	Rising  bool // it is gaining articles this hour
	Links   []foundLink
}

// ideaBoard is one pass's reading of the world: the text the apps get and what its labels mean.
type ideaBoard struct {
	Text string
	Refs map[string]ideaRef
	// Key changes when there is something new to think about: a story, a notice or a chain.
	Key string
	// Urgent changes when what is new cannot wait: a notice, a story holding one, a chain past its bar.
	Urgent string
}

// boardInputs is what newsd had on one pass.
type boardInputs struct {
	Stories []foundStory
	Notices []ideaNotice
	Moves   []moveChain
}

// newsJSON reads one newsd route into out.
func (s *Service) newsJSON(ctx context.Context, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(s.NewsURL, "/")+path, nil)
	if err != nil {
		return err
	}
	res, err := s.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("newsd %s: HTTP %d", path, res.StatusCode)
	}
	return json.NewDecoder(http.MaxBytesReader(nil, res.Body, FINDER_MAX_BODY)).Decode(out)
}

// freshStories keeps the stories worth thinking about, what is being written now first: those
// holding a primary source, then the ones gaining articles this hour, then the newest.
func freshStories(stories []foundStory, now time.Time) []foundStory {
	out := []foundStory{}
	for _, st := range stories {
		if now.Sub(st.FirstSeen) <= IDEAS_FRESH || st.Attention.Trend == TREND_RISING {
			out = append(out, st)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		switch {
		case a.Validity.Primary != b.Validity.Primary:
			return a.Validity.Primary
		case a.Attention.LastHour != b.Attention.LastHour:
			return a.Attention.LastHour > b.Attention.LastHour
		}
		return a.FirstSeen.After(b.FirstSeen)
	})
	return out[:min(len(out), IDEAS_MAX_STORIES)]
}

// freshNotices keeps the notices seen lately that were also published lately, newest first.
func freshNotices(notices []ideaNotice, now time.Time) []ideaNotice {
	out := []ideaNotice{}
	for _, n := range notices {
		old := n.PublishedAt != nil && now.Sub(*n.PublishedAt) > IDEAS_NOTICE_OLD
		if now.Sub(n.SeenAt) <= IDEAS_NOTICE_FRESH && !old && len(out) < IDEAS_MAX_NOTICES {
			out = append(out, n)
		}
	}
	return out
}

// ago words a duration the way a person says it: 40m, 3h, 2d.
func ago(d time.Duration) string {
	switch {
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(math.Max(d.Minutes(), 1)))
	case d < 2*24*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	}
	return fmt.Sprintf("%dd", int(d.Hours()/24))
}

// linkLine words one tied instrument: its move today and its volume against its usual pace.
func linkLine(l foundLink) string {
	line := fmt.Sprintf("%s %+.1f%%", l.Symbol, l.MovePct)
	if l.RelVolume > 0 {
		line += fmt.Sprintf(" (%.1fx volume)", l.RelVolume)
	}
	if l.Sign < 0 {
		line += " [moves against the story]"
	}
	return line
}

// sessionLine says where the US stock session stands, for an app deciding what can still be traded.
func sessionLine(now time.Time) string {
	day := calendar.On(now)
	if day.Session != calendar.SESSION_CLOSED && !now.Before(day.Opens) && now.Before(day.Closes) {
		return "open, closes in " + ago(day.Closes.Sub(now))
	}
	return "closed, next open in " + ago(day.NextOpen.Sub(now))
}

// board writes the board from the fresh stories (each with its further headlines), the notices and
// the chains on the move board.
func (in boardInputs) board(also map[int64][]string, now time.Time) ideaBoard {
	b := ideaBoard{Refs: map[string]ideaRef{}}
	var text, key, urgent strings.Builder
	fmt.Fprintf(&text, BOARD_NOW, now.In(MARKET_TZ).Format(BOARD_TIME), sessionLine(now))
	if len(in.Notices) > 0 {
		text.WriteString(BOARD_NOTICES)
	}
	for _, n := range in.Notices {
		ref := fmt.Sprintf("%s%d", REF_NOTICE, n.ID)
		b.Refs[ref] = ideaRef{Title: n.Source + ": " + n.Title, At: n.SeenAt, Primary: true}
		fmt.Fprintf(&key, "%s ", ref)
		fmt.Fprintf(&urgent, "%s ", ref)
		fmt.Fprintf(&text, "%s [%s ago] %s: %s", ref, ago(now.Sub(n.SeenAt)), n.Source, n.Title)
		if summary := strings.Join(strings.Fields(n.Summary), " "); summary != "" && summary != n.Title {
			text.WriteString(" -- " + summary[:min(len(summary), IDEAS_SUMMARY)])
		}
		text.WriteString("\n")
	}
	if len(in.Stories) > 0 {
		text.WriteString(BOARD_STORIES)
	}
	for _, st := range in.Stories {
		ref := fmt.Sprintf("%s%d", REF_STORY, st.ID)
		b.Refs[ref] = ideaRef{StoryID: st.ID, Title: st.Title, At: st.FirstSeen, Primary: st.Validity.Primary,
			Rising: st.Attention.Trend == TREND_RISING, Links: st.Links}
		fmt.Fprintf(&key, "%s ", ref)
		facts := fmt.Sprintf("%s old, %d articles, %d outlets, %s", ago(now.Sub(st.FirstSeen)), st.Articles, st.Outlets, st.Attention.Trend)
		if st.Validity.Primary {
			facts += ", holds a primary source"
			fmt.Fprintf(&urgent, "%s ", ref)
		}
		fmt.Fprintf(&text, "%s [%s] %s\n", ref, facts, st.Title)
		if more := also[st.ID]; len(more) > 0 {
			fmt.Fprintf(&text, "  also: %s\n", strings.Join(more, " | "))
		}
		tied := []string{}
		for _, l := range st.Links[:min(len(st.Links), IDEAS_MAX_LINKS)] {
			if l.Quoted {
				tied = append(tied, linkLine(l))
			}
		}
		if len(tied) > 0 {
			fmt.Fprintf(&text, "  on the desk's map: %s\n", strings.Join(tied, ", "))
		}
	}
	if len(in.Moves) > 0 {
		text.WriteString(BOARD_MOVES)
	}
	for i, m := range in.Moves[:min(len(in.Moves), IDEAS_MAX_MOVES)] {
		// A chain is an item of its own: price leads the news overnight, and its legs are what can be played.
		ref := fmt.Sprintf("%s%d", REF_MOVE, i+1)
		item := ideaRef{StoryID: m.StoryID, Title: fmt.Sprintf("%s %+.1f%%", m.Symbol, m.MovePct), At: now, Rising: true}
		legs := []string{}
		for _, l := range m.Legs {
			item.Links = append(item.Links, foundLink{Symbol: l.Symbol, Why: l.Why, MovePct: l.MovePct, Quoted: true, Sign: 1})
			if l.Symbol != m.Symbol {
				legs = append(legs, fmt.Sprintf("%s %+.1f%%", l.Symbol, l.MovePct))
			}
		}
		b.Refs[ref] = item
		// A chain is the same chain while it keeps its side: its size changing is not news.
		side := map[bool]string{true: "up", false: "down"}[m.MovePct > 0]
		fmt.Fprintf(&key, "%s %s ", m.Tag, side)
		fmt.Fprintf(&urgent, "%s %s ", m.Tag, side)
		fmt.Fprintf(&text, "%s %s %+.1f%%", ref, m.Symbol, m.MovePct)
		if m.Session != MOVE_IN_SESSION {
			text.WriteString(" outside the stock session")
		}
		if len(legs) > 0 {
			text.WriteString(", with " + strings.Join(legs, ", "))
		}
		if m.Story != "" {
			text.WriteString(". Story: " + m.Story)
		}
		text.WriteString("\n")
	}
	if len(b.Refs) == 0 && len(in.Moves) == 0 {
		text.WriteString(BOARD_EMPTY)
	}
	b.Text, b.Key, b.Urgent = text.String(), key.String(), urgent.String()
	return b
}

// boardInputs reads the board's parts from newsd: the fresh stories, the notices and the move board.
func (s *Service) boardInputs(ctx context.Context, now time.Time) (boardInputs, error) {
	var stories struct {
		Stories []foundStory `json:"stories"`
	}
	if err := s.newsJSON(ctx, IDEAS_STORIES_PATH, &stories); err != nil {
		return boardInputs{}, err
	}
	// The notices and the move board are extras: a newsd too old to serve them still gets its stories read.
	notices := []ideaNotice{}
	_ = s.newsJSON(ctx, IDEAS_NOTICES_PATH, &notices)
	var moves struct {
		Moves []moveChain `json:"moves"`
	}
	_ = s.newsJSON(ctx, ALERTS_MOVES, &moves)
	return boardInputs{Stories: freshStories(stories.Stories, now), Notices: freshNotices(notices, now), Moves: moves.Moves}, nil
}

// alsoFor reads, for each story, up to IDEAS_ALSO headlines that say something its title does not.
func (s *Service) alsoFor(ctx context.Context, stories []foundStory) map[int64][]string {
	also := map[int64][]string{}
	for _, st := range stories {
		if st.Articles < 2 {
			continue
		}
		for _, h := range s.storyHeadlines(ctx, st.ID) {
			if !strings.EqualFold(h, st.Title) && len(also[st.ID]) < IDEAS_ALSO {
				also[st.ID] = append(also[st.ID], h)
			}
		}
	}
	return also
}
