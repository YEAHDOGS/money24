package plays

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/YEAHDOGS/money24/engine/aicli"
	"github.com/YEAHDOGS/money24/engine/market"
)

const (
	// The idea desk thinks all day, at every hour. It reads the whole board (fresh notices, the
	// stories, what moves on its own) and asks the AI apps the question its owner asks a day late:
	// which stock does this move that the headline does not name? Every app proposes, then every app
	// votes on the pooled list. An idea is suggested only when more than one app would take it, the
	// stock has not already made the move, and it is not moving the other way. Nothing here trades:
	// a suggestion becomes a draft play when a person asks for one.
	IDEAS_FILE         = "ideas.json"
	IDEAS_KEEP         = 300
	IDEA_NEED          = 2   // apps that must take an idea before it is suggested
	IDEA_BAR           = 55  // the score an idea must reach
	IDEA_SPENT_PCT     = 6.0 // moved this far its way today: the edge is gone
	IDEA_AGAINST_PCT   = 2.0 // moving this far the other way: the market disagrees
	IDEA_HIT_PCT       = 3.0 // an idea paid when its stock went this far its way before it expired
	IDEA_HORIZON       = 5   // trading days an idea lives when no app gave a horizon
	IDEA_MAP_PER_STORY = 3   // tied stocks of one story that go on a ballot
	IDEA_PRICED_BAR    = 70  // the apps' own estimate of how much is already priced, past which points come off
	IDEA_ROUND         = 100 // moves are kept to two decimals
	// What moves the score away from the apps' own odds.
	IDEA_PTS_THIRD   = 10
	IDEA_PTS_PRIMARY = 10
	IDEA_PTS_MAP     = 5
	IDEA_PTS_TAPE    = 5
	IDEA_PTS_PRICED  = -15

	IDEA_WATCHING  = "watching"  // on file, under the bar
	IDEA_SUGGESTED = "suggested" // over the bar: on the list and the bell
	IDEA_SPENT     = "spent"     // the stock made the move before the desk could suggest it
	IDEA_PLAYED    = "played"    // a draft play was made from it
	IDEA_DROPPED   = "dropped"   // a person dismissed it, or the apps changed sides
	IDEA_EXPIRED   = "expired"   // its horizon passed
	IDEA_HIT       = "hit"
	IDEA_MISS      = "miss"

	TYPE_EQUITY = "EQUITY"
	TYPE_ETF    = "ETF"

	WHY_IDEA_ONE     = "%d of %d apps would take it: it needs %d"
	WHY_IDEA_SCORE   = "score %.0f is under %d"
	WHY_IDEA_AGAINST = "it is moving %+.1f%% today, the other way"
	WHY_IDEA_SPENT   = "it has already moved %+.1f%% today"
	WHY_IDEA_FLIPPED = "the apps changed sides"
	PART_ODDS        = "the apps' own odds, averaged"
	PART_THIRD       = "three or more apps would take it"
	PART_PRIMARY     = "the news comes from the body that made it"
	PART_MAP         = "the desk's map already ties this stock to the story"
	PART_TAPE        = "the stock is starting to move its way"
	PART_PRICED      = "the apps think most of the move is already made"
	BALLOT_PROPOSED  = "%d. %s %s, from %s \"%s\": %s"
	BALLOT_MAPPED    = "%d. %s, tied to %s \"%s\" on the desk's map (%s). No side proposed"
	BALLOT_TODAY     = " Today %+.1f%%."
)

// Whether an idea is still alive: watched or suggested.
var IDEA_OPEN = map[string]bool{IDEA_WATCHING: true, IDEA_SUGGESTED: true}

// IdeaBacker is one app that would take an idea.
type IdeaBacker struct {
	App      string    `json:"app"`
	Model    string    `json:"model,omitempty"`
	At       time.Time `json:"at"`
	Odds     float64   `json:"odds"`
	Priced   float64   `json:"priced"`
	Why      string    `json:"why,omitempty"`
	Proposed bool      `json:"proposed,omitempty"` // it named the idea itself, before the vote
}

