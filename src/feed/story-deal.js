// The strategy cards a story could be played with, each with the reasons it was dealt: the story's own numbers,
// the stock finder's last decision about it and the plays already on the desk. Dealt by fixed rules, not a model,
// so a story always deals the same hand and every reason can be checked against the page.
// Only a story with enough articles is dealt a hand. The cards are the Strategies page's catalog, read the first
// time a hand is dealt; the desk's plays and the finder's notes come from the runner, or the demo's recording.
import strings from './stories.json';
import { pace, signedPct } from './story-format.js';
import { fill } from '../plays/play-format.js';
import { DEFAULT_RUNNER, STORE_RUNNER, demoFirst, loadDemo, stored } from '../lib/demo.js';

export const MIN_DEAL_ARTICLES = 5; // a smaller story is too thin to play
const MAX_HAND = 6;
const LOUD = 60; // attention from here up is a story the market is reading
const DESK_FRESH_MS = 120000; // the desk is read again after two minutes
const PERCENT = 100;
const RELATION_DIRECT = 'direct';
const BULLISH = 'bullish';
const BEARISH = 'bearish';
const SPLIT = ['unclear', 'mixed'];
const CATEGORY_EARNINGS = 'earnings';
const READING_EXHAUSTED = 'exhausted';
const READING_CONFIRMED = 'confirmed';
const CRYPTO_SUFFIX = '-USD';
const WHALE_FINDERS = ['flow', 'scout'];
const STATUS_CLOSED = 'closed';
const PLAYS_PATH = '/api/plays';
const FINDER_PATH = '/api/plays/finder';
const DEMO_PLAYS = 'plays.json';
const DEMO_HOME = 'home.json';
const T = strings.deal;
// The catalog cards a story can deal (src/strats/strategies.json), and how well each fits when its rule holds: the hand is sorted by it.
const CARDS = {
  catalyst: 'news-catalyst', call: 'long-call', spread: 'bull-call-spread', put: 'protective-put', straddle: 'straddle', strangle: 'strangle',
  condor: 'iron-condor', trend: 'trend-rider', whales: 'follow-the-whales', favorites: 'favorites', kelly: 'half-kelly', crypto: 'crypto-breakout',
};
const WEIGHT = { catalyst: 5, catalystLoud: 7, call: 6, spread: 4, put: 6, straddle: 5, strangle: 3, condor: 4, trend: 4, whales: 5, favorites: 3, kelly: 1, crypto: 4 };

/** @typedef {{ plays: any[], notes: any[] }} Desk */
/** @typedef {{ card: any, why: string[], plays: any[] }} Dealt */

/** @type {Promise<any[]> | null} */
let catalog = null;
/** @type {{ at: number, desk: Promise<Desk> } | null} */
let desk = null;

/** The Strategies page's cards, loaded once. */
export function loadCatalog() {
  catalog ??= import('../strats/strategies.json').then((m) => m.default);
  return catalog;
}

/** The desk's plays and the finder's last notes, read at most every two minutes. An unreachable runner deals from the story alone. */
export function loadDesk() {
  if (desk && Date.now() - desk.at < DESK_FRESH_MS) return desk.desk;
  desk = { at: Date.now(), desk: readDesk() };
  return desk.desk;
}

/** @returns {Promise<Desk>} */
async function readDesk() {
  if (demoFirst()) {
    const [plays, home] = await Promise.all([loadDemo(DEMO_PLAYS).catch(() => null), loadDemo(DEMO_HOME).catch(() => null)]);
    return { plays: (plays?.items ?? []).map((/** @type {any} */ x) => x.play ?? x), notes: home?.finder?.notes ?? [] };
  }
  const base = stored(STORE_RUNNER, DEFAULT_RUNNER).replace(/\/+$/, '');
  const get = (/** @type {string} */ path) => fetch(base + path).then((r) => (r.ok ? r.json() : null)).catch(() => null);
  const [plays, finder] = await Promise.all([get(PLAYS_PATH), get(FINDER_PATH)]);
  return { plays: (plays ?? []).map((/** @type {any} */ x) => x.play ?? x), notes: finder?.notes ?? [] };
}

/**
 * The hand a story deals: the cards that fit it, best fit first, each with its reasons.
 * @param {import('./stories-client.svelte.js').Story} story
 * @param {any[]} cards the catalog
 * @param {Desk} deskNow
 * @returns {Dealt[]}
 */
