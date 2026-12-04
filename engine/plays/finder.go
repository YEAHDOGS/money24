package plays

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/YEAHDOGS/money24/engine/calendar"
	"github.com/YEAHDOGS/money24/engine/market"
)

const (
	// The finder is the part of Money 24 that works with nobody at the keyboard: it reads the stories
	// newsd grouped, and where a loud, well-sourced story leans one way on a stock, it drafts the
	// option play and trades it. It never trades through a blocking rule.
	FINDER_EVERY    = 5 * time.Minute
	FINDER_TIMEOUT  = 90 * time.Second // one pass may wait on the AI apps for one story
	FINDER_STORIES  = "/api/stories?tradable=1&limit=40"
	FINDER_MAX_BODY = 4 << 20
	FOUND_BY_FINDER = "finder"
	FINDER_CATEGORY = "Found from news"
	FINDER_SOURCE   = "Money 24 stories"
	// What a pass was doing, and what it decided about a story.
	FINDER_LOOKING  = "looking"
	FINDER_OFF      = "off"
	FINDER_CLOSED   = "closed"
	FINDER_FULL     = "full"
	FINDER_PAUSED   = "paused"
	FINDER_ERROR    = "error"
	FINDER_OPENED   = "opened"
	FINDER_DRAFTED  = "drafted"
	FINDER_SKIPPED  = "skipped"
	ANGLE_BULLISH   = "bullish"
	ANGLE_BEARISH   = "bearish"
	RELATION_DIRECT = "direct"
	DAY_SECONDS     = 24 * 60 * 60
	MOVE_NOISE_PCT  = 0.5   // a move smaller than this says nothing about direction
	NOT_A_STOCK     = "=-^" // futures, coins and indexes carry one of these in their symbol: no listed options here
	// FINDER_REV counts the finder's rulebook: a rulebook saved before a setting existed gets its default.
	FINDER_REV = 2
	// A leg trading at this many times its pace is one the market has already picked.
	CARRIER_PACE = 1.5
	// A story holding a primary source (an agency's own notice) is quiet by nature: it clears this bar.
	PRIMARY_ATTENTION = 20
	THROUGH_AI        = "AI read"
)

// FinderRules is the finder's part of the rulebook.
type FinderRules struct {
	On           bool     `json:"on"`
	Readings     []string `json:"readings"`      // the coverage-against-volume readings that may open a play
	MinAttention float64  `json:"min_attention"` // 0 to 100
	MinValidity  float64  `json:"min_validity"`  // 0 to 100
	MaxPerDay    int      `json:"max_per_day"`
	MinDays      int      `json:"min_days"`      // the nearest expiry at least this many days out
	OTMPct       float64  `json:"otm_pct"`       // how far past the stock price the strike is picked
	OpenWaitMin  int      `json:"open_wait_min"` // minutes after the open before it looks
	CloseWaitMin int      `json:"close_wait_min"`
	// A story's angle is a count of loaded headline words, and words get it wrong. So the finder asks for
	// more than a label: enough headlines on that side, and a price that is not moving the other way.
	MinSided      int  `json:"min_sided"`       // headlines that must take the play's side
	MoveMustAgree bool `json:"move_must_agree"` // skip when the instrument is moving against the angle
	// MaxDayLossUSD pauses the finder for the day once the plays closed today have lost this much. 0 never pauses.
	MaxDayLossUSD float64 `json:"max_day_loss_usd"`
	// ThroughLinks plays a story on a linked stock when it has no direct one with listed options: a
	// sector notice names no company, and bitcoin has no options here but the stocks that hold it do.
	ThroughLinks bool `json:"through_links"`
	// AIRead puts a story to the AI apps when its headlines do not settle a direction. Two must agree.
	AIRead bool `json:"ai_read"`
	// PrimaryAttention is the attention bar for a story that holds a primary source. 0: the usual bar.
	PrimaryAttention float64 `json:"primary_attention"`
	Rev              int     `json:"rev"`
}

// DefaultFinder is how the finder runs until the rulebook says otherwise.
func DefaultFinder() *FinderRules {
	return &FinderRules{On: true, Readings: []string{"early", "confirmed"}, MinAttention: 50, MinValidity: 60,
		MaxPerDay: 6, MinDays: 7, OTMPct: 2, OpenWaitMin: 15, CloseWaitMin: 15, MinSided: 3, MoveMustAgree: true, MaxDayLossUSD: 150,
		ThroughLinks: true, AIRead: true, PrimaryAttention: PRIMARY_ATTENTION, Rev: FINDER_REV}
}

