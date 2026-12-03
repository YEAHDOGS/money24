package news

import (
	"math"
	"net/http"
	"sort"
	"time"

	"github.com/YEAHDOGS/money24/engine/market"
)

const (
	// A move is price leading the news: an instrument on the link map far enough from its last close
	// that everything tied to it is worth a look, at any hour. Bitcoin sinking at midnight is a move
	// hours before the stocks that hold it can open.
	MOVE_STOCK_PCT   = 5.0 // a company's stock
	MOVE_COIN_PCT    = 4.0 // a coin, against its last daily close: the stocks that hold it move further
	MOVE_FUND_PCT    = 4.0 // a fund spreads the move over many holdings, and commodity funds swing 3% on an ordinary day
	MOVE_FUTURE_PCT  = 5.0
	MOVE_FX_PCT      = 1.5
	MAX_MOVES        = 12
	SESSION_REGULAR  = "regular"
	SESSION_EXTENDED = "extended" // before the open or after the close
	QUOTE_COIN       = "CRYPTOCURRENCY"
	QUOTE_FUTURE     = "FUTURE"
	QUOTE_CURRENCY   = "CURRENCY"
)

// MOVE_BARS is how far each kind of instrument has to move. An index (the VIX) is never a lead: it
// swings past any bar on an ordinary day.
var MOVE_BARS = map[string]float64{QUOTE_EQUITY: MOVE_STOCK_PCT, QUOTE_COIN: MOVE_COIN_PCT, QUOTE_ETF: MOVE_FUND_PCT,
	QUOTE_FUTURE: MOVE_FUTURE_PCT, QUOTE_CURRENCY: MOVE_FX_PCT}

// MoveLeg is one instrument in a moving chain, with its own move.
type MoveLeg struct {
	Symbol    string  `json:"symbol"`
	Relation  string  `json:"relation"`
	Sign      int     `json:"sign"`
	Why       string  `json:"why"`
	MovePct   float64 `json:"move_pct"`
	Session   string  `json:"session"`
	RelVolume float64 `json:"rel_volume"`
	Past      bool    `json:"past"` // it is past its own bar
}

// Move is a watchlist tag whose instruments are moving: the lead, and everything the tag ties to it.
type Move struct {
	Tag     string    `json:"tag"`
	Symbol  string    `json:"symbol"` // the lead: the tag's own instrument when it is past its bar, otherwise the leg furthest past
	MovePct float64   `json:"move_pct"`
	Session string    `json:"session"`
	Legs    []MoveLeg `json:"legs"`
	StoryID int64     `json:"story_id,omitempty"` // the loudest open story carrying the tag, when one explains it
	Story   string    `json:"story,omitempty"`
}

// Moves is the move board: every chain past its bar, the furthest first.
type Moves struct {
	QuotesAt *time.Time `json:"quotes_at"`
	Moves    []Move     `json:"moves"`
}

// moved is how far a quote is from its last regular close right now, and in which session. Outside
// the session Yahoo's regular move is the day already over, so the move before or after it counts.
func moved(q market.Tick) (float64, string) {
	if q.State != market.STATE_REGULAR && q.ExtPct != 0 {
		return roundTo(q.ExtPct, ROUND_RATIO), SESSION_EXTENDED
	}
	return roundTo(q.ChangePct, ROUND_RATIO), SESSION_REGULAR
}

// moves finds the chains past their bar. A tag whose moving legs an earlier, larger chain already
// holds is left out, so one event is one move.
func (b *storyBook) moves(now time.Time) Moves {
	b.mu.RLock()
	defer b.mu.RUnlock()
	out := Moves{Moves: []Move{}}
	if !b.quotesAt.IsZero() {
		at := b.quotesAt
		out.QuotesAt = &at
	}
	type scored struct {
		move   Move
		past   int
		score  float64
		direct bool // the lead is the tag's own instrument
	}
	found := []scored{}
	for tag, links := range b.reader.links {
		s := scored{move: Move{Tag: tag, Legs: []MoveLeg{}}}
		for _, l := range links {
			q, ok := b.quotes[l.Symbol]
			if !ok || q.Price <= 0 {
				continue
			}
			pct, session := moved(q)
			bar := MOVE_BARS[q.Type]
			leg := MoveLeg{Symbol: l.Symbol, Relation: l.Relation, Sign: l.Sign, Why: l.Why, MovePct: pct, Session: session,
				RelVolume: relVolume(q, now, b.zone), Past: bar > 0 && math.Abs(pct) >= bar}
			s.move.Legs = append(s.move.Legs, leg)
			if !leg.Past {
				continue
			}
			s.past++
			// Bitcoin leads its own chain however far the stocks that hold it have gone.
			direct := l.Relation == RELATION_SELF
			if over := math.Abs(pct) / bar; (direct && !s.direct) || (direct == s.direct && over > s.score) {
				s.score, s.direct, s.move.Symbol, s.move.MovePct, s.move.Session = over, direct, leg.Symbol, pct, session
			}
		}
		if s.past > 0 {
			found = append(found, s)
		}
	}
	sort.Slice(found, func(i, j int) bool {
		a, c := found[i], found[j]
		if a.past != c.past {
			return a.past > c.past
		}
		return a.score > c.score || (a.score == c.score && a.move.Tag < c.move.Tag)
	})
	stories := b.stories()
	covered := map[string]bool{}
	for _, s := range found {
		fresh := false
		for _, leg := range s.move.Legs {
			fresh = fresh || (leg.Past && !covered[leg.Symbol])
		}
		if !fresh || len(out.Moves) == MAX_MOVES {
			continue
		}
		for _, leg := range s.move.Legs {
			covered[leg.Symbol] = covered[leg.Symbol] || leg.Past
		}
		for _, story := range stories { // loudest first
			if sharesTag(story.Tags, []string{s.move.Tag}) && story.Attention.Score >= MOVER_QUIET {
				s.move.StoryID, s.move.Story = story.ID, story.Title
				break
			}
		}
		out.Moves = append(out.Moves, s.move)
	}
	return out
}

func (a *api) moveBoard(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, a.svc.stories.moves(time.Now()))
}
