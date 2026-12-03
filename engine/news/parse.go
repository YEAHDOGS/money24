package news

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"html"
	"io"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const (
	SUMMARY_MAX_CHARS = 600
	ERROR_SNIPPET     = 160
	SCHEME_HTTP       = "http"
	SCHEME_HTTPS      = "https"
	MAX_BUNDLE        = 8 // related articles read from one bundled item
	MEDIA_IMAGE       = "image"
	// The widest a picture is shown is about 400 CSS pixels, asked for at twice that on sharp screens.
	PICTURE_WIDE_ENOUGH = 800
)

var (
	// One related article in a bundled item: its link, its headline, then its outlet.
	BUNDLE_ARTICLE = regexp.MustCompile(`<a href="([^"]+)"[^>]*>(.*?)</a>(?:&nbsp;|\s)*<font[^>]*>(.*?)</font>`)
	TIME_LAYOUTS   = []string{
		time.RFC1123Z, time.RFC1123, time.RFC3339, time.RFC3339Nano,
		"Mon, 2 Jan 2006 15:04:05 -0700", "Mon, 2 Jan 2006 15:04:05 MST",
		"Mon, 02 Jan 2006 15:04 -0700", "2 Jan 2006 15:04:05 -0700",
		"Mon, 02 Jan 06 15:04:05 -0700", // a two-digit year, as CISA writes it
		"2006-01-02T15:04:05-07:00", "2006-01-02 15:04:05", "20060102T150405Z",
	}
)

// Event is one headline, filing or release, ready to store.
type Event struct {
	PublishedAt *time.Time `json:"published_at"`
	Feed        string     `json:"feed"`
	Source      string     `json:"source"`
	Kind        string     `json:"kind"`
	Title       string     `json:"title"`
	URL         string     `json:"url"`
	Summary     string     `json:"summary,omitempty"`
	Lang        string     `json:"lang,omitempty"`
	Country     string     `json:"country,omitempty"`
	Tags        []string   `json:"tags"`
	Image       string     `json:"image,omitempty"`      // a link to the outlet's own picture for the article
	Author      string     `json:"author,omitempty"`     // the byline the feed gives, names joined by commas
	OutletURL   string     `json:"outlet_url,omitempty"` // the outlet's own site, as the item names it or the link's origin
	// The archive's fields, left out of the live feed to keep it light; the archive API serves them.
	Excerpt string `json:"-"` // up to EXCERPT_MAX_CHARS of plain text from the feed's own content or description
	FeedURL string `json:"-"` // the exact address the item was fetched from
}

// Market is one prediction market and its current odds.
type Market struct {
	ID       string
	Venue    string
	Question string
	Slug     string
	EndAt    *time.Time
	Volume   float64
	Prices   json.RawMessage
	Tags     []string
}

// Batch is what one poll found. Unchanged means the source answered 304 Not Modified.
type Batch struct {
	Events    []Event
	Markets   []Market
	Unchanged bool
}

type poller func(ctx context.Context, src Source, f *Fetcher, tagger *Tagger) (Batch, error)

// POLLERS maps each sources.json type to the function that polls it.
var POLLERS = map[string]poller{
	TYPE_RSS:        pollFeed,
	TYPE_GDELT:      pollGDELT,
	TYPE_POLYMARKET: pollPolymarket,
}

// --- RSS 2.0, RSS 1.0 (RDF) and Atom ---

type feedItem struct {
	Title       string       `xml:"title"`
	Links       []string     `xml:"link"`
	Description string       `xml:"description"`
	Encoded     string       `xml:"encoded"` // content:encoded, the article's body when the feed carries it
	PubDate     string       `xml:"pubDate"`
	Date        string       `xml:"date"` // dc:date
	GUID        string       `xml:"guid"`
	Outlet      feedSource   `xml:"source"` // the publisher, on a feed that carries many (Google News)
	Authors     []feedPerson `xml:"author"`
	Creators    []string     `xml:"creator"` // dc:creator
	// The article's picture, in whichever of the three usual places the feed puts it.
	Thumbnails []feedMedia `xml:"http://search.yahoo.com/mrss/ thumbnail"`
	Media      []feedMedia `xml:"http://search.yahoo.com/mrss/ content"`
	Enclosures []feedMedia `xml:"enclosure"`
}