// current gives a finder saved before FINDER_REV the settings added since, at their defaults.
func (f *FinderRules) current() *FinderRules {
	if f.Rev < FINDER_REV {
		f.ThroughLinks, f.AIRead, f.PrimaryAttention, f.Rev = true, true, PRIMARY_ATTENTION, FINDER_REV
	}
	return f
}

// foundLink is one instrument a newsd story can move, as the finder reads it.
type foundLink struct {
	Symbol    string  `json:"symbol"`
	Relation  string  `json:"relation"`
	Sign      int     `json:"sign"`
	Angle     string  `json:"angle"`
	Why       string  `json:"why"`
	Quoted    bool    `json:"quoted"`
	RelVolume float64 `json:"rel_volume"`
	MovePct   float64 `json:"move_pct"`
}

// against says whether the instrument is moving the other way from a side, by more than noise.
func (l foundLink) against(right string) bool {
	return math.Abs(l.MovePct) >= MOVE_NOISE_PCT && ((right == RIGHT_CALL) == (l.MovePct < 0))
}

// foundStory is the part of a newsd story the finder reads.
type foundStory struct {
	ID        int64     `json:"id"`
	FirstSeen time.Time `json:"first_seen"`
	Title     string    `json:"title"`
	Tags      []string  `json:"tags"`
	Articles  int       `json:"articles"`
	Outlets   int       `json:"outlets"`
	Angle     struct {
		Bullish int `json:"bullish"`
		Bearish int `json:"bearish"`
	} `json:"angle"`
	Attention struct {
		Score    float64 `json:"score"`
		LastHour int     `json:"last_hour"`
		Trend    string  `json:"trend"`
	} `json:"attention"`
	Validity struct {
		Score       float64 `json:"score"`
		Independent int     `json:"independent"`
		Primary     bool    `json:"primary"`
	} `json:"validity"`
	Links   []foundLink `json:"links"`
	Reading struct {
		Label  string `json:"label"`
		Symbol string `json:"symbol"`
	} `json:"reading"`
}

// sessionOpen says whether the US stock session is open with the finder's waits on both ends. The
// trading calendar knows the holidays and the 1 PM half days, so the finder never looks on either.
func (f FinderRules) sessionOpen(now time.Time) bool {
	day := calendar.On(now)
	if day.Session == calendar.SESSION_CLOSED {
		return false
	}
	from := day.Opens.Add(time.Duration(f.OpenWaitMin) * time.Minute)
	until := day.Closes.Add(-time.Duration(f.CloseWaitMin) * time.Minute)
	return !now.Before(from) && now.Before(until)
}

// finderPick is what the finder decided about one story: the instrument and side to play, or why not.
type finderPick struct {
	Symbol string
	Right  string
	Why    string // set when there is no play
	// Unsettled: the story clears every bar and has a stock to play, but its headlines do not say
	// which way. That is a question for the AI apps.
	Unsettled bool
	Through   string // how the play reached its stock when the story does not name it directly
}

// carrier is the stock a story is played on: its direct instrument when that has listed options,
// otherwise, through the link map, the linked stock moving furthest among those trading above their pace.
func (f FinderRules) carrier(s foundStory) (*foundLink, string) {
	for i, l := range s.Links {
		if l.Symbol != s.Reading.Symbol || l.Relation != RELATION_DIRECT {
			continue
		}
		if !strings.ContainsAny(l.Symbol, NOT_A_STOCK) {
			return &s.Links[i], ""
		}
		if !f.ThroughLinks {
			return nil, l.Symbol + " has no listed options here"
		}
	}
	if !f.ThroughLinks {
		return nil, "no directly linked instrument has a quote"
	}
	var best *foundLink
	for i, l := range s.Links {
		sided := l.Angle == ANGLE_BULLISH || l.Angle == ANGLE_BEARISH
		right := map[bool]string{true: RIGHT_CALL, false: RIGHT_PUT}[l.Angle == ANGLE_BULLISH]
		if strings.ContainsAny(l.Symbol, NOT_A_STOCK) || !l.Quoted || l.RelVolume == 0 || (sided && f.MoveMustAgree && l.against(right)) {
			continue
		}
		busy := l.RelVolume >= CARRIER_PACE
		switch {
		case best == nil, busy && best.RelVolume < CARRIER_PACE:
			best = &s.Links[i]
		case busy == (best.RelVolume >= CARRIER_PACE) && math.Abs(l.MovePct) > math.Abs(best.MovePct):
			best = &s.Links[i]
		}
	}
	if best == nil {
		return nil, "no linked stock with listed options is moving its way"
	}
	return best, ""
}

