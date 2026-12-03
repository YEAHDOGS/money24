package plays

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/YEAHDOGS/money24/engine/aicli"
	"github.com/YEAHDOGS/money24/engine/market"
)

const (
	// The AI read: when a story clears every bar but its headlines take no side (an agency notice
	// says "advises", not "surges"), the finder asks the AI apps which way its stocks move. Two must
	// agree, and the answer only chooses among the stocks the link map already ties to the story.
	FINDER_AI_TIMEOUT   = 40 * time.Second
	FINDER_AI_KEEP      = 3 * time.Hour // an answer stands this long before the story is asked again
	FINDER_AI_PER_DAY   = 40            // asks spend the owner's plans: this many stories a day at most
	FINDER_AI_RESERVE   = 10            // and this many of them are kept for stories that hold a primary source
	FINDER_AI_HEADLINES = 12
	FINDER_STORY        = "/api/stories/%d"
	FINDER_AI_TICKERS   = "\n\nStocks the desk already ties to this story: %s"
)

// storyRead is what the AI apps said about one story.
type storyRead struct {
	At        time.Time
	Agreed    bool
	Direction string
	Tickers   []string
	Reason    string
}

// finderReads remembers each story's read, and counts the day's asks.
type finderReads struct {
	mu    sync.Mutex
	reads map[int64]storyRead
	day   string
	asked int
}

// storyHeadlines reads a story's own headlines from newsd, newest articles included, for the AI apps.
func (s *Service) storyHeadlines(ctx context.Context, id int64) []string {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(s.NewsURL, "/")+fmt.Sprintf(FINDER_STORY, id), nil)
	if err != nil {
		return nil
	}
	res, err := s.HTTP.Do(req)
	if err != nil {
		return nil
	}
	defer res.Body.Close()
	var detail struct {
		Events []struct {
			Title string `json:"title"`
		} `json:"events"`
	}
	if res.StatusCode != http.StatusOK || json.NewDecoder(http.MaxBytesReader(nil, res.Body, FINDER_MAX_BODY)).Decode(&detail) != nil {
		return nil
	}
	out := []string{}
	for _, e := range detail.Events[:min(len(detail.Events), FINDER_AI_HEADLINES)] {
		out = append(out, e.Title)
	}
	return out
}

// readStory returns the AI apps' read of a story: the one on file while it is fresh, otherwise a new
// ask when mayAsk allows one. ok is false when there is no read: no AI, no ask allowed, or the day's
// asks are spent.
func (s *Service) readStory(ctx context.Context, story foundStory, now time.Time, mayAsk bool) (storyRead, bool) {
	if s.AI == nil || s.NewsURL == "" {
		return storyRead{}, false
	}
	r := &s.reads
	r.mu.Lock()
	defer r.mu.Unlock()
	if read, ok := r.reads[story.ID]; ok && now.Sub(read.At) < FINDER_AI_KEEP {
		return read, true
	}
	if day := now.In(MARKET_TZ).Format(market.EXPIRY_LAYOUT); day != r.day {
		r.day, r.asked, r.reads = day, 0, map[int64]storyRead{}
	}
	limit := FINDER_AI_PER_DAY
	if !story.Validity.Primary {
		limit -= FINDER_AI_RESERVE
	}
	if !mayAsk || r.asked >= limit {
		return storyRead{}, false
	}
	r.asked++
	symbols := []string{}
	for _, l := range story.Links {
		if !strings.ContainsAny(l.Symbol, NOT_A_STOCK) {
			symbols = append(symbols, l.Symbol)
		}
	}
	ask, cancel := context.WithTimeout(ctx, FINDER_AI_TIMEOUT)
	defer cancel()
	text := strings.Join(append([]string{story.Title}, s.storyHeadlines(ask, story.ID)...), "\n") + fmt.Sprintf(FINDER_AI_TICKERS, strings.Join(symbols, ", "))
	run := s.AI.Impact(ask, text)
	read := storyRead{At: now.UTC(), Agreed: run.Agreed && run.Consensus != nil}
	if read.Agreed {
		read.Direction, read.Tickers, read.Reason = run.Consensus.Direction, run.Consensus.Tickers, run.Consensus.Reason
	}
	r.reads[story.ID] = read
	return read, true
}

// withRead turns the apps' answer into a pick: the first stock they name that the story links,
// on the side they agree on. An answer never adds a stock the link map does not hold.
func (f FinderRules) withRead(s foundStory, r storyRead) finderPick {
	if !r.Agreed || (r.Direction != aicli.DIRECTION_UP && r.Direction != aicli.DIRECTION_DOWN) {
		return finderPick{Why: "the headlines take no side and the AI apps did not agree on one"}
	}
	right := map[bool]string{true: RIGHT_CALL, false: RIGHT_PUT}[r.Direction == aicli.DIRECTION_UP]
	why := fmt.Sprintf("the AI apps say %s on %s, and the story links none of them", r.Direction, strings.Join(r.Tickers, ", "))
	for _, t := range r.Tickers {
		i := slices.IndexFunc(s.Links, func(l foundLink) bool { return l.Symbol == t && l.Quoted })
		switch {
		case i < 0 || strings.ContainsAny(t, NOT_A_STOCK):
		case f.MoveMustAgree && s.Links[i].against(right):
			why = fmt.Sprintf("the AI apps say %s on %s, and it is moving %+.1f%%", r.Direction, t, s.Links[i].MovePct)
		default:
			return finderPick{Symbol: t, Right: right, Through: THROUGH_AI}
		}
	}
	return finderPick{Why: why}
}