// feedMedia is one media:thumbnail, media:content or enclosure of a feed item.
type feedMedia struct {
	URL    string `xml:"url,attr"`
	Type   string `xml:"type,attr"`
	Medium string `xml:"medium,attr"`
	Width  int    `xml:"width,attr"`
}

// picture is the image a feed item carries, as an https link, or "" when it carries none. When the
// feed offers several sizes it is the smallest one still wide enough for a banner, and the widest when
// none is: the page resizes it again, so a larger file only costs time. An item's media can also be
// video or audio; those are passed over.
func (it feedItem) picture() string {
	best, width := "", -1
	for _, group := range [][]feedMedia{it.Media, it.Thumbnails, it.Enclosures} {
		for _, m := range group {
			kind := firstNonEmpty(m.Medium, m.Type, MEDIA_IMAGE)
			if !strings.HasPrefix(kind, MEDIA_IMAGE) || !strings.HasPrefix(m.URL, SCHEME_HTTPS+"://") {
				continue
			}
			smaller := m.Width >= PICTURE_WIDE_ENOUGH && m.Width < width
			wider := width < PICTURE_WIDE_ENOUGH && m.Width > width
			if !smaller && !wider {
				continue
			}
			best, width = m.URL, m.Width
		}
		if best != "" {
			return best
		}
	}
	return ""
}

type atomLink struct {
	Href string `xml:"href,attr"`
	Rel  string `xml:"rel,attr"`
}

type atomEntry struct {
	Title     string       `xml:"title"`
	Links     []atomLink   `xml:"link"`
	Summary   atomText     `xml:"summary"`
	Content   atomText     `xml:"content"`
	Updated   string       `xml:"updated"`
	Published string       `xml:"published"`
	Authors   []feedPerson `xml:"author"`
}

type feedDoc struct {
	Channel struct {
		Items []feedItem `xml:"item"`
	} `xml:"channel"`
	Items   []feedItem  `xml:"item"`
	Entries []atomEntry `xml:"entry"`
}

func pollFeed(ctx context.Context, src Source, f *Fetcher, tagger *Tagger) (Batch, error) {
	body, err := f.get(ctx, src.ID, src.URL)
	if err != nil || body == nil {
		return Batch{Unchanged: err == nil}, err
	}
	events, err := parseFeed(body, src)
	if err != nil {
		return Batch{}, err
	}
	tagAll(events, tagger)
	return Batch{Events: events}, nil
}

func parseFeed(body []byte, src Source) ([]Event, error) {
	dec := xml.NewDecoder(bytes.NewReader(body))
	dec.Strict = false
	dec.Entity = xml.HTMLEntity
	dec.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }
	var doc feedDoc
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("parse: %w", err)
	}

	events := []Event{}
	for _, it := range append(doc.Channel.Items, doc.Items...) {
		link := firstNonEmpty(append(it.Links, it.GUID)...)
		if src.Bundle {
			events = append(events, bundleEvents(src, it, link)...)
			continue
		}
		e, ok := newEvent(src, it.Title, link, it.Description, firstNonEmpty(it.PubDate, it.Date))
		if !ok {
			continue
		}
		e.Image = it.picture()
		e.Author = byline(it.Authors, it.Creators)
		e.Excerpt = excerpt(firstNonEmpty(it.Encoded, it.Description))
		// A feed that republishes others names the real outlet per item; that is the article's network.
		e.Source = firstNonEmpty(clean(it.Outlet.Name, 0), e.Source)
		e.OutletURL = firstNonEmpty(webURL(it.Outlet.URL), origin(e.URL))
		events = append(events, e)
	}
	for _, en := range doc.Entries {
		summary, content := en.Summary.value(), en.Content.value()
		e, ok := newEvent(src, en.Title, atomHref(en.Links), firstNonEmpty(summary, content),
			firstNonEmpty(en.Published, en.Updated))
		if !ok {
			continue
		}
		e.Author = byline(en.Authors, nil)
		e.Excerpt = excerpt(firstNonEmpty(content, summary))
		e.OutletURL = origin(e.URL)
		events = append(events, e)
	}
	return events, nil
}

