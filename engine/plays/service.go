package plays

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/YEAHDOGS/money24/engine/market"
	"github.com/YEAHDOGS/money24/engine/predict"
	"github.com/YEAHDOGS/money24/engine/signals"
)

const (
	SOURCE_ID        = "plays" // the journal source every paper-traded play is filed under
	MAX_BODY         = 1 << 20
	HEADLINE_LIMIT   = 15
	NEWS_TIMEOUT     = 4 * time.Second
	SNAPSHOT_TIMEOUT = 20 * time.Second
	REASON_TARGET    = "target"
	ACTION_FILL      = "fill"
	ACTION_CLOSE     = "close"
	ACTION_VOID      = "void"
	REASON_VOID      = "void"
	// A backtest reads the contract's daily candles over this range, and the stock's from a few days before the entry.
	BACKTEST_RANGE    = "6mo"
	BACKTEST_INTERVAL = "1d"
	BACKTEST_LEAD     = 5 * 24 * time.Hour
)

// Service is the plays API: CRUD, the link inbox, AI reads, the rulebook and instant trades.
type Service struct {
	Store    *Store
	Resolver Resolver
	HTTP     *http.Client
	// Paper hands a bracket to the runner and returns its journal id.
	Paper func(signals.Signal, signals.Plan) (int64, error)
	// Lines returns the journal lines that act on a plan: fills and the close.
	Lines func(planID int64) []signals.Entry
	// NewsURL is newsd's base URL, for headlines tagged with a play's symbol. Empty skips news.
	NewsURL string
	// MayWrite guards every change: the local desk, or the webhook secret.
	MayWrite func(*http.Request) bool
	// Funds is the cash account the crypto desk sizes against. Nil: the rulebook bankroll stands in.
	Funds func(now time.Time) Funds
	// AI is the AI apps signed in on this machine, for reads of a play. Nil: no AI.
	AI Advisor
	// PaperTip starts a hand-picked contract on the prediction desk's paper book. Nil: no desk.
	PaperTip func(ctx context.Context, ticker, side, note string) (predict.Line, error)
	// scribe bounds on-demand research to one AI request at a time.
	scribe scribeRun
	// finder is the finder's last pass, served so nothing it decides is hidden.
	finder finderLog
	// reads is what the AI apps said about each story the finder asked them about today.
	reads finderReads
	// Notify pushes an alert to the owner's phone. Nil: alerts are only kept for the bell.
	Notify func(ctx context.Context, text string) error
	// crypto is the crypto desk's last pass and the hourly candles it read.
	crypto cryptoDesk
	// flow is the flow desk's last pass.
	flow flowDesk
	// penny is the penny desk's last pass, in the flow desk's shape.
	penny flowDesk
	// scout is the scout's board and record; ScoutDry keeps a dry run from writing the record.
	scout    scoutDesk
	ScoutDry bool
	// entries is the entry watcher's last pass over the drafts' resting entry orders.
	entries entryDesk
	// snapshot stands in for Resolver.Snapshot when set, so the entry watcher can be checked with no network.
	snapshot func(context.Context, Contract, time.Time) Market
	// ideas is the idea desk's last pass and what it last thought about.
	ideas ideaDesk
	// ticks stands in for the market's live quotes when set, so the idea desk can be checked with no network.
	ticks func(context.Context, []string) ([]market.Tick, error)
}

// Item is a play with its report, as the UI reads it.
type Item struct {
	Play   Play   `json:"play"`
	Report Report `json:"report"`
}

func (s *Service) item(p Play, all []Play, rules Rules, now time.Time) Item {
	// A play from before stakes were kept is measured against the account as it stands.
	if p.Stake == nil {
		p.Stake, _ = stakeOf(p.Entry*p.Qty*p.Multiplier(), s.account(now), rules.Template.Stakes)
	}
	return Item{Play: p, Report: Build(p, rules, Book{Others: all, Now: now})}
}

