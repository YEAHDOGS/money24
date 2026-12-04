package plays

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/YEAHDOGS/money24/engine/aicli"
	"github.com/YEAHDOGS/money24/engine/market"
)

const (
	// How the idea desk paces itself. It looks at the board every few minutes, at every hour, and
	// thinks at once when something that matters is new: a notice, a story holding one, a chain past
	// its bar. Ordinary new stories wait for the next half hour, and an unchanged board is thought
	// over again every couple of hours, because the prices under it have moved.
	IDEAS_EVERY       = 5 * time.Minute
	IDEAS_PACE        = 30 * time.Minute
	IDEAS_RETHINK     = 2 * time.Hour
	IDEAS_TIMEOUT     = 9 * time.Minute // one pass: two rounds of asks, and the quotes
	IDEAS_ASK_TIMEOUT = 3 * time.Minute
	IDEAS_PER_DAY     = 90 // thinking passes a day: each one is two questions to every app
	IDEAS_SERVED      = 80
	IDEAS_ROUTE       = "GET /api/plays/ideas"
	IDEA_PLAY_ROUTE   = "POST /api/plays/ideas/{id}/play"
	IDEA_DROP_ROUTE   = "POST /api/plays/ideas/{id}/dismiss"
	FOUND_BY_IDEAS    = "ideas"
	IDEAS_CATEGORY    = "Idea desk"
	IDEAS_SOURCE      = "Money 24 idea desk"
	IDEAS_THEME       = "idea:"
	IDEAS_LOG         = "idea desk: "

	IDEAS_THOUGHT  = "thought"  // it asked the apps on this pass
	IDEAS_THINKING = "thinking" // the apps are answering now
	IDEAS_WAITING  = "waiting"  // nothing new enough to ask about
	IDEAS_OFF      = "off"
	IDEAS_NO_AI    = "no AI"
	IDEAS_FULL     = "full"
	IDEAS_ERROR    = "error"

	WHY_IDEAS_NO_NEWS = "the news service is not connected"
	WHY_IDEAS_FULL    = "%d thinking passes today, the most a day allows"
	WHY_IDEAS_SAME    = "nothing new on the board since %s"
	WHY_IDEAS_PACED   = "new stories, none urgent: it thinks again at %s"
	WHY_IDEAS_SILENT  = "no AI app answered"
	THESIS_IDEA       = "%s From the news: %s. %d of %d AI apps would take it (score %.0f)."
	EVIDENCE_IDEA_AI  = "%s would take it at %.0f%% odds: %s"
	WHEN_LAYOUT       = "3:04 PM"
)

var ErrNoIdea = errors.New("idea not found")

// IdeaApp is how one app did on the last thinking pass.
type IdeaApp struct {
	App      string `json:"app"`
	Model    string `json:"model,omitempty"`
	State    string `json:"state"` // ok, too slow, sign in, and so on, from its slower answer
	Ms       int64  `json:"ms"`    // both rounds together
	Proposed int    `json:"proposed"`
	Took     int    `json:"took"`
}

// IdeaLine is one candidate of the last ballot and how the vote went: nothing the desk thought
// about is hidden, the skipped ones included.
type IdeaLine struct {
	Symbol    string   `json:"symbol"`
	Direction string   `json:"direction,omitempty"`
	Story     string   `json:"story"`
	By        []string `json:"by"` // the apps that proposed it; empty: from the desk's map
	Takes     int      `json:"takes"`
	Asked     int      `json:"asked"`
}

// IdeaRecord counts how the suggestions did, once their horizons passed.
type IdeaRecord struct {
	Suggested int `json:"suggested"`
	Open      int `json:"open"`
	Hit       int `json:"hit"`
	Miss      int `json:"miss"`
}