// pick says whether a story is worth a play, and on which instrument and side. When it is not,
// Why says so in words, for the finder's log.
func (f FinderRules) pick(s foundStory) finderPick {
	switch {
	case s.Validity.Score < f.MinValidity:
		return finderPick{Why: fmt.Sprintf("validity %.0f is under %.0f", s.Validity.Score, f.MinValidity)}
	case !slices.Contains(f.Readings, s.Reading.Label):
		return finderPick{Why: fmt.Sprintf("coverage against volume reads %s", s.Reading.Label)}
	}
	l, why := f.carrier(s)
	if l == nil {
		return finderPick{Why: why}
	}
	p := finderPick{Symbol: l.Symbol, Right: RIGHT_CALL}
	if l.Relation != RELATION_DIRECT || l.Symbol != s.Reading.Symbol {
		p.Through = l.Relation
	}
	// The headlines on the story's own side: a link with a minus sign turns the story's side around.
	sided := s.Angle.Bullish
	if (l.Angle == ANGLE_BEARISH) == (l.Sign >= 0) {
		sided = s.Angle.Bearish
	}
	if l.Angle == ANGLE_BEARISH {
		p.Right = RIGHT_PUT
	}
	switch {
	case l.Angle != ANGLE_BULLISH && l.Angle != ANGLE_BEARISH:
		p.Why, p.Unsettled = "its angle is "+l.Angle, true
	case sided < f.MinSided:
		p.Why, p.Unsettled = fmt.Sprintf("%d headlines take its side, needs %d", sided, f.MinSided), true
	case f.MoveMustAgree && l.against(p.Right):
		p.Why, p.Unsettled = fmt.Sprintf("%s is moving %+.1f%%, against a %s story", l.Symbol, l.MovePct, l.Angle), true
	}
	return p
}

// FinderNote is what the finder decided about one story on its last pass.
type FinderNote struct {
	StoryID int64  `json:"story_id"`
	Title   string `json:"title"`
	Symbol  string `json:"symbol,omitempty"`
	Outcome string `json:"outcome"` // opened, drafted or skipped
	Why     string `json:"why,omitempty"`
	PlayID  string `json:"play_id,omitempty"`
}

// FinderStatus is the finder's last pass, for the Rules tab: nothing it does is hidden.
type FinderStatus struct {
	At      time.Time    `json:"at"`
	State   string       `json:"state"` // looking, off, closed (the session), full (the day's count), paused (the day's loss) or error
	Why     string       `json:"why,omitempty"`
	Today   int          `json:"today"`   // plays it opened today
	DayPnL  float64      `json:"day_pnl"` // every play closed today, in dollars
	Notes   []FinderNote `json:"notes"`   // the stories loud enough to be looked at, loudest first
	NextAt  time.Time    `json:"next_at"`
	EveryMs int64        `json:"every_ms"`
}

// finderLog holds the last pass for the API.
type finderLog struct {
	mu   sync.Mutex
	last FinderStatus
}

func (l *finderLog) set(st FinderStatus) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.last = st
}

// FinderStatus returns the finder's last pass.
func (s *Service) FinderStatus() FinderStatus {
	s.finder.mu.Lock()
	defer s.finder.mu.Unlock()
	return s.finder.last
}

// stories reads the tradable stories from newsd, loudest first.
func (s *Service) stories(ctx context.Context) ([]foundStory, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(s.NewsURL, "/")+FINDER_STORIES, nil)
	if err != nil {
		return nil, err
	}
	res, err := s.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("newsd stories: HTTP %d", res.StatusCode)
	}
	var board struct {
		Stories []foundStory `json:"stories"`
	}
	err = json.NewDecoder(http.MaxBytesReader(nil, res.Body, FINDER_MAX_BODY)).Decode(&board)
	return board.Stories, err
}