// sync copies what the exit watcher did to each armed play: fills, and the close.
func (s *Service) sync() {
	if s.Lines == nil {
		return
	}
	for _, p := range s.Store.Plays() {
		if p.Status != STATUS_ARMED || p.JournalID == 0 {
			continue
		}
		fills, result := []Fill{}, (*Result)(nil)
		for _, e := range s.Lines(p.JournalID) {
			if e.Action == ACTION_VOID {
				result = &Result{At: e.At, Reason: REASON_VOID}
				continue
			}
			if e.Result == nil {
				continue
			}
			fills = append(fills, Fill{At: e.At, Qty: e.Result.Qty, Price: e.Result.Price, Reason: e.Result.Reason, PnLUSD: e.Result.PnLUSD})
			if e.Action == ACTION_CLOSE {
				// A close line carries the whole trade's P&L, the rungs sold before it included.
				result = &Result{At: e.At, PnLUSD: e.Result.PnLUSD, PnLPct: e.Result.PnLPct, Reason: e.Result.Reason}
			}
		}
		if len(fills) == len(p.Fills) && result == nil {
			continue
		}
		s.Store.Update(p.ID, func(q *Play) {
			q.Fills, q.Result = fills, result
			if result != nil {
				q.Status = STATUS_CLOSED
			}
		})
	}
}

// paper hands a play to the runner. Blocking rule fails stop it unless the rulebook lets
// trades through, in which case the broken rules are written on the play.
func (s *Service) paper(p Play, now time.Time) (Play, error) {
	if p.Status != STATUS_DRAFT {
		return p, errors.New("only a draft can enter trading")
	}
	p = immediateSchedule(p, now)
	if err := entryAllowed(p, now); err != nil {
		return p, err
	}
	if cost, limit := p.Qty*p.Entry*p.Multiplier(), s.account(now)*MAX_PLAY_PCT/PERCENT; cost > limit {
		return p, fmt.Errorf(WHY_PLAY_TOO_BIG, cost, MAX_PLAY_PCT, limit)
	}
	if s.Paper == nil {
		return p, errors.New("the runner is not connected")
	}
	rules := s.Store.Rules()
	rep := Build(p, rules, Book{Others: s.Store.Plays(), Now: now})
	broke := []string{}
	for _, c := range rep.Checks {
		if c.Status == CHECK_FAIL {
			broke = append(broke, c.ID)
		}
	}
	if len(broke) > 0 && !rules.PaperIgnoresBlocks {
		return p, fmt.Errorf("blocked by %s", strings.Join(broke, ", "))
	}
	if p.Qty <= 0 || p.Entry <= 0 || p.Stop <= 0 || p.Stop >= p.Entry {
		return p, errors.New("a trade needs a quantity, an entry and a stop below it")
	}
	if gaps := planGaps(p); len(gaps) > 0 {
		return p, fmt.Errorf(WHY_NO_PLAN, strings.Join(gaps, ", "))
	}
	sig := signals.Signal{SourceID: SOURCE_ID, PostID: p.ID, Kind: signals.KIND_ENTRY, Symbol: p.Contract.Symbol,
		Right: p.Contract.Right, Strike: p.Contract.Strike, Expiry: p.Contract.Expiry, Price: p.Entry,
		Confidence: 1, SeenAt: now, Raw: p.Title, Manual: true}
	// A coin is priced as a coin: without this the exit watcher would look its pair up as a stock.
	// Its prices keep more digits than cents, so a coin under a dollar still has a threshold.
	tick := func(v float64) float64 { return math.Round(v*CENT) / CENT }
	if p.Contract.Market == MARKET_CRYPTO {
		sig.Market, tick = signals.MARKET_CRYPTO, coinPrice
	}
	plan := signals.Plan{Signal: sig, Qty: p.Qty, Entry: p.Entry, Stop: p.Stop,
		CostUSD: math.Round(p.Entry*p.Qty*p.Multiplier()*CENT) / CENT, ExitBy: p.Failsafes.ExitBy, StopsAfter: p.stopsAfter(rules)}
	for _, r := range p.Ladder {
		plan.Targets = append(plan.Targets, signals.Target{Qty: r.Qty, Price: r.Price})
	}
	for _, l := range p.Locks {
		plan.Locks = append(plan.Locks, signals.Lock{At: l.At, Stop: l.Stop})
	}
	// The runner rides to its target as the last resting sell; otherwise it waits for the stop or clock.
	if p.Runner.Qty > 0 && p.Runner.Target > 0 {
		plan.Targets = append(plan.Targets, signals.Target{Qty: p.Runner.Qty, Price: p.Runner.Target})
	} else {
		plan.Runner = p.Runner.Qty
	}
	if f := p.Failsafes; f.SidewaysMinutes > 0 {
		plan.TimeStopAt = now.Add(time.Duration(f.SidewaysMinutes) * time.Minute)
		plan.TimeStopAbove = tick(p.Entry * (1 + f.SidewaysMinGainPct/PERCENT))
	}
	id, err := s.Paper(sig, plan)
	if err != nil {
		return p, err
	}
	return s.Store.Update(p.ID, func(q *Play) {
		q.ExpectedEntryAt, q.ExpectedExitAt, q.ScheduleMode = p.ExpectedEntryAt, p.ExpectedExitAt, p.ScheduleMode
		q.Failsafes.ExitBy = p.ExpectedExitAt
		q.Status, q.JournalID, q.ArmedAt, q.BrokeRules, q.UpdatedAt = STATUS_ARMED, id, now.UTC(), broke, now.UTC()
		// An entry fills whole, at its limit. A live one will report what the broker did.
		q.Filled = &Filled{At: now.UTC(), Price: plan.Entry, Qty: plan.Qty, AmountUSD: plan.CostUSD}
	})
}