// IdeaDesk is the idea desk's last pass and everything it has on file.
type IdeaDesk struct {
	At         time.Time  `json:"at"`
	State      string     `json:"state"`
	Why        string     `json:"why,omitempty"`
	ThoughtAt  time.Time  `json:"thought_at,omitzero"` // the last pass that asked the apps
	NextAt     time.Time  `json:"next_at"`
	EveryMs    int64      `json:"every_ms"`
	AskedToday int        `json:"asked_today"`
	Need       int        `json:"need"`
	Bar        int        `json:"bar"`
	Apps       []IdeaApp  `json:"apps"`
	Ballot     []IdeaLine `json:"ballot"`
	Record     IdeaRecord `json:"record"`
	Ideas      []Idea     `json:"ideas"`
}

// ideaDesk holds the last pass, and what the desk last thought about.
type ideaDesk struct {
	mu        sync.Mutex
	last      IdeaDesk
	key       string // the board it last thought about
	urgent    string // and that board's notices and chains
	thoughtAt time.Time
	day       string
	asked     int
}

// Ideas returns every idea on file, newest first.
func (s *Store) Ideas() []Idea {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Idea{}, s.ideas...)
}

// ChangeIdeas applies fn to the ideas under the lock and saves what it returns, so a slow pass
// never writes over an idea a person dismissed or played in the meantime.
func (s *Store) ChangeIdeas(fn func([]Idea) []Idea) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ideas = fn(s.ideas)
	return s.write(IDEAS_FILE, s.ideas)
}

// due says whether the board is worth the apps' time now, and why not when it is not.
func (d *ideaDesk) due(b ideaBoard, now time.Time) (bool, string) {
	if day := now.In(MARKET_TZ).Format(market.EXPIRY_LAYOUT); day != d.day {
		d.day, d.asked = day, 0
	}
	since := now.Sub(d.thoughtAt)
	switch {
	case d.asked >= IDEAS_PER_DAY:
		return false, fmt.Sprintf(WHY_IDEAS_FULL, d.asked)
	case d.thoughtAt.IsZero(), b.Urgent != d.urgent, since >= IDEAS_RETHINK:
		return true, ""
	case b.Key == d.key:
		return false, fmt.Sprintf(WHY_IDEAS_SAME, d.thoughtAt.In(MARKET_TZ).Format(WHEN_LAYOUT))
	case since < IDEAS_PACE:
		return false, fmt.Sprintf(WHY_IDEAS_PACED, d.thoughtAt.Add(IDEAS_PACE).In(MARKET_TZ).Format(WHEN_LAYOUT))
	}
	return true, ""
}

// askApps puts one question to every connected app at once and returns each one's answer.
func (s *Service) askApps(ctx context.Context, q aicli.Question) map[string]aicli.Answer {
	apps := s.pick(ALL_PROVIDERS)
	q.Timeout = IDEAS_ASK_TIMEOUT
	answers := make(chan aicli.Answer, len(apps))
	for _, app := range apps {
		go func() { answers <- s.AI.Ask(ctx, app.ID, q) }()
	}
	out := map[string]aicli.Answer{}
	for range apps {
		ans := <-answers
		out[ans.App] = ans
	}
	return out
}