// IdeaPart is one line of an idea's score.
type IdeaPart struct {
	Label  string  `json:"label"`
	Points float64 `json:"points"`
}

// Idea is one play the desk thought of: a stock, a side, and the chain from the news to it.
type Idea struct {
	ID          string       `json:"id"`
	At          time.Time    `json:"at"`
	UpdatedAt   time.Time    `json:"updated_at"`
	Symbol      string       `json:"symbol"`
	Direction   string       `json:"direction"` // up or down
	Status      string       `json:"status"`
	Why         string       `json:"why,omitempty"` // why it is not suggested
	StoryID     int64        `json:"story_id,omitempty"`
	Story       string       `json:"story"` // the news it comes from
	Primary     bool         `json:"primary,omitempty"`
	OnMap       bool         `json:"on_map,omitempty"`
	Chain       string       `json:"chain"`
	Kill        string       `json:"kill,omitempty"`
	HorizonDays int          `json:"horizon_days"`
	Backers     []IdeaBacker `json:"backers"`
	Asked       int          `json:"asked"` // apps that voted on it
	Score       float64      `json:"score"`
	Parts       []IdeaPart   `json:"parts"`
	PriceAt     float64      `json:"price_at"`  // the stock when the desk first thought of it
	Price       float64      `json:"price"`     // and now
	DayPct      float64      `json:"day_pct"`   // its move today, outside the session included
	SincePct    float64      `json:"since_pct"` // its move since, counted the idea's way
	BestPct     float64      `json:"best_pct"`  // the furthest it has gone the idea's way
	SuggestedAt time.Time    `json:"suggested_at,omitzero"`
	ExpiresAt   time.Time    `json:"expires_at"`
	Outcome     string       `json:"outcome,omitempty"` // hit or miss, once it has expired
	PlayID      string       `json:"play_id,omitempty"`
}

// ideaCandidate is one play on a ballot: proposed by an app, or taken from the desk's map.
type ideaCandidate struct {
	Ref         string
	Symbol      string
	Direction   string // empty when nobody proposed a side
	Chain       string
	Kill        string
	HorizonDays int
	By          []string // the apps that proposed it
	OnMap       bool
	DayPct      float64
	Quoted      bool
}

// ideaTally is a candidate after the vote.
type ideaTally struct {
	ideaCandidate
	Side    string
	Backers []IdeaBacker
	Asked   int
}

// optionable says whether a symbol can be a stock or fund with listed options, by its shape.
func optionable(symbol string) bool {
	return symbol != "" && !strings.ContainsAny(symbol, NOT_A_STOCK)
}

// ballot pools what the apps proposed with the stocks the desk's map ties to the board's biggest
// items: every proposal first, then the tied stocks of stories that hold a primary source, then
// those of stories gaining articles. One candidate a stock.
func ballot(board ideaBoard, proposals map[string][]aicli.Thought) []ideaCandidate {
	out, at := []ideaCandidate{}, map[string]int{}
	apps := make([]string, 0, len(proposals))
	for app := range proposals {
		apps = append(apps, app)
	}
	sort.Strings(apps)
	for _, app := range apps {
		for _, t := range proposals[app] {
			ref, known := board.Refs[t.Ref]
			if !known || !optionable(t.Ticker) {
				continue // an idea has to come from something on the board
			}
			i, seen := at[t.Ticker]
			if !seen {
				c := ideaCandidate{Ref: t.Ref, Symbol: t.Ticker, Direction: t.Direction, Chain: t.Chain, Kill: t.Kill, HorizonDays: t.HorizonDays}
				if l := slices.IndexFunc(ref.Links, func(l foundLink) bool { return l.Symbol == t.Ticker }); l >= 0 {
					c.OnMap, c.Quoted, c.DayPct = true, ref.Links[l].Quoted, ref.Links[l].MovePct
				}
				at[t.Ticker], out = len(out), append(out, c)
				i = len(out) - 1
			}
			if out[i].Direction != t.Direction {
				out[i].Direction = "" // two apps, two sides: the vote settles it
			}
			out[i].By = append(out[i].By, app)
		}
	}
	refs := make([]string, 0, len(board.Refs))
	for ref := range board.Refs {
		refs = append(refs, ref)
	}
	sort.Slice(refs, func(i, j int) bool {
		a, b := board.Refs[refs[i]], board.Refs[refs[j]]
		if a.Primary != b.Primary {
			return a.Primary
		}
		return a.At.After(b.At)
	})
	for _, name := range refs {
		ref, taken := board.Refs[name], 0
		if !ref.Primary && !ref.Rising {
			continue
		}
		for _, l := range ref.Links {
			_, seen := at[l.Symbol]
			if seen || !l.Quoted || !optionable(l.Symbol) || math.Abs(l.MovePct) >= IDEA_SPENT_PCT || taken >= IDEA_MAP_PER_STORY {
				continue
			}
			taken++
			at[l.Symbol], out = len(out), append(out, ideaCandidate{Ref: name, Symbol: l.Symbol, Chain: l.Why, OnMap: true, Quoted: true, DayPct: l.MovePct})
		}
	}
	return out[:min(len(out), aicli.MAX_BALLOT)]
}