// pickContract chooses the option for a story: the first expiry at least MinDays out, and the strike
// with a two-sided quote nearest to OTMPct past the stock price.
func (s *Service) pickContract(ctx context.Context, symbol, right string, f FinderRules, now time.Time) (Contract, error) {
	near, err := s.Resolver.Market.Chain(ctx, symbol, 0)
	if err != nil {
		return Contract{}, err
	}
	var expiry int64
	for _, e := range near.Expiries {
		if e >= now.Unix()+int64(f.MinDays)*DAY_SECONDS {
			expiry = e
			break
		}
	}
	if expiry == 0 {
		return Contract{}, errors.New("no expiry far enough out")
	}
	chain, err := s.Resolver.Market.Chain(ctx, symbol, expiry)
	if err != nil {
		return Contract{}, err
	}
	rows, target := chain.Calls, chain.Spot*(1+f.OTMPct/PERCENT)
	if right == RIGHT_PUT {
		rows, target = chain.Puts, chain.Spot*(1-f.OTMPct/PERCENT)
	}
	// One contract has to fit the play budget: past it the nearest strike is passed over for the
	// nearest one the account can hold.
	budget := s.template(s.Store.Rules(), now).BudgetUSD
	var best *market.OptionRow
	for i, row := range rows {
		if row.Bid <= 0 || row.Ask <= 0 || row.Ask*OPTION_MULT > budget {
			continue
		}
		if best == nil || math.Abs(row.Strike-target) < math.Abs(best.Strike-target) {
			best = &rows[i]
		}
	}
	if best == nil || chain.Spot <= 0 {
		return Contract{}, errors.New("no strike with a two-sided quote inside the play budget")
	}
	return Contract{Symbol: symbol, Market: MARKET_OPTION, Right: right, Strike: best.Strike,
		Expiry: time.Unix(chain.Expiry, 0).UTC().Format(market.EXPIRY_LAYOUT)}, nil
}

// open drafts the play for one story and trades it when no blocking rule fails. Unlike a pasted
// link, a play nobody looked at never trades through a block: it waits as a draft.
func (s *Service) open(ctx context.Context, story foundStory, pick finderPick, read *storyRead, rules Rules, now time.Time) (Play, string, error) {
	c, err := s.pickContract(ctx, pick.Symbol, pick.Right, *rules.Finder, now)
	if err != nil {
		return Play{}, "", err
	}
	p := Draft(c, s.Resolver.Snapshot(ctx, c, now), s.template(rules, now), now)
	p.ID, p.StoryID, p.FoundBy, p.Category = NewID(now), story.ID, FOUND_BY_FINDER, FINDER_CATEGORY
	if len(story.Tags) > 0 {
		p.Theme = story.Tags[0]
	}
	p.Thesis = fmt.Sprintf("%s (%d outlets, attention %.0f, validity %.0f, coverage against volume: %s)",
		story.Title, story.Outlets, story.Attention.Score, story.Validity.Score, story.Reading.Label)
	p.Evidence = append(p.Evidence, Evidence{Kind: EV_NEWS, Label: story.Title, Stance: STANCE_FOR, Source: FINDER_SOURCE,
		Verified: true, Auto: true, SourceCount: story.Validity.Independent, TrustPct: story.Validity.Score, At: now.UTC()})
	if pick.Through != "" {
		p.Thesis += fmt.Sprintf(". Played on %s through its %s link", pick.Symbol, pick.Through)
	}
	if read != nil {
		// What the apps said is filed as theirs: it is never weighed in the odds until a person verifies it.
		p.Evidence = append(p.Evidence, Evidence{Kind: EV_NEWS, Label: "Two AI apps agree: " + read.Reason, Stance: STANCE_FOR,
			Source: THROUGH_AI, AI: true, At: read.At})
	}
	if err := s.Store.Save(p); err != nil {
		return Play{}, "", err
	}
	blocked := []string{}
	for _, check := range Build(p, rules, Book{Others: s.Store.Plays(), Now: now}).Checks {
		if check.Status == CHECK_FAIL {
			blocked = append(blocked, check.ID)
		}
	}
	if len(blocked) > 0 {
		return p, "blocked by " + strings.Join(blocked, ", "), nil
	}
	armed, err := s.paper(p, now)
	if err != nil {
		return p, err.Error(), nil
	}
	return armed, "", nil
}

