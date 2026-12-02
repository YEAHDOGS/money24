package news

import (
	"encoding/json"
	"net/url"
	"strings"
	"unicode"
)

// A headline's language, guessed from its own words, so Money 24 can lean on English coverage: English
// stories lead the board and English headlines name a story. Rules in languages.json.
const (
	LANGUAGES_FILE  = "languages.json"
	LANG_ENGLISH    = "en"
	LANG_JAPANESE   = "ja"  // any kana makes a headline Japanese, though most of its letters may be Han
	LANG_ALL        = "all" // ?lang=all: every language, not just English
	LANG_UNKNOWN    = "und" // a script lang.go does not name
	GOOGLE_NEWS     = "news.google.com"
	GOOGLE_LANG_KEY = "hl" // a Google News feed's language: en-US, pt-BR, ja
	LANG_TAG_SEP    = "-"
	// A headline is in another script when at least this share of its letters, and this many, are outside Latin.
	NON_LATIN_SHARE = 0.25
	NON_LATIN_MIN   = 3
)

// SCRIPTS name a headline by its script, checked in order: kana before Han, so Japanese is not read as Chinese.
var SCRIPTS = []struct {
	table *unicode.RangeTable
	lang  string
}{
	{unicode.Hiragana, LANG_JAPANESE}, {unicode.Katakana, LANG_JAPANESE}, {unicode.Hangul, "ko"}, {unicode.Han, "zh"},
	{unicode.Cyrillic, "ru"}, {unicode.Arabic, "ar"}, {unicode.Hebrew, "he"}, {unicode.Greek, "el"},
	{unicode.Devanagari, "hi"}, {unicode.Bengali, "bn"}, {unicode.Gujarati, "gu"}, {unicode.Tamil, "ta"},
	{unicode.Thai, "th"},
}

// languageRules is languages.json.
type languageRules struct {
	MinScore  int `json:"min_score"`
	Languages []struct {
		ID      string   `json:"id"`
		Words   []string `json:"words"`
		Letters string   `json:"letters"`
	} `json:"languages"`
}

// langGuesser names a headline's language from its words, letters and script, with its feed's language as the tiebreak.
type langGuesser struct {
	minScore int
	order    []string            // language ids in file order, for ties
	words    map[string][]string // word -> languages that use it
	letters  map[rune][]string   // letter -> languages that use it
	feedLang map[string]string   // feed id -> the language it publishes in
}

func loadLangGuesser(sources []Source) (*langGuesser, error) {
	raw, err := defaults.ReadFile(LANGUAGES_FILE)
	if err != nil {
		return nil, err
	}
	var rules languageRules
	if err := json.Unmarshal(raw, &rules); err != nil {
		return nil, err
	}
	g := &langGuesser{minScore: rules.MinScore, words: map[string][]string{}, letters: map[rune][]string{}, feedLang: map[string]string{}}
	for _, l := range rules.Languages {
		g.order = append(g.order, l.ID)
		for _, w := range l.Words {
			g.words[w] = append(g.words[w], l.ID)
		}
		for _, r := range l.Letters {
			g.letters[r] = append(g.letters[r], l.ID)
		}
	}
	for _, s := range sources {
		if lang := sourceLang(s); lang != "" {
			g.feedLang[s.ID] = lang
		}
	}
	return g, nil
}

// sourceLang is the language a source names, or the hl a Google News feed asks for.
func sourceLang(s Source) string {
	if s.Lang != "" {
		return s.Lang
	}
	u, err := url.Parse(s.URL)
	if err != nil || u.Hostname() != GOOGLE_NEWS {
		return ""
	}
	tag := u.Query().Get(GOOGLE_LANG_KEY)
	return strings.ToLower(strings.SplitN(tag, LANG_TAG_SEP, 2)[0])
}

// guess names a headline's language: a script's when most of it is outside Latin letters, otherwise the
// language whose words and letters it uses most: English unless another clearly wins, and the feed's own unless English outscores it.
func (g *langGuesser) guess(title, feed string) string {
	if lang := scriptLang(title); lang != "" {
		return lang
	}
	score := map[string]int{}
	for _, w := range words(headline(title)) {
		for _, lang := range g.words[w] {
			score[lang]++
		}
	}
	lettered := map[string]bool{}
	for _, r := range strings.ToLower(title) {
		for _, lang := range g.letters[r] {
			lettered[lang] = true
		}
	}
	for lang := range lettered {
		score[lang]++
	}
	feedLang := g.feedLang[feed]
	best := ""
	for _, lang := range g.order {
		if lang != LANG_ENGLISH && (score[lang] > score[best] || score[lang] == score[best] && lang == feedLang) {
			best = lang
		}
	}
	if best != "" && score[best] >= g.minScore && score[best] > score[LANG_ENGLISH] {
		return best
	}
	if feedLang != "" && score[feedLang] >= score[LANG_ENGLISH] {
		return feedLang
	}
	return LANG_ENGLISH
}

// scriptLang names a headline written mostly outside Latin letters by its commonest script, or "" for Latin.
func scriptLang(title string) string {
	latin, other := 0, 0
	counts := map[string]int{}
	for _, r := range title {
		if !unicode.IsLetter(r) {
			continue
		}
		if unicode.Is(unicode.Latin, r) {
			latin++
			continue
		}
		other++
		lang := LANG_UNKNOWN
		for _, s := range SCRIPTS {
			if unicode.Is(s.table, r) {
				lang = s.lang
				break
			}
		}
		counts[lang]++
	}
	if other < NON_LATIN_MIN || float64(other) < NON_LATIN_SHARE*float64(latin+other) {
		return ""
	}
	if counts[LANG_JAPANESE] > 0 {
		return LANG_JAPANESE
	}
	best := LANG_UNKNOWN
	for lang, n := range counts {
		if n > counts[best] || n == counts[best] && lang < best {
			best = lang
		}
	}
	return best
}