// curve loads the stock's candles from the play's entry to now (or to its expiry) and replays the play over them.
// With a day (YYYY-MM-DD) it backtests instead: the play entered at that day's close.
func (s *Service) curve(ctx context.Context, p Play, day string, now time.Time) (Curve, error) {
	if s.Resolver.Market == nil {
		return Curve{}, errors.New("market data is not connected")
	}
	if day != "" {
		return s.backtest(ctx, p, day, now)
	}
	from := p.ArmedAt
	if from.IsZero() {
		from = p.CreatedAt
	}
	to := now
	if closeAt, ok := expiryClose(p.Contract.Expiry); ok && closeAt.Before(to) {
		to = closeAt
	}
	ctx, cancel := context.WithTimeout(ctx, SNAPSHOT_TIMEOUT)
	defer cancel()
	// A play made out of hours has no candles yet: that is an empty curve, not an error.
	chart, _ := s.Resolver.Market.History(ctx, p.Contract.Symbol, from, to)
	return Replay(p, s.Store.Rules(), chart.Candles, now), nil
}

// backtest loads the contract's own daily candles and the stock's candles, and enters the play at the day's close.
func (s *Service) backtest(ctx context.Context, p Play, day string, now time.Time) (Curve, error) {
	at, err := time.ParseInLocation(BACKTEST_LAYOUT, day, time.UTC)
	if err != nil || !at.Before(now) {
		return Curve{}, errors.New("backtest from a past day, as YYYY-MM-DD")
	}
	ctx, cancel := context.WithTimeout(ctx, SNAPSHOT_TIMEOUT)
	defer cancel()
	var contract []market.Candle
	if p.Market != nil && p.Market.Contract != "" {
		// Best effort: a contract with no candles of its own is replayed over the stock's.
		if chart, err := s.Resolver.Market.Chart(ctx, p.Market.Contract, BACKTEST_RANGE, BACKTEST_INTERVAL); err == nil {
			contract = chart.Candles
		}
	}
	stock, err := s.Resolver.Market.History(ctx, p.Contract.Symbol, at.Add(-BACKTEST_LEAD), now)
	if err != nil && len(contract) == 0 {
		return Curve{}, err
	}
	return Backtest(p, s.Store.Rules(), at, contract, stock.Candles, now)
}

// headlines reads newsd's items tagged with the symbol. Best effort: no newsd, no headlines.
func (s *Service) headlines(ctx context.Context, symbol string) []Headline {
	if s.NewsURL == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, NEWS_TIMEOUT)
	defer cancel()
	u := fmt.Sprintf("%s/api/events?%s", strings.TrimRight(s.NewsURL, "/"), url.Values{"tag": {symbol}, "limit": {fmt.Sprint(HEADLINE_LIMIT)}}.Encode())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil
	}
	res, err := s.HTTP.Do(req)
	if err != nil {
		return nil
	}
	defer res.Body.Close()
	var out []Headline
	if res.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(res.Body, MAX_BODY)).Decode(&out) != nil {
		return nil
	}
	return out
}

