package plays

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/YEAHDOGS/money24/engine/market"
)

const (
	// Alerts are what the desk wants a person to know now: a chain of linked instruments past its
	// bar (bitcoin sinking at 3 AM, hours before the stocks that hold it open), and every play a
	// desk finds from the news. They are kept for the bell on every page and, when a Telegram bot
	// is set, pushed to the owner's phone. Watching runs around the clock.
	ALERTS_FILE     = "alerts.json"
	ALERTS_EVERY    = 2 * time.Minute
	ALERTS_TIMEOUT  = 20 * time.Second
	ALERTS_KEEP     = 200
	ALERTS_SERVED   = 60
	ALERTS_ROUTE    = "GET /api/alerts"
	ALERTS_MOVES    = "/api/moves"
	ALERT_MOVE      = "move"
	ALERT_PLAY      = "play"
	ALERT_IDEA      = "idea"
	MOVE_IN_SESSION = "regular" // newsd's word for a move inside the regular session
	// A chain alerts once a day each way, and again only when its lead has gone this many times further.
	ALERT_AGAIN = 2.0
	// The bot that carries alerts to the owner's phone: a token from @BotFather and the chat to write to.
	ENV_TELEGRAM_BOT  = "M24D_TELEGRAM_BOT_TOKEN"
	ENV_TELEGRAM_CHAT = "M24D_TELEGRAM_CHAT_ID"
	TELEGRAM_SEND     = "https://api.telegram.org/bot%s/sendMessage"
	FORM_TYPE         = "application/x-www-form-urlencoded"
)

// Alert is one thing worth a person's attention, as the bell and the phone show it.
type Alert struct {
	ID      string    `json:"id"`
	At      time.Time `json:"at"`
	Kind    string    `json:"kind"` // move, play or idea
	Title   string    `json:"title"`
	Body    string    `json:"body"`
	Key     string    `json:"key,omitempty"`    // what makes a move the same move: its tag, day and direction
	Symbol  string    `json:"symbol,omitempty"` // the lead instrument, or the play's
	MovePct float64   `json:"move_pct,omitempty"`
	StoryID int64     `json:"story_id,omitempty"`
	PlayID  string    `json:"play_id,omitempty"`
	Pushed  bool      `json:"pushed"` // it reached the phone
}

// moveChain is one chain from newsd's move board.
type moveChain struct {
	Tag     string  `json:"tag"`
	Symbol  string  `json:"symbol"`
	MovePct float64 `json:"move_pct"`
	Session string  `json:"session"`
	Legs    []struct {
		Symbol  string  `json:"symbol"`
		Why     string  `json:"why"`
		MovePct float64 `json:"move_pct"`
	} `json:"legs"`
	StoryID int64  `json:"story_id"`
	Story   string `json:"story"`
}

// Alerts returns the alerts on file, newest first.
func (s *Store) Alerts() []Alert {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Alert{}, s.alerts...)
}

// addAlert files an alert, newest first, and keeps the last ALERTS_KEEP.
func (s *Store) addAlert(a Alert) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.alerts = append([]Alert{a}, s.alerts...)
	s.alerts = s.alerts[:min(len(s.alerts), ALERTS_KEEP)]
	return s.write(ALERTS_FILE, s.alerts)
}

// TelegramFromEnv returns the push to the owner's phone, or nil when no bot is set in the environment.
func TelegramFromEnv(client *http.Client) func(ctx context.Context, text string) error {
	token, chat := os.Getenv(ENV_TELEGRAM_BOT), os.Getenv(ENV_TELEGRAM_CHAT)
	if token == "" || chat == "" {
		return nil
	}
	return func(ctx context.Context, text string) error {
		form := url.Values{"chat_id": {chat}, "text": {text}, "disable_web_page_preview": {"true"}}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, fmt.Sprintf(TELEGRAM_SEND, token), strings.NewReader(form.Encode()))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", FORM_TYPE)
		res, err := client.Do(req)
		if err != nil {
			// The address holds the bot's token: the error is reported without it.
			return fmt.Errorf("telegram: the message could not be sent")
		}
		defer res.Body.Close()
		if res.StatusCode != http.StatusOK {
			return fmt.Errorf("telegram: HTTP %d", res.StatusCode)
		}
		return nil
	}
}