// deliberate runs the two rounds on one board: every app proposes, then every app votes on the
// pooled list. It returns what the vote left standing, and how each app and each candidate did.
func (s *Service) deliberate(ctx context.Context, board ideaBoard, now time.Time) ([]ideaTally, []IdeaApp, []IdeaLine) {
	apps, models := map[string]*IdeaApp{}, map[string]string{}
	note := func(ans aicli.Answer) *IdeaApp {
		if apps[ans.App] == nil {
			apps[ans.App] = &IdeaApp{App: ans.App, Model: ans.Model}
			models[ans.App] = ans.Model
		}
		apps[ans.App].State, apps[ans.App].Ms = ans.State, apps[ans.App].Ms+ans.Millis
		return apps[ans.App]
	}
	proposals := map[string][]aicli.Thought{}
	notes := s.Store.observations()
	research := string(opportunityCases) + "\n" + strings.Join(notes[:min(len(notes), opportunityContext)], "\n")
	proposal := aicli.IdeasQuestion(board.Text)
	proposal.WithObservations(research)
	for app, ans := range s.askApps(ctx, proposal) {
		line := note(ans)
		if thoughts, ok := aicli.ReadThoughts(ans.JSON); ok && ans.State == aicli.STATE_OK {
			proposals[app], line.Proposed = thoughts, len(thoughts)
		}
	}
	cands := ballot(board, proposals)
	symbols := []string{}
	for _, c := range cands {
		symbols = append(symbols, c.Symbol)
	}
	cands = quoted(cands, s.quotes(ctx, symbols))
	votes := map[string][]aicli.Vote{}
	if len(cands) > 0 {
		vote := aicli.VoteQuestion(board.Text, ballotText(board, cands))
		vote.WithObservations(research)
		for app, ans := range s.askApps(ctx, vote) {
			line := note(ans)
			list, ok := aicli.ReadVotes(ans.JSON, len(cands))
			if !ok || ans.State != aicli.STATE_OK {
				continue
			}
			votes[app] = list
			for _, v := range list {
				if v.Verdict == aicli.VERDICT_TAKE {
					line.Took++
				}
			}
		}
	}
	tallies := tally(cands, votes, models, now)
	lines := []IdeaLine{}
	for i, c := range cands {
		line := IdeaLine{Symbol: c.Symbol, Direction: c.Direction, Story: board.Refs[c.Ref].Title, By: append([]string{}, c.By...)}
		for _, list := range votes {
			if slices.ContainsFunc(list, func(v aicli.Vote) bool { return v.N == i+1 }) {
				line.Asked++
			}
		}
		if t := slices.IndexFunc(tallies, func(t ideaTally) bool { return t.Symbol == c.Symbol }); t >= 0 {
			line.Direction, line.Takes = tallies[t].Side, len(tallies[t].Backers)
		}
		lines = append(lines, line)
	}
	sort.SliceStable(lines, func(a, b int) bool { return lines[a].Takes > lines[b].Takes })
	out := []IdeaApp{}
	for _, a := range apps {
		out = append(out, *a)
	}
	sort.Slice(out, func(a, b int) bool { return out[a].App < out[b].App })
	return tallies, out, lines
}

// quotes reads live quotes for the symbols, a page at a time. A symbol with no quote is left out.
func (s *Service) quotes(ctx context.Context, symbols []string) map[string]market.Tick {
	out := map[string]market.Tick{}
	read := s.ticks
	if read == nil && s.Resolver.Market != nil {
		read = s.Resolver.Market.Ticks
	}
	if read == nil {
		return out
	}
	if len(symbols) == 0 {
		return out
	}
	for page := range slices.Chunk(symbols, market.MAX_QUOTES) {
		ticks, err := read(ctx, page)
		if err != nil {
			log.Printf(IDEAS_LOG+"quotes: %v", err)
			continue
		}
		for _, t := range ticks {
			out[t.Symbol] = t
		}
	}
	return out
}