// ForgetReads clears reads a stopped runner left marked on its plays: those answers will never land.
func (s *Service) ForgetReads() {
	s.interruptScribe()
	for _, p := range s.Store.Plays() {
		if p.Analyzing != "" {
			s.Store.Update(p.ID, func(q *Play) { q.Analyzing = "" })
		}
	}
}

// startAnalysis sends a play to the AI apps a request names (one, the first, or ALL_PROVIDERS) and
// marks it as being read by them. Each read runs in the background and is filed as it lands.
func (s *Service) startAnalysis(p Play, providerID, link string) (Play, error) {
	provs := s.pick(providerID)
	if len(provs) == 0 {
		return p, ErrNoProvider
	}
	names := make([]string, 0, len(provs))
	for _, prov := range provs {
		names = append(names, prov.Name)
	}
	p, err := s.Store.Update(p.ID, func(q *Play) { q.Analyzing = strings.Join(names, ANALYZING_SEP) })
	if err != nil {
		return p, err
	}
	for _, prov := range provs {
		go s.analyze(p.ID, prov, link)
	}
	return p, nil
}

// analyze runs one AI read and files it on the play, error or not.
func (s *Service) analyze(id string, prov Provider, link string) {
	p, err := s.Store.Play(id)
	if err != nil {
		return
	}
	now := time.Now()
	rep := Build(p, s.Store.Rules(), Book{Others: s.Store.Plays(), Now: now})
	ctx := context.Background()
	a, err := Analyze(ctx, s.AI, prov, p, rep, s.headlines(ctx, p.Contract.Symbol), link)
	if err != nil {
		a = Analysis{At: time.Now().UTC(), Provider: prov.ID, ProviderName: prov.Name, Error: err.Error()}
		log.Printf("plays: analyze %s with %s: %v", id, prov.Name, err)
	}
	s.Store.Update(id, func(q *Play) {
		q.Analyses = append(q.Analyses, a)
		q.Analyzing = stillReading(q.Analyzing, prov.Name)
		// The model's evidence joins the play unverified, so it never moves the odds on its own.
		for _, e := range a.Evidence {
			q.Evidence = append(q.Evidence, Evidence{Kind: e.Kind, Label: e.Label, Stance: e.Stance, Source: e.Source, URL: e.URL,
				Breaking: e.Breaking, SourceCount: e.SourceCount, AI: true, At: a.At})
		}
	})
}