// find runs one pass and returns what it decided. The loudest story that earns a play and has none
// yet gets one: one play a pass, so a busy hour cannot spend the whole day's count at once.
func (s *Service) find(ctx context.Context, now time.Time) FinderStatus {
	st := FinderStatus{At: now.UTC(), State: FINDER_LOOKING, Notes: []FinderNote{}, NextAt: now.Add(FINDER_EVERY).UTC(), EveryMs: FINDER_EVERY.Milliseconds()}
	rules := s.Store.Rules()
	f := rules.Finder
	seen, busy := map[int64]bool{}, map[string]bool{}
	day := now.In(MARKET_TZ).Format(market.EXPIRY_LAYOUT)
	for _, p := range s.Store.Plays() {
		seen[p.StoryID] = seen[p.StoryID] || p.StoryID != 0
		busy[p.Contract.Symbol] = busy[p.Contract.Symbol] || p.Status != STATUS_CLOSED
		if p.FoundBy == FOUND_BY_FINDER && p.CreatedAt.In(MARKET_TZ).Format(market.EXPIRY_LAYOUT) == day {
			st.Today++
		}
		if p.Result != nil && p.Result.At.In(MARKET_TZ).Format(market.EXPIRY_LAYOUT) == day {
			st.DayPnL += p.Result.PnLUSD
		}
	}
	switch {
	case f == nil || !f.On || s.NewsURL == "":
		st.State = FINDER_OFF
	case !f.sessionOpen(now):
		st.State, st.Why = FINDER_CLOSED, "the stock session is closed"
	case st.Today >= f.MaxPerDay:
		st.State, st.Why = FINDER_FULL, fmt.Sprintf("%d plays opened today, the most the rulebook allows", st.Today)
	case f.MaxDayLossUSD > 0 && st.DayPnL <= -f.MaxDayLossUSD:
		st.State, st.Why = FINDER_PAUSED, fmt.Sprintf("plays closed today lost $%.2f, past the $%.2f pause", -st.DayPnL, f.MaxDayLossUSD)
	}
	if st.State != FINDER_LOOKING {
		return st
	}
	stories, err := s.stories(ctx)
	if err != nil {
		st.State, st.Why = FINDER_ERROR, err.Error()
		return st
	}
	// A story that holds a primary source is the tell itself: it is looked at before the louder ones.
	sort.SliceStable(stories, func(i, j int) bool { return stories[i].Validity.Primary && !stories[j].Validity.Primary })
	opened, asked := false, false
	for _, story := range stories {
		bar := f.MinAttention
		if story.Validity.Primary && f.PrimaryAttention > 0 {
			bar = math.Min(bar, f.PrimaryAttention)
		}
		if story.Attention.Score < bar {
			continue // too quiet to be worth a line in the log
		}
		note := FinderNote{StoryID: story.ID, Title: story.Title, Outcome: FINDER_SKIPPED}
		pick := f.pick(story)
		var read *storyRead
		if pick.Unsettled && f.AIRead && !seen[story.ID] && !opened {
			// One new question a pass: an answer takes seconds, and the rest of the board is waiting.
			if r, ok := s.readStory(ctx, story, now, !asked); ok {
				read, pick = &r, f.withRead(story, r)
				asked = asked || r.At.Equal(now.UTC())
			}
		}
		note.Symbol, note.Why = pick.Symbol, pick.Why
		switch {
		case pick.Why != "":
		case seen[story.ID]:
			note.Why = "this story already has a play"
		case busy[pick.Symbol]:
			note.Why = "a play on " + pick.Symbol + " is already open"
		case opened:
			note.Why = "one play a pass: it is next in line"
		default:
			p, held, err := s.open(ctx, story, pick, read, rules, now)
			switch {
			case err != nil:
				note.Why = err.Error()
			case held != "":
				note.Outcome, note.Why, note.PlayID = FINDER_DRAFTED, held, p.ID
			default:
				note.Outcome, note.PlayID = FINDER_OPENED, p.ID
			}
			opened = opened || err == nil
			log.Printf("finder: story %d %s: %s %s", story.ID, pick.Symbol, note.Outcome, note.Why)
			if err == nil {
				s.raise(ctx, playAlert(p, story.ID, note.Outcome, held), now)
			}
		}
		st.Notes = append(st.Notes, note)
	}
	return st
}

// RunFinder looks for plays every FINDER_EVERY until ctx ends.
func (s *Service) RunFinder(ctx context.Context) {
	ticker := time.NewTicker(FINDER_EVERY)
	defer ticker.Stop()
	for {
		pass, cancel := context.WithTimeout(ctx, FINDER_TIMEOUT)
		st := s.find(pass, time.Now())
		cancel()
		if st.State == FINDER_ERROR && ctx.Err() == nil {
			log.Printf("finder: %s", st.Why)
		}
		s.finder.set(st)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