export function deal(story, cards, deskNow) {
  if (story.articles < MIN_DEAL_ARTICLES) return [];
  const direct = story.links.find((l) => l.relation === RELATION_DIRECT && l.quoted) ?? story.links.find((l) => l.relation === RELATION_DIRECT);
  const symbol = story.reading.symbol || direct?.symbol || '';
  const lean = direct?.angle ?? story.angle.label;
  const loud = story.attention.score >= LOUD;
  const note = deskNow.notes.find((n) => n.story_id === story.id);
  const tied = deskNow.plays.filter((p) => p.story_id === story.id);
  const whales = deskNow.plays.filter((p) => symbol && p.contract?.symbol === symbol && p.status !== STATUS_CLOSED && WHALE_FINDERS.includes(p.found_by));
  const terms = story.angle.terms.length
    ? fill(T.terms, { up: story.angle.bullish, down: story.angle.bearish, words: story.angle.terms.map((t) => t.term).join(', ') }) : '';
  const move = direct?.quoted ? fill(T.move, { symbol: direct.symbol, move: signedPct(direct.move_pct), pace: pace(direct.rel_volume) }) : '';
  const coverage = fill(T.coverage, { articles: story.articles, outlets: story.outlets, attention: Math.round(story.attention.score), trend: strings.trends[story.attention.trend] ?? story.attention.trend });
  const finder = note ? fill(T.finder[note.outcome] ?? T.finder.skipped, { symbol: note.symbol ?? symbol, why: note.why ?? '' }) : '';
  const busiest = [...story.markets].sort((a, b) => b.volume - a.volume)[0];

  /** @type {{ id: string, weight: number, why: string[], plays?: any[] }[]} */
  const fits = [];
  if (symbol) fits.push({ id: CARDS.catalyst, weight: loud ? WEIGHT.catalystLoud : WEIGHT.catalyst, why: [coverage, direct ? fill(T.direct, { symbol, why: direct.why }) : '', finder], plays: tied });
  if (symbol && lean === BULLISH) {
    fits.push({ id: CARDS.call, weight: WEIGHT.call, why: [fill(T.bullish, { symbol }), terms, move] });
    fits.push({ id: CARDS.spread, weight: WEIGHT.spread, why: [fill(T.spread, { validity: Math.round(story.validity.score) }), terms] });
  }
  if (symbol && lean === BEARISH) fits.push({ id: CARDS.put, weight: WEIGHT.put, why: [fill(T.bearish, { symbol }), terms, move] });
  if (symbol && ((SPLIT.includes(lean) && loud) || story.category === CATEGORY_EARNINGS)) {
    const split = story.category === CATEGORY_EARNINGS ? T.earnings : fill(T.split, { up: story.angle.bullish, down: story.angle.bearish });
    fits.push({ id: CARDS.straddle, weight: WEIGHT.straddle, why: [split, coverage] });
    fits.push({ id: CARDS.strangle, weight: WEIGHT.strangle, why: [split, T.strangle] });
  }
  if (symbol && story.reading.label === READING_EXHAUSTED && direct?.quoted) fits.push({ id: CARDS.condor, weight: WEIGHT.condor, why: [fill(T.exhausted, { symbol, move: signedPct(direct.move_pct) })] });
  if (symbol && story.reading.label === READING_CONFIRMED && direct?.quoted) fits.push({ id: CARDS.trend, weight: WEIGHT.trend, why: [fill(T.confirmed, { symbol, pace: pace(direct.rel_volume) }), move] });
  if (whales.length) fits.push({ id: CARDS.whales, weight: WEIGHT.whales, why: whales.map((p) => fill(T.whales, { symbol, title: p.title })), plays: whales });
  if (busiest) {
    fits.push({ id: CARDS.favorites, weight: WEIGHT.favorites, why: [fill(T.markets, { n: story.markets.length, question: busiest.question, yes: Math.round(busiest.yes * PERCENT) })] });
    fits.push({ id: CARDS.kelly, weight: WEIGHT.kelly, why: [T.kelly] });
  }
  if (symbol.endsWith(CRYPTO_SUFFIX)) fits.push({ id: CARDS.crypto, weight: WEIGHT.crypto, why: [fill(T.crypto, { symbol }), move] });

  return fits
    .map((f) => ({ ...f, card: cards.find((c) => c.id === f.id) }))
    .filter((f) => f.card)
    .sort((a, b) => b.weight - a.weight)
    .slice(0, MAX_HAND)
    .map((f) => ({ card: f.card, why: f.why.filter(Boolean), plays: f.plays ?? [] }));
}