func decode(r *http.Request, v any) error {
	return json.NewDecoder(io.LimitReader(r.Body, MAX_BODY)).Decode(v)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

// Routes returns the plays API, to mount behind the runner's origin and host checks.
//
//	GET    /api/plays                 every play with its report (fills synced from the journal)
//	POST   /api/plays                 save a play (new when it has no id)
//	DELETE /api/plays/{id}            remove a play
//	POST   /api/plays/{id}/refresh    reload the market snapshot
//	POST   /api/plays/{id}/paper      trade it now
//	POST   /api/plays/{id}/analyze    send it to a signed-in AI app    {"provider":"claude"}, or "all", or "" for the first
//	POST   /api/plays/link            paste a link or callout          {"url":"...","provider":"","analyze":true}
//	GET    /api/plays/links           the link history
//	GET    /api/plays/rules           the rulebook
//	PUT    /api/plays/rules           save the rulebook
//	POST   /api/plays/rules/reset     back to the DOGS defaults
//	GET    /api/plays/ai              the AI apps signed in on this machine, and how each was last seen
//	GET    /api/plays/finder          the stock finder's last pass
//	GET    /api/plays/crypto          the crypto desk's last pass: what it decided about every coin
//	GET    /api/plays/flow            the flow desk's last pass: the top contract on every name it reads
//	GET    /api/plays/entries         the entry watcher's last pass: how many drafts wait, entered, lapsed
//	GET    /api/plays/daily           the paper record by New York day: realized P&L, wins, losses, each day's plays
//	GET    /api/plays/scout           the scout's board: open plays best first, closed ones, each setup's record
//	GET    /api/alerts                moves past their bar, plays the desks found and ideas, newest first
//	GET    /api/plays/ideas           the idea desk: its last pass, the ballot, its record and every idea
//	POST   /api/plays/ideas/{id}/play draft the option play for an idea
//	POST   /api/plays/ideas/{id}/dismiss take an idea off the list
func (s *Service) Routes() map[string]http.Handler {
	guard := func(h http.HandlerFunc) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if s.MayWrite != nil && !s.MayWrite(r) {
				writeErr(w, http.StatusUnauthorized, errors.New("open the desk on this machine, or send the webhook secret"))
				return
			}
			h(w, r)
		})
	}
	withPlay := func(fn func(http.ResponseWriter, *http.Request, Play)) http.Handler {
		return guard(func(w http.ResponseWriter, r *http.Request) {
			p, err := s.Store.Play(r.PathValue("id"))
			if err != nil {
				writeErr(w, http.StatusNotFound, err)
				return
			}
			fn(w, r, p)
		})
	}
	reply := func(w http.ResponseWriter, p Play) {
		writeJSON(w, http.StatusOK, s.item(p, s.Store.Plays(), s.Store.Rules(), time.Now()))
	}

	return map[string]http.Handler{
		ALERTS_ROUTE: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			all := s.Store.Alerts()
			writeJSON(w, http.StatusOK, all[:min(len(all), ALERTS_SERVED)])
		}),
		DAILY_ROUTE: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			s.sync()
			writeJSON(w, http.StatusOK, BuildDaily(s.Store.Plays(), time.Now()))
		}),
		"GET /api/plays": http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			s.sync()
			all, rules, now := s.Store.Plays(), s.Store.Rules(), time.Now()
			items := make([]Item, 0, len(all))
			for _, p := range all {
				items = append(items, s.item(p, all, rules, now))
			}
			writeJSON(w, http.StatusOK, items)
		}),
		"POST /api/plays": guard(func(w http.ResponseWriter, r *http.Request) {
			var in Play
			if err := decode(r, &in); err != nil {
				writeErr(w, http.StatusBadRequest, err)
				return
			}
			now := time.Now().UTC()
			var previous *Play
			if in.ID == "" {
				in.ID, in.CreatedAt, in.Status = NewID(now), now, STATUS_DRAFT
				if in.Contract.Market == "" {
					in.Contract.Market = map[bool]string{true: MARKET_OPTION, false: MARKET_STOCK}[in.Contract.Right != ""]
				}
			} else if old, err := s.Store.Play(in.ID); err == nil {
				previous = &old
				if old.Status != STATUS_DRAFT {
					writeErr(w, http.StatusConflict, errors.New("a play that is trading or closed can't be edited; copy it instead"))
					return
				}
				// The engine owns these; an edit from the page can't change them.
				in.CreatedAt, in.Status, in.Analyses, in.Analyzing, in.Links = old.CreatedAt, old.Status, old.Analyses, old.Analyzing, old.Links
				// An edited play gets a fresh entry order on the watcher's next pass.
				in.EntryOrder = nil
			} else {
				writeErr(w, http.StatusNotFound, ErrNotFound)
				return
			}
			in, err := plannedSchedule(in, previous, now)
			if err != nil {
				writeErr(w, http.StatusBadRequest, err)
				return
			}
			in.UpdatedAt = now
			if err := s.Store.Save(in); err != nil {
				writeErr(w, http.StatusInternalServerError, err)
				return
			}
			reply(w, in)
		}),
		"DELETE /api/plays/{id}": withPlay(func(w http.ResponseWriter, r *http.Request, p Play) {
			if err := s.Store.Delete(p.ID); err != nil {
				writeErr(w, http.StatusInternalServerError, err)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		}),
		"POST /api/plays/{id}/refresh": withPlay(func(w http.ResponseWriter, r *http.Request, p Play) {
			ctx, cancel := context.WithTimeout(r.Context(), SNAPSHOT_TIMEOUT)
			defer cancel()
			m := s.Resolver.Snapshot(ctx, p.Contract, time.Now())
			p, err := s.Store.Update(p.ID, func(q *Play) { withMarket(q, m) })
			if err != nil {
				writeErr(w, http.StatusInternalServerError, err)
				return
			}
			reply(w, p)
		}),
		// The stake slider: preview any size without saving, then save it on release (drafts only).
		"GET /api/plays/{id}/preview": http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, err := s.Store.Play(r.PathValue("id"))
			if err != nil {
				writeErr(w, http.StatusNotFound, err)
				return
			}
			units, _ := strconv.ParseFloat(r.URL.Query().Get("units"), 64)
			reply(w, Resize(p, units))
		}),
		// The category is a label, not part of the bracket: it can change while a play runs and after.
		"POST /api/plays/{id}/category": withPlay(func(w http.ResponseWriter, r *http.Request, p Play) {
			var in struct {
				Category string `json:"category"`
			}
			if err := decode(r, &in); err != nil {
				writeErr(w, http.StatusBadRequest, err)
				return
			}
			category := strings.TrimSpace(in.Category)
			if len(category) > CATEGORY_MAX {
				writeErr(w, http.StatusBadRequest, fmt.Errorf("a category is %d characters at most", CATEGORY_MAX))
				return
			}
			q, err := s.Store.Update(p.ID, func(q *Play) { q.Category, q.UpdatedAt = category, time.Now().UTC() })
			if err != nil {
				writeErr(w, http.StatusInternalServerError, err)
				return
			}
			reply(w, q)
		}),
		// The play replayed over the stock's candles since its entry: how the ladder and stops would have gone.
		"GET /api/plays/{id}/curve": http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, err := s.Store.Play(r.PathValue("id"))
			if err != nil {
				writeErr(w, http.StatusNotFound, err)
				return
			}
			curve, err := s.curve(r.Context(), p, r.URL.Query().Get("from"), time.Now())
			if err != nil {
				writeErr(w, http.StatusBadGateway, err)
				return
			}
			writeJSON(w, http.StatusOK, curve)
		}),
		"POST /api/plays/{id}/size": withPlay(func(w http.ResponseWriter, r *http.Request, p Play) {
			var in struct {
				Units float64 `json:"units"`
			}
			if err := decode(r, &in); err != nil || in.Units <= 0 {
				writeErr(w, http.StatusBadRequest, errors.New("units must be a positive number"))
				return
			}
			if p.Status != STATUS_DRAFT {
				writeErr(w, http.StatusConflict, errors.New("only a draft can be resized; this one is already trading"))
				return
			}
			sized := Resize(p, in.Units)
			p, err := s.Store.Update(p.ID, func(q *Play) {
				q.Qty, q.Ladder, q.Runner, q.UpdatedAt = sized.Qty, sized.Ladder, sized.Runner, time.Now().UTC()
			})
			if err != nil {
				writeErr(w, http.StatusInternalServerError, err)
				return
			}
			reply(w, p)
		}),
		"POST /api/plays/{id}/paper": withPlay(func(w http.ResponseWriter, r *http.Request, p Play) {
			p, err := s.paper(p, time.Now())
			if err != nil {
				writeErr(w, http.StatusConflict, err)
				return
			}
			reply(w, p)
		}),
		"POST /api/plays/{id}/analyze": withPlay(func(w http.ResponseWriter, r *http.Request, p Play) {
			var in struct {
				Provider string `json:"provider"`
			}
			decode(r, &in)
			if p.Analyzing != "" {
				writeErr(w, http.StatusConflict, fmt.Errorf("%s still reading this play", p.Analyzing))
				return
			}
			link := ""
			if len(p.Links) > 0 {
				link = p.Links[0]
			}
			p, err := s.startAnalysis(p, in.Provider, link)
			if err != nil {
				writeErr(w, http.StatusPreconditionFailed, err)
				return
			}
			reply(w, p)
		}),
		"POST /api/plays/link":         guard(s.link),
		"GET /api/plays/scribe":        guard(s.scribeHistory),
		"POST /api/plays/scribe":       guard(s.startScribe),
		"POST /api/plays/scribe/paper": guard(s.paperScribe),
		"GET /api/plays/links": http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, http.StatusOK, s.Store.Links())
		}),
		"GET /api/plays/rules": http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, http.StatusOK, s.Store.Rules())
		}),
		"PUT /api/plays/rules": guard(func(w http.ResponseWriter, r *http.Request) {
			var in Rules
			if err := decode(r, &in); err != nil {
				writeErr(w, http.StatusBadRequest, err)
				return
			}
			out, err := s.Store.SetRules(in)
			if err != nil {
				writeErr(w, http.StatusInternalServerError, err)
				return
			}
			writeJSON(w, http.StatusOK, out)
		}),
		"POST /api/plays/rules/reset": guard(func(w http.ResponseWriter, r *http.Request) {
			out, err := s.Store.SetRules(DOGSRules())
			if err != nil {
				writeErr(w, http.StatusInternalServerError, err)
				return
			}
			writeJSON(w, http.StatusOK, out)
		}),
		opportunityRead: guard(func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, http.StatusOK, s.Store.observations()) }),
		opportunityAdd:  guard(s.addObservation),
		IDEAS_ROUTE: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			writeJSON(w, http.StatusOK, s.IdeaStatus())
		}),
		IDEA_PLAY_ROUTE: guard(func(w http.ResponseWriter, r *http.Request) {
			p, err := s.playIdea(r.Context(), r.PathValue("id"), time.Now())
			if err != nil {
				writeErr(w, map[bool]int{true: http.StatusNotFound, false: http.StatusBadGateway}[errors.Is(err, ErrNoIdea)], err)
				return
			}
			reply(w, p)
		}),
		IDEA_DROP_ROUTE: guard(func(w http.ResponseWriter, r *http.Request) {
			if err := s.dropIdea(r.PathValue("id"), time.Now()); err != nil {
				writeErr(w, http.StatusNotFound, err)
				return
			}
			writeJSON(w, http.StatusOK, s.IdeaStatus())
		}),
		"GET /api/plays/finder": http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, http.StatusOK, s.FinderStatus())
		}),
		"GET /api/plays/scout": http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, http.StatusOK, s.ScoutStatus())
		}),
		"GET /api/plays/flow": http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, http.StatusOK, s.FlowStatus())
		}),
		"GET /api/plays/penny": http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, http.StatusOK, s.PennyStatus())
		}),
		"GET /api/plays/entries": http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, http.StatusOK, s.EntryStatus())
		}),
		"GET /api/plays/crypto": http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, http.StatusOK, s.CryptoStatus())
		}),
		"GET /api/plays/ai": http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, http.StatusOK, s.Providers())
		}),
	}
}