// bundleEvents reads one item of a feed that bundles many outlets: the item itself, published by the
// outlet it names, and the related coverage listed in its description, one article per outlet.
// Their summaries are dropped: they are the same list of other outlets' headlines, not the article.
// The link is the aggregator's redirect (news.google.com); the article's own address is not in the
// feed and would take a request per article to learn, so only the outlet's site is kept beside it.
func bundleEvents(src Source, it feedItem, link string) []Event {
	published := firstNonEmpty(it.PubDate, it.Date)
	outlet := clean(it.Outlet.Name, 0)
	events := []Event{}
	if e, ok := newEvent(src, strings.TrimSuffix(clean(it.Title, 0), TITLE_DASH+outlet), link, "", published); ok {
		e.Source = firstNonEmpty(outlet, src.Label)
		e.OutletURL = webURL(it.Outlet.URL)
		e.Author = byline(it.Authors, it.Creators)
		events = append(events, e)
	}
	for _, m := range BUNDLE_ARTICLE.FindAllStringSubmatch(it.Description, MAX_BUNDLE) {
		if m[1] == link {
			continue
		}
		if e, ok := newEvent(src, m[2], html.UnescapeString(m[1]), "", published); ok {
			e.Source = firstNonEmpty(clean(m[3], 0), src.Label)
			events = append(events, e)
		}
	}
	return events
}

func newEvent(src Source, title, link, summary, published string) (Event, bool) {
	title = clean(title, 0)
	link = strings.TrimSpace(link)
	// Only web links: the desktop shell hands clicked links to the OS, so no other scheme may pass.
	u, err := url.Parse(link)
	if title == "" || err != nil || (u.Scheme != SCHEME_HTTP && u.Scheme != SCHEME_HTTPS) {
		return Event{}, false
	}
	return Event{
		PublishedAt: parseTime(published),
		Feed:        src.ID,
		Source:      src.Label,
		Kind:        src.Kind,
		Title:       title,
		URL:         link,
		Summary:     clean(summary, SUMMARY_MAX_CHARS),
		FeedURL:     src.URL,
	}, true
}

func atomHref(links []atomLink) string {
	for _, l := range links {
		if l.Rel == "" || l.Rel == "alternate" {
			return l.Href
		}
	}
	if len(links) > 0 {
		return links[0].Href
	}
	return ""
}

// --- GDELT DOC 2.0: global news in 100+ languages ---

type gdeltDoc struct {
	Articles []struct {
		URL           string `json:"url"`
		Title         string `json:"title"`
		SeenDate      string `json:"seendate"`
		Domain        string `json:"domain"`
		Language      string `json:"language"`
		SourceCountry string `json:"sourcecountry"`
	} `json:"articles"`
}

func pollGDELT(ctx context.Context, src Source, f *Fetcher, tagger *Tagger) (Batch, error) {
	body, err := f.getGDELT(ctx, src.ID, src.URL)
	if err != nil || body == nil {
		return Batch{Unchanged: err == nil}, err
	}
	events, err := parseGDELT(body, src)
	if err != nil {
		return Batch{}, err
	}
	tagAll(events, tagger)
	return Batch{Events: events}, nil
}