// raise files an alert and pushes it to the phone when a push is set.
func (s *Service) raise(ctx context.Context, a Alert, now time.Time) {
	a.ID, a.At = NewID(now), now.UTC()
	if s.Notify != nil {
		push, cancel := context.WithTimeout(context.WithoutCancel(ctx), ALERTS_TIMEOUT)
		err := s.Notify(push, a.Title+"\n"+a.Body)
		cancel()
		a.Pushed = err == nil
		if err != nil {
			log.Printf("alerts: %v", err)
		}
	}
	if err := s.Store.addAlert(a); err != nil {
		log.Printf("alerts: %v", err)
	}
}

// playAlert words a play a desk found: what it is, why, and whether it traded or waits.
func playAlert(p Play, storyID int64, outcome, held string) Alert {
	side := map[bool]string{true: "call", false: "put"}[p.Contract.Right == RIGHT_CALL]
	state := "Trading on paper."
	if outcome == FINDER_DRAFTED {
		state = "Waiting as a draft: " + held + "."
	}
	return Alert{Kind: ALERT_PLAY, Symbol: p.Contract.Symbol, StoryID: storyID, PlayID: p.ID,
		Title: fmt.Sprintf("New play: %s %g %s, %s", p.Contract.Symbol, p.Contract.Strike, side, p.Contract.Expiry),
		Body:  p.Thesis + "\n" + state}
}

// moveAlert words a chain past its bar: the lead, every leg with its own move, and the story behind it.
func moveAlert(m moveChain, key string) Alert {
	legs := []string{}
	for _, l := range m.Legs {
		if l.Symbol != m.Symbol {
			legs = append(legs, fmt.Sprintf("%s %+.1f%%", l.Symbol, l.MovePct))
		}
	}
	when := ""
	if m.Session != MOVE_IN_SESSION {
		when = " outside the session"
	}
	body := fmt.Sprintf("Tied to it: %s.", strings.Join(legs, ", "))
	if m.Story != "" {
		body += "\nStory: " + m.Story
	} else {
		body += "\nNo story on the board explains it yet."
	}
	return Alert{Kind: ALERT_MOVE, Key: key, Symbol: m.Symbol, MovePct: m.MovePct, StoryID: m.StoryID,
		Title: fmt.Sprintf("%s is moving: %s %+.1f%%%s", m.Tag, m.Symbol, m.MovePct, when), Body: body}
}

// watchMoves reads newsd's move board and raises an alert for each chain not yet alerted today at this size.
func (s *Service) watchMoves(ctx context.Context, now time.Time) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(s.NewsURL, "/")+ALERTS_MOVES, nil)
	if err != nil {
		return err
	}
	res, err := s.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("newsd moves: HTTP %d", res.StatusCode)
	}
	var board struct {
		Moves []moveChain `json:"moves"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(nil, res.Body, FINDER_MAX_BODY)).Decode(&board); err != nil {
		return err
	}
	said := map[string]float64{} // key -> the furthest move already alerted
	for _, a := range s.Store.Alerts() {
		said[a.Key] = math.Max(said[a.Key], math.Abs(a.MovePct))
	}
	day := now.In(MARKET_TZ).Format(market.EXPIRY_LAYOUT)
	for _, m := range board.Moves {
		// A chain is a lead and what follows it: a lone instrument moving is its own desk's business.
		if len(m.Legs) < 2 {
			continue
		}
		key := fmt.Sprintf("%s %s %s", m.Tag, day, map[bool]string{true: "up", false: "down"}[m.MovePct > 0])
		if before, ok := said[key]; ok && math.Abs(m.MovePct) < ALERT_AGAIN*before {
			continue
		}
		s.raise(ctx, moveAlert(m, key), now)
	}
	return nil
}

// RunAlerts watches the move board every ALERTS_EVERY, at every hour, until ctx ends.
func (s *Service) RunAlerts(ctx context.Context) {
	if s.NewsURL == "" {
		return
	}
	ticker := time.NewTicker(ALERTS_EVERY)
	defer ticker.Stop()
	for {
		pass, cancel := context.WithTimeout(ctx, ALERTS_TIMEOUT)
		err := s.watchMoves(pass, time.Now())
		cancel()
		if err != nil && ctx.Err() == nil {
			log.Printf("alerts: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
