// Package tuning holds the tuning events: moves Money 24 should have caught and did not, each with
// the real headlines and quotes of the hour and what the engine has to conclude from them. The
// record is data (events.json); the replay that holds the engine to it is plays/tuning_test.go.
package tuning

import (
	_ "embed"
	"encoding/json"
	"time"

	"github.com/YEAHDOGS/money24/engine/market"
)

//go:embed events.json
var eventsFile []byte

// Leg is one instrument an event moved.
type Leg struct {
	Symbol string  `json:"symbol"`
	From   float64 `json:"from"`
	To     float64 `json:"to"`
	Pct    float64 `json:"pct"`
	When   string  `json:"when"`
}

// Headline is one headline as it ran. Approx marks a minute that is a placeholder: the feed gave only the day.
type Headline struct {
	At     time.Time `json:"at"`
	Approx bool      `json:"approx,omitempty"`
	Feed   string    `json:"feed,omitempty"` // a source id from news/sources.json when it came from one of ours
	Source string    `json:"source"`
	Title  string    `json:"title"`
}

// Expect is what the engine has to conclude at one moment of an event.
type Expect struct {
	Tags    []string `json:"tags,omitempty"`    // the story carries each of these watchlist tags
	Primary bool     `json:"primary,omitempty"` // the story holds a primary source
	Reading string   `json:"reading,omitempty"` // its coverage-against-volume reading
	// Move is a chain on the move board: its tag, its lead when one is named, and legs it must list.
	Move *struct {
		Tag  string   `json:"tag"`
		Lead string   `json:"lead,omitempty"`
		Legs []string `json:"legs"`
	} `json:"move,omitempty"`
	// AIAnswer is what two agreeing AI apps are taken to say when the headlines take no side. The
	// replay checks what the finder does with that answer, not the apps themselves.
	AIAnswer *struct {
		Direction string   `json:"direction"`
		Tickers   []string `json:"tickers"`
	} `json:"ai_answer,omitempty"`
	Pick      *Pick  `json:"pick,omitempty"`
	StillOpen string `json:"still_open,omitempty"` // why nothing more is asserted yet
}

// Pick is the finder's play: one of these symbols, on this side.
type Pick struct {
	Symbols []string `json:"symbols"`
	Right   string   `json:"right"` // call or put
}

// Check is one moment of an event: the quotes of that hour and what must follow from them.
type Check struct {
	At     time.Time     `json:"at"`
	Note   string        `json:"note"`
	Quotes []market.Tick `json:"quotes"`
	Expect Expect        `json:"expect"`
}

// Event is one move Money 24 missed.
type Event struct {
	ID    string `json:"id"`
	Date  string `json:"date"`
	Title string `json:"title"`
	What  string `json:"what"`
	Tell  struct {
		At   string `json:"at"`
		What string `json:"what"`
	} `json:"tell"` // the earliest public sign
	Window    string     `json:"window"` // how long there was between the tell and the move
	Moved     []Leg      `json:"moved"`
	Paid      string     `json:"paid"`
	Blind     []string   `json:"blind"` // why the desk saw nothing
	Fixed     []string   `json:"fixed"` // what now catches it
	Open      []string   `json:"open"`  // what is still missing
	Headlines []Headline `json:"headlines"`
	Checks    []Check    `json:"checks"`
}

// Events returns every tuning event, oldest first.
func Events() ([]Event, error) {
	var doc struct {
		Events []Event `json:"events"`
	}
	err := json.Unmarshal(eventsFile, &doc)
	return doc.Events, err
}