func parseGDELT(body []byte, src Source) ([]Event, error) {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		return nil, nil // GDELT answers an empty body when nothing matched
	}
	if trimmed[0] != '{' {
		return nil, fmt.Errorf("gdelt: %s", snippet(trimmed))
	}
	var doc gdeltDoc
	if err := json.Unmarshal(trimmed, &doc); err != nil {
		return nil, fmt.Errorf("gdelt parse: %w", err)
	}

	events := []Event{}
	for _, a := range doc.Articles {
		e, ok := newEvent(src, a.Title, a.URL, "", a.SeenDate)
		if !ok {
			continue
		}
		// GDELT gives no byline and no text: only the outlet's domain, language and country.
		e.Source = firstNonEmpty(a.Domain, src.Label)
		e.OutletURL = origin(e.URL)
		e.Lang = a.Language
		e.Country = a.SourceCountry
		events = append(events, e)
	}
	return events, nil
}

// --- Polymarket: what is tradable right now, and at what odds ---

type polymarketMarket struct {
	ID            json.RawMessage `json:"id"`
	Question      string          `json:"question"`
	Slug          string          `json:"slug"`
	EndDate       string          `json:"endDate"`
	VolumeNum     float64         `json:"volumeNum"`
	Outcomes      json.RawMessage `json:"outcomes"`
	OutcomePrices json.RawMessage `json:"outcomePrices"`
}

func pollPolymarket(ctx context.Context, src Source, f *Fetcher, tagger *Tagger) (Batch, error) {
	body, err := f.get(ctx, src.ID, src.URL)
	if err != nil || body == nil {
		return Batch{Unchanged: err == nil}, err
	}
	var raw []polymarketMarket
	if err := json.Unmarshal(body, &raw); err != nil {
		return Batch{}, fmt.Errorf("polymarket parse: %w", err)
	}

	markets := make([]Market, 0, len(raw))
	for _, m := range raw {
		id := strings.Trim(string(m.ID), `"`)
		if id == "" || m.Question == "" {
			continue
		}
		prices, _ := json.Marshal(map[string][]string{
			"outcomes": stringList(m.Outcomes),
			"prices":   stringList(m.OutcomePrices),
		})
		markets = append(markets, Market{
			ID:       VENUE_POLYMARKET + ":" + id,
			Venue:    VENUE_POLYMARKET,
			Question: m.Question,
			Slug:     m.Slug,
			EndAt:    parseTime(m.EndDate),
			Volume:   m.VolumeNum,
			Prices:   prices,
			Tags:     tagger.match(m.Question),
		})
	}
	return Batch{Markets: markets}, nil
}

// stringList reads a JSON array that may arrive as a real array or as a string holding one.
func stringList(raw json.RawMessage) []string {
	out := []string{}
	if len(raw) == 0 {
		return out
	}
	if raw[0] == '"' {
		var inner string
		if json.Unmarshal(raw, &inner) != nil {
			return out
		}
		raw = json.RawMessage(inner)
	}
	var items []any
	if json.Unmarshal(raw, &items) != nil {
		return out
	}
	for _, it := range items {
		out = append(out, fmt.Sprint(it))
	}
	return out
}

// --- helpers ---

func tagAll(events []Event, tagger *Tagger) {
	for i := range events {
		events[i].Tags = tagger.match(events[i].Title + " " + events[i].Summary)
	}
}

// clean strips HTML, decodes entities, collapses whitespace and truncates to limit runes (0 = no limit).
func clean(s string, limit int) string {
	s = plainText(s)
	runes := []rune(s)
	if limit > 0 && len(runes) > limit {
		return string(runes[:limit]) + ELLIPSIS
	}
	return s
}

func parseTime(s string) *time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	for _, layout := range TIME_LAYOUTS {
		if t, err := time.Parse(layout, s); err == nil {
			utc := t.UTC()
			return &utc
		}
	}
	return nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v = strings.TrimSpace(v); v != "" {
			return v
		}
	}
	return ""
}

func snippet(b []byte) string {
	s := clean(string(b), ERROR_SNIPPET)
	if s == "" {
		return "(empty body)"
	}
	return s
}