// think runs one pass: it reads the board, asks the apps when the board is worth it, brings every
// idea up to its quote, and suggests the ones that now clear the bar. Only RunIdeas calls it, one
// pass at a time; the desk's lock is held only to read and write what the API serves, never across
// the minutes the apps take.
func (s *Service) think(ctx context.Context, now time.Time) IdeaDesk {
	d := &s.ideas
	d.mu.Lock()
	st := IdeaDesk{At: now.UTC(), State: IDEAS_WAITING, ThoughtAt: d.thoughtAt, NextAt: now.Add(IDEAS_EVERY).UTC(),
		EveryMs: IDEAS_EVERY.Milliseconds(), Apps: d.last.Apps, Ballot: d.last.Ballot}
	d.mu.Unlock()
	var tallies []ideaTally
	var board ideaBoard
	switch {
	case s.NewsURL == "":
		st.State, st.Why = IDEAS_OFF, WHY_IDEAS_NO_NEWS
	case s.AI == nil || len(s.pick(ALL_PROVIDERS)) == 0:
		st.State, st.Why = IDEAS_NO_AI, ErrNoProvider.Error()
	default:
		in, err := s.boardInputs(ctx, now)
		board = in.board(nil, now)
		d.mu.Lock()
		ask, why := d.due(board, now)
		full := d.asked >= IDEAS_PER_DAY
		if err == nil && ask {
			// The pass is on file as thinking while the apps answer, which takes minutes.
			d.last.State, d.last.Why, d.last.At = IDEAS_THINKING, "", now.UTC()
		}
		d.mu.Unlock()
		switch {
		case err != nil:
			st.State, st.Why = IDEAS_ERROR, err.Error()
		case !ask && full:
			st.State, st.Why = IDEAS_FULL, why
		case !ask:
			st.Why = why
		default:
			board = in.board(s.alsoFor(ctx, in.Stories), now)
			tallies, st.Apps, st.Ballot = s.deliberate(ctx, board, now)
			st.State, st.ThoughtAt = IDEAS_THOUGHT, now.UTC()
			if !slices.ContainsFunc(st.Apps, func(a IdeaApp) bool { return a.State == aicli.STATE_OK }) {
				st.State, st.Why = IDEAS_ERROR, WHY_IDEAS_SILENT
			}
		}
	}
	symbols := []string{}
	for _, t := range tallies {
		symbols = append(symbols, t.Symbol)
	}
	for _, x := range s.Store.Ideas() {
		if IDEA_OPEN[x.Status] && !slices.Contains(symbols, x.Symbol) {
			symbols = append(symbols, x.Symbol)
		}
	}
	quotes := s.quotes(ctx, symbols)
	fresh := []Idea{}
	err := s.Store.ChangeIdeas(func(ideas []Idea) []Idea {
		ideas = fold(ideas, tallies, board, quotes, now)
		for i := range ideas {
			x := &ideas[i]
			if q, ok := quotes[x.Symbol]; ok {
				x.reprice(q, now)
			}
			before := x.Status
			x.score(now)
			if x.Status == IDEA_SUGGESTED && before != IDEA_SUGGESTED {
				fresh = append(fresh, *x)
			}
		}
		return ideas
	})
	if err != nil {
		log.Printf(IDEAS_LOG+"%v", err)
	}
	for _, x := range fresh {
		log.Printf(IDEAS_LOG+"suggests %s %s, score %.0f: %s", x.Symbol, x.Direction, x.Score, x.Chain)
		s.raise(ctx, ideaAlert(x), now)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if st.ThoughtAt.Equal(now.UTC()) {
		d.key, d.urgent, d.thoughtAt, d.asked = board.Key, board.Urgent, now.UTC(), d.asked+1
	}
	st.AskedToday = d.asked
	d.last = st
	return st
}

// IdeaStatus returns the desk's last pass with its ideas: the suggested ones first, best first,
// then the ones it is watching, then the rest, newest first.
func (s *Service) IdeaStatus() IdeaDesk {
	s.ideas.mu.Lock()
	st := s.ideas.last
	s.ideas.mu.Unlock()
	st.Need, st.Bar = IDEA_NEED, IDEA_BAR
	st.Apps, st.Ballot = append([]IdeaApp{}, st.Apps...), append([]IdeaLine{}, st.Ballot...)
	ideas := s.Store.Ideas()
	for _, x := range ideas {
		if x.SuggestedAt.IsZero() {
			continue
		}
		st.Record.Suggested++
		switch {
		case x.Outcome == IDEA_HIT:
			st.Record.Hit++
		case x.Outcome == IDEA_MISS:
			st.Record.Miss++
		case x.Status == IDEA_SUGGESTED || x.Status == IDEA_PLAYED:
			st.Record.Open++
		}
	}
	rank := map[string]int{IDEA_SUGGESTED: 0, IDEA_WATCHING: 1}
	sort.SliceStable(ideas, func(i, j int) bool {
		a, b := ideas[i], ideas[j]
		ra, okA := rank[a.Status]
		rb, okB := rank[b.Status]
		switch {
		case okA != okB:
			return okA
		case okA && ra != rb:
			return ra < rb
		case okA && a.Score != b.Score:
			return a.Score > b.Score
		}
		return a.At.After(b.At)
	})
	st.Ideas = ideas[:min(len(ideas), IDEAS_SERVED)]
	return st
}

// playIdea drafts the option play for an idea: the finder's contract choice, the idea's chain as
// the thesis, and each app's reasoning as evidence that is never weighed until a person verifies
// it. The play waits as a draft: a person arms it.
func (s *Service) playIdea(ctx context.Context, id string, now time.Time) (Play, error) {
	ideas := s.Store.Ideas()
	i := slices.IndexFunc(ideas, func(x Idea) bool { return x.ID == id })
	if i < 0 {
		return Play{}, ErrNoIdea
	}
	x, rules := ideas[i], s.Store.Rules()
	right := map[bool]string{true: RIGHT_CALL, false: RIGHT_PUT}[x.Direction == aicli.DIRECTION_UP]
	c, err := s.pickContract(ctx, x.Symbol, right, *rules.Finder, now)
	if err != nil {
		return Play{}, err
	}
	p := Draft(c, s.Resolver.Snapshot(ctx, c, now), s.template(rules, now), now)
	p.ID, p.StoryID, p.FoundBy, p.Category, p.Theme = NewID(now), x.StoryID, FOUND_BY_IDEAS, IDEAS_CATEGORY, IDEAS_THEME+x.Symbol
	p.Thesis = fmt.Sprintf(THESIS_IDEA, x.Chain, x.Story, len(x.Backers), x.Asked, x.Score)
	p.Evidence = append(p.Evidence, Evidence{Kind: EV_NEWS, Label: x.Story, Stance: STANCE_FOR, Source: IDEAS_SOURCE,
		Verified: true, Auto: true, At: x.At})
	for _, b := range x.Backers {
		p.Evidence = append(p.Evidence, Evidence{Kind: EV_NEWS, Label: fmt.Sprintf(EVIDENCE_IDEA_AI, b.App, b.Odds, b.Why),
			Stance: STANCE_FOR, Source: THROUGH_AI, AI: true, At: b.At})
	}
	if err := s.Store.Save(p); err != nil {
		return Play{}, err
	}
	return p, s.Store.ChangeIdeas(func(ideas []Idea) []Idea {
		if i := slices.IndexFunc(ideas, func(x Idea) bool { return x.ID == id }); i >= 0 {
			ideas[i].Status, ideas[i].PlayID, ideas[i].UpdatedAt = IDEA_PLAYED, p.ID, now.UTC()
		}
		return ideas
	})
}

// dropIdea takes an idea off the list at a person's word.
func (s *Service) dropIdea(id string, now time.Time) error {
	found := false
	err := s.Store.ChangeIdeas(func(ideas []Idea) []Idea {
		if i := slices.IndexFunc(ideas, func(x Idea) bool { return x.ID == id }); i >= 0 {
			found = true
			ideas[i].Status, ideas[i].UpdatedAt = IDEA_DROPPED, now.UTC()
		}
		return ideas
	})
	if err == nil && !found {
		return ErrNoIdea
	}
	return err
}

// RunIdeas thinks every IDEAS_EVERY, at every hour, until ctx ends.
func (s *Service) RunIdeas(ctx context.Context) {
	ticker := time.NewTicker(IDEAS_EVERY)
	defer ticker.Stop()
	for {
		pass, cancel := context.WithTimeout(ctx, IDEAS_TIMEOUT)
		st := s.think(pass, time.Now())
		cancel()
		if st.State == IDEAS_ERROR && ctx.Err() == nil {
			log.Printf(IDEAS_LOG+"%s", st.Why)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