// link is the inbox: a pasted Robinhood or Webull link (or an option symbol, or callout text)
// becomes a complete play with the market loaded, is traded at once when the rulebook says
// so, and is read by AI in the background when a provider is connected.
func (s *Service) link(w http.ResponseWriter, r *http.Request) {
	var in struct {
		URL      string `json:"url"`
		Provider string `json:"provider"`
		Analyze  bool   `json:"analyze"`
		Theme    string `json:"theme"`
		Draft    bool   `json:"draft"` // keep this one as a draft even when the rulebook trades plays at once
	}
	if err := decode(r, &in); err != nil || strings.TrimSpace(in.URL) == "" {
		writeErr(w, http.StatusBadRequest, errors.New("paste a link or a contract"))
		return
	}
	now := time.Now()
	ctx, cancel := context.WithTimeout(r.Context(), SNAPSHOT_TIMEOUT)
	defer cancel()
	entry := Link{ID: NewID(now), At: now.UTC(), URL: strings.TrimSpace(in.URL)}
	c, platform, err := s.Resolver.Resolve(ctx, entry.URL)
	entry.Platform, entry.Contract = platform, c
	if err != nil {
		entry.Error = err.Error()
		s.Store.AddLink(entry)
		writeErr(w, http.StatusUnprocessableEntity, err)
		return
	}
	rules := s.Store.Rules()
	p := Draft(c, s.Resolver.Snapshot(ctx, c, now), s.template(rules, now), now)
	p.ID, p.Links, p.Theme = NewID(now), []string{entry.URL}, strings.TrimSpace(in.Theme)
	if in.Draft || !rules.AutoPaper {
		p.ExpectedEntryAt, p.ScheduleMode = time.Time{}, SCHEDULE_PLANNED
		p, err = plannedSchedule(p, nil, now)
		if err != nil {
			writeErr(w, http.StatusUnprocessableEntity, err)
			return
		}
	}
	if err := s.Store.Save(p); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	entry.PlayID = p.ID
	s.Store.AddLink(entry)

	if rules.AutoPaper && !in.Draft {
		if armed, err := s.paper(p, now); err == nil {
			p = armed
		} else {
			log.Printf("plays: auto trade %s: %v", p.ID, err)
		}
	}
	if in.Analyze {
		if read, err := s.startAnalysis(p, in.Provider, entry.URL); err == nil {
			p = read
		}
	}
	writeJSON(w, http.StatusOK, s.item(p, s.Store.Plays(), rules, now))
}