// quoted gives every candidate its live move, so no app votes blind on a stock the board did not
// quote, and drops what turns out not to be a US stock or fund. With no quotes at all (the market
// data is down) the candidates stand as they are.
func quoted(cands []ideaCandidate, quotes map[string]market.Tick) []ideaCandidate {
	if len(quotes) == 0 {
		return cands
	}
	out := []ideaCandidate{}
	for _, c := range cands {
		q, ok := quotes[c.Symbol]
		price, day := livePrice(q)
		if !ok || price <= 0 || (q.Type != TYPE_EQUITY && q.Type != TYPE_ETF) {
			continue
		}
		c.Quoted, c.DayPct = true, day
		out = append(out, c)
	}
	return out
}

// ballotText words the candidates for the vote, numbered from 1.
func ballotText(board ideaBoard, cands []ideaCandidate) string {
	lines := []string{}
	for i, c := range cands {
		line := fmt.Sprintf(BALLOT_MAPPED, i+1, c.Symbol, c.Ref, board.Refs[c.Ref].Title, c.Chain)
		if len(c.By) > 0 {
			side := cmp.Or(c.Direction, "up or down")
			line = fmt.Sprintf(BALLOT_PROPOSED, i+1, c.Symbol, side, c.Ref, board.Refs[c.Ref].Title, c.Chain)
		}
		if c.Quoted {
			line += fmt.Sprintf(BALLOT_TODAY, c.DayPct)
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

// tally counts the votes: each candidate's side is the one more apps would take, and its backers
// are the apps that would take it on that side. Candidates nobody would take are left out.
func tally(cands []ideaCandidate, votes map[string][]aicli.Vote, models map[string]string, now time.Time) []ideaTally {
	out := []ideaTally{}
	for i, c := range cands {
		t := ideaTally{ideaCandidate: c}
		sides := map[string][]IdeaBacker{}
		for app, list := range votes {
			v := slices.IndexFunc(list, func(v aicli.Vote) bool { return v.N == i+1 })
			if v < 0 {
				continue
			}
			t.Asked++
			if list[v].Verdict != aicli.VERDICT_TAKE {
				continue
			}
			sides[list[v].Direction] = append(sides[list[v].Direction], IdeaBacker{App: app, Model: models[app], At: now.UTC(),
				Odds: list[v].Odds, Priced: list[v].Priced, Why: list[v].Why, Proposed: slices.Contains(c.By, app)})
		}
		t.Side = aicli.DIRECTION_UP
		if len(sides[aicli.DIRECTION_DOWN]) > len(sides[aicli.DIRECTION_UP]) {
			t.Side = aicli.DIRECTION_DOWN
		}
		t.Backers = sides[t.Side]
		if len(t.Backers) == 0 {
			continue
		}
		sort.Slice(t.Backers, func(a, b int) bool { return t.Backers[a].App < t.Backers[b].App })
		out = append(out, t)
	}
	return out
}

// livePrice is where a quote stands this minute and how far it is from the last regular close before
// today's session: outside the session the move made there counts too.
func livePrice(q market.Tick) (price, dayPct float64) {
	ext := 1 + q.ExtPct/PERCENT
	switch q.State {
	case market.STATE_REGULAR:
		return q.Price, q.ChangePct
	case market.STATE_PRE:
		return q.Price * ext, q.ExtPct
	}
	return q.Price * ext, ((1+q.ChangePct/PERCENT)*ext - 1) * PERCENT
}

// its turns a move into the idea's own direction: positive when the stock goes the idea's way.
func (x Idea) its(pct float64) float64 {
	if x.Direction == aicli.DIRECTION_DOWN {
		return -pct
	}
	return pct
}

// expiry is the close of the trading day `days` sessions after t, weekends skipped.
func expiry(t time.Time, days int) time.Time {
	day := t.In(MARKET_TZ)
	for left := days; left > 0; {
		day = day.AddDate(0, 0, 1)
		if wd := day.Weekday(); wd != time.Saturday && wd != time.Sunday {
			left--
		}
	}
	return time.Date(day.Year(), day.Month(), day.Day(), CLOSE_HOUR, 0, 0, 0, MARKET_TZ).UTC()
}

// reprice brings an idea up to the quote: its price, how far it has gone its way, and, once its
// horizon has passed, whether it paid.
func (x *Idea) reprice(q market.Tick, now time.Time) {
	price, day := livePrice(q)
	if price <= 0 {
		return
	}
	x.Price, x.DayPct = price, math.Round(day*IDEA_ROUND)/IDEA_ROUND
	if x.PriceAt > 0 {
		x.SincePct = math.Round(x.its((price/x.PriceAt-1)*PERCENT)*IDEA_ROUND) / IDEA_ROUND
		x.BestPct = math.Max(x.BestPct, x.SincePct)
	}
	if !IDEA_OPEN[x.Status] || now.Before(x.ExpiresAt) {
		return
	}
	x.Status, x.Outcome, x.UpdatedAt = IDEA_EXPIRED, IDEA_MISS, now.UTC()
	if x.BestPct >= IDEA_HIT_PCT {
		x.Outcome = IDEA_HIT
	}
}

// score weighs an open idea and decides whether it is suggested. The score starts at the apps' own
// odds and moves on what the desk can check itself.
func (x *Idea) score(now time.Time) {
	if !IDEA_OPEN[x.Status] || len(x.Backers) == 0 {
		return
	}
	odds, priced := 0.0, 0.0
	for _, b := range x.Backers {
		odds += b.Odds / float64(len(x.Backers))
		priced += b.Priced / float64(len(x.Backers))
	}
	x.Parts = []IdeaPart{{PART_ODDS, math.Round(odds)}}
	add := func(on bool, label string, points float64) {
		if on {
			x.Parts = append(x.Parts, IdeaPart{label, points})
		}
	}
	its := x.its(x.DayPct)
	add(len(x.Backers) > IDEA_NEED, PART_THIRD, IDEA_PTS_THIRD)
	add(x.Primary, PART_PRIMARY, IDEA_PTS_PRIMARY)
	add(x.OnMap, PART_MAP, IDEA_PTS_MAP)
	add(its >= MOVE_NOISE_PCT, PART_TAPE, IDEA_PTS_TAPE)
	add(priced >= IDEA_PRICED_BAR, PART_PRICED, IDEA_PTS_PRICED)
	x.Score = 0
	for _, p := range x.Parts {
		x.Score += p.Points
	}
	x.Score = math.Round(math.Min(math.Max(x.Score, 0), PERCENT))
	if x.Status == IDEA_SUGGESTED {
		return // once it has been put in front of a person it stays there until it expires
	}
	x.Why = ""
	switch {
	case its >= IDEA_SPENT_PCT:
		x.Status, x.Why, x.UpdatedAt = IDEA_SPENT, fmt.Sprintf(WHY_IDEA_SPENT, x.DayPct), now.UTC()
	case its <= -IDEA_AGAINST_PCT:
		x.Why = fmt.Sprintf(WHY_IDEA_AGAINST, x.DayPct)
	case len(x.Backers) < IDEA_NEED:
		x.Why = fmt.Sprintf(WHY_IDEA_ONE, len(x.Backers), x.Asked, IDEA_NEED)
	case x.Score < IDEA_BAR:
		x.Why = fmt.Sprintf(WHY_IDEA_SCORE, x.Score, IDEA_BAR)
	default:
		x.Status, x.SuggestedAt, x.UpdatedAt = IDEA_SUGGESTED, now.UTC(), now.UTC()
		// What it does from here is counted from the price a person could have acted on.
		x.PriceAt, x.SincePct, x.BestPct = x.Price, 0, 0
	}
}

// fold files a vote's results among the ideas on hand: a stock the desk is already watching gets
// its newest backers, a new one becomes an idea. A stock with no live quote as a stock or a fund
// is not one the desk can play. It returns the ideas, newest first.
func fold(ideas []Idea, tallies []ideaTally, board ideaBoard, quotes map[string]market.Tick, now time.Time) []Idea {
	for _, t := range tallies {
		q, ok := quotes[t.Symbol]
		price, _ := livePrice(q)
		if !ok || price <= 0 || (q.Type != TYPE_EQUITY && q.Type != TYPE_ETF) {
			continue
		}
		ref := board.Refs[t.Ref]
		i := slices.IndexFunc(ideas, func(x Idea) bool { return x.Symbol == t.Symbol && IDEA_OPEN[x.Status] })
		if i >= 0 && ideas[i].Direction != t.Side {
			ideas[i].Status, ideas[i].Why, ideas[i].UpdatedAt = IDEA_DROPPED, WHY_IDEA_FLIPPED, now.UTC()
			i = -1
		}
		if i < 0 {
			horizon := t.HorizonDays
			if horizon == 0 {
				horizon = IDEA_HORIZON
			}
			ideas = append([]Idea{{ID: NewID(now), At: now.UTC(), Symbol: t.Symbol, Direction: t.Side, Status: IDEA_WATCHING,
				StoryID: ref.StoryID, Story: ref.Title, Primary: ref.Primary, OnMap: t.OnMap, Chain: t.Chain, Kill: t.Kill,
				HorizonDays: horizon, PriceAt: price, ExpiresAt: expiry(now, horizon)}}, ideas...)
			i = 0
		}
		x := &ideas[i]
		x.Backers, x.Asked, x.UpdatedAt = t.Backers, t.Asked, now.UTC()
		// A stock taken from the map has no chain of its own until an app gives one.
		if !slices.ContainsFunc(t.Backers, func(b IdeaBacker) bool { return b.Proposed }) && len(t.By) == 0 {
			x.Chain = cmp.Or(t.Backers[0].Why, x.Chain)
		}
		x.reprice(q, now)
	}
	return ideas[:min(len(ideas), IDEAS_KEEP)]
}

// ideaAlert words a suggestion for the bell and the phone.
func ideaAlert(x Idea) Alert {
	side := map[bool]string{true: "calls", false: "puts"}[x.Direction == aicli.DIRECTION_UP]
	return Alert{Kind: ALERT_IDEA, Symbol: x.Symbol, StoryID: x.StoryID, MovePct: x.DayPct, Key: "idea " + x.ID,
		Title: fmt.Sprintf("Idea: %s %s, score %.0f", x.Symbol, side, x.Score),
		Body: fmt.Sprintf("%s\nFrom: %s\n%d of %d apps would take it. %s is %+.1f%% today.", x.Chain, x.Story,
			len(x.Backers), x.Asked, x.Symbol, x.DayPct)}
}
