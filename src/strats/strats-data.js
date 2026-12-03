// The Strategies page's data: the catalog of cards (strategies.json) joined to what the server knows.
// From the runner: each desk strategy's paper record (/api/scoreboard/all) and the plays on the desk. From
// the news service: the calendar of the coming week. With no server (the public site, ?demo) the recording
// in public/demo/ stands in, and "this week" is counted from the moment it was recorded.
import catalog from './strategies.json';
import strings from './strings.json';
import { DEFAULT_RUNNER, STORE_RUNNER, demoFirst, loadDemo, stored } from '../lib/demo.js';

const NEWS_API = (import.meta.env.VITE_NEWS_API || 'http://127.0.0.1:8024').replace(/\/+$/, '');
const SCOREBOARD_PATH = '/api/scoreboard/all';
const PLAYS_PATH = '/api/plays';
const CALENDAR_PATH = '/api/calendar';
const CHART_PATH = '/api/market/chart';
const CHART_RANGE = '1y';
const CHART_INTERVAL = '1d';
const DEMO_STRATS = 'strats.json';
const DEMO_PLAYS = 'plays.json';
const DEMO_NEWS = 'news.json';
const DEMO_MARKETS = 'markets/';
const WEEK_MS = 7 * 24 * 60 * 60 * 1000;
const US_REGION = 'USD';
const IMPACT_HIGH = 'high';
const IMPACT_RANK = { high: 0, medium: 1, low: 2 };
const CATEGORY_EARNINGS = 'earnings';
const CATEGORY_MACRO = 'macro';
const EARNINGS_MAX = 6; // the most reports one card lists
const MACRO_MAX = 4;
const AVOID_MAX = 8;
const PLAYS_MAX = 5;
const DESK_ROWS_MAX = 4; // a desk with many strategies lists its busiest
const STATUS_DONE = 'closed';
const WEEKDAY_COUNT = 5;
const MARKET_ZONE = 'America/New_York';
const DAY_KEY = new Intl.DateTimeFormat('en-CA', { timeZone: MARKET_ZONE, year: 'numeric', month: '2-digit', day: '2-digit' });
const WHEN = new Intl.DateTimeFormat(undefined, { timeZone: MARKET_ZONE, weekday: 'short', month: 'short', day: 'numeric' });
const WEEKDAY = new Intl.DateTimeFormat('en-US', { timeZone: MARKET_ZONE, weekday: 'short' });
const WEEKEND = ['Sat', 'Sun'];
export const DEMO_SYMBOLS = ['SPY', 'NVDA', 'AAL', 'DAL', 'UAL', 'BTC-USD'];
export const DEFAULT_SYMBOL = 'SPY';

/** @typedef {{ kind: string, text: string, why?: string, href?: string, at?: number }} Chance */

const runnerBase = () => stored(STORE_RUNNER, DEFAULT_RUNNER).replace(/\/+$/, '');

async function getJSON(/** @type {string} */ url, /** @type {AbortSignal} */ signal) {
  const res = await fetch(url, { signal });
  if (!res.ok) throw new Error(String(res.status));
  return res.json();
}

/**
 * Everything the page shows besides the catalog. Each part may be missing: a server without a news
 * service still has records, and an older recording has no records.
 * @returns {Promise<{ rows: any[] | null, plays: any[], calendar: any[], now: number, demo: boolean, takenAt: string, offline: boolean }>}
 */
export async function loadStrats(/** @type {AbortSignal} */ signal) {
  if (demoFirst()) {
    const [strats, plays, news] = await Promise.all([DEMO_STRATS, DEMO_PLAYS, DEMO_NEWS].map((f) => loadDemo(f).catch(() => null)));
    const takenAt = strats?.taken_at ?? plays?.taken_at ?? '';
    return { rows: strats?.scoreboard ?? null, plays: plays?.items ?? [], calendar: news?.calendar ?? [], now: Date.parse(takenAt) || Date.now(), demo: true, takenAt, offline: false };
  }
  const base = runnerBase();
  const [rows, plays, calendar] = await Promise.all([
    getJSON(base + SCOREBOARD_PATH, signal).catch(() => null),
    getJSON(base + PLAYS_PATH, signal).catch(() => []),
    getJSON(NEWS_API + CALENDAR_PATH, signal).catch(() => []),
  ]);
  return { rows, plays, calendar, now: Date.now(), demo: false, takenAt: '', offline: rows === null };
}

/** A year of daily candles for a symbol: from the runner, or the demo's recording. */
export async function loadCandles(/** @type {string} */ symbol, /** @type {AbortSignal} */ signal) {
  if (demoFirst()) {
    const recorded = await loadDemo(`${DEMO_MARKETS}${encodeURIComponent(symbol)}.json`);
    return recorded.charts[CHART_RANGE].candles;
  }
  const query = new URLSearchParams({ symbol, range: CHART_RANGE, interval: CHART_INTERVAL });
  return (await getJSON(`${runnerBase()}${CHART_PATH}?${query}`, signal)).candles ?? [];
}

/** A card's paper records: the scoreboard rows of the desk strategies it stands for. */
export function cardRows(/** @type {any} */ card, /** @type {any[] | null} */ rows) {
  if (!rows) return [];
  if (card.deskAll) return rows.filter((r) => r.desk === card.deskAll);
  return (card.desk ?? []).map((d) => rows.find((r) => r.desk === d.desk && r.id === d.id)).filter(Boolean);
}

/** Every card in the catalog, with any desk strategy the catalog does not know added as a card of its own. */
export function allCards(/** @type {any[] | null} */ rows) {
  const known = new Set(catalog.flatMap((c) => (c.desk ?? []).map((d) => `${d.desk}/${d.id}`)));
  const allDesks = new Set(catalog.map((c) => c.deskAll).filter(Boolean));
  const extra = (rows ?? []).filter((r) => !known.has(`${r.desk}/${r.id}`) && !allDesks.has(r.desk)).map((r) => ({
    id: `desk-${r.desk}-${r.id}`.replace(/[^a-z0-9-]+/gi, '-'), name: r.name, suit: 'edge', rarity: 'common', market: 'signals',
    tagline: `${r.desk}: ${r.basis}`, movie: '', steps: [], wins: '', loses: '', stats: { risk: 3, reward: 3, skill: 3 }, hold: '',
    desk: [{ desk: r.desk, id: r.id }], week: ['desk'], sources: [],
  }));
  return [...catalog, ...extra];
}

/** The New York calendar day of a time, as YYYY-MM-DD. */
const dayKey = (/** @type {number} */ at) => DAY_KEY.format(at);

/** Calendar events from now to a week ahead, soonest first, then by impact. */
function comingWeek(/** @type {any[]} */ calendar, /** @type {number} */ now) {
  const today = dayKey(now);
  return calendar
    .map((e) => ({ ...e, at: Date.parse(e.starts_at) }))
    // An all-day event (an earnings date) counts for its whole day, so it is kept from the start of today.
    .filter((e) => Number.isFinite(e.at) && e.at < now + WEEK_MS && (e.at >= now || (e.all_day && dayKey(e.at) >= today)))
    .sort((a, b) => a.at - b.at || (IMPACT_RANK[a.impact] ?? 3) - (IMPACT_RANK[b.impact] ?? 3));
}

/** "Wed, Dec 3" for an event, adding the report's timing when the calendar has it ("After close"). */
function when(/** @type {any} */ e) {
  const timing = (e.detail ?? '').split(' · ')[0];
  return timing && e.category === CATEGORY_EARNINGS ? `${WHEN.format(e.at)}, ${timing.toLowerCase()}` : WHEN.format(e.at);
}

/** Whether a card covers a play: the desk that found it and the option's side, as the card names them. */
export function coversPlay(/** @type {any} */ card, /** @type {any} */ play) {
  if (!card.plays) return false;
  const { found_by: foundBy, right } = card.plays;
  return (!foundBy || foundBy.includes(play.found_by)) && (!right || play.contract?.right === right);
}

/** The deck's cards that cover a play, in deck order. @returns {any[]} */
export function cardsFor(/** @type {any} */ play) {
  return catalog.filter((/** @type {any} */ card) => coversPlay(card, play));
}

/**
 * Where a card could play in the next seven days: the reports and data releases it is built for, the quiet
 * days it is built for, and the plays already on the desk that it covers.
 * @returns {Chance[]}
 */
export function weekChances(/** @type {any} */ card, /** @type {{ plays: any[], calendar: any[], now: number, rows: any[] | null }} */ data) {
  const T = strings.week;
  const week = comingWeek(data.calendar, data.now);
  const earnings = week.filter((e) => e.category === CATEGORY_EARNINGS && e.region === US_REGION && e.symbol);
  const macro = week.filter((e) => e.category === CATEGORY_MACRO && e.region === US_REGION && e.impact === IMPACT_HIGH);
  /** @type {Chance[]} */
  const out = [];
  for (const kind of card.week ?? []) {
    if (kind === 'earnings') {
      const ranked = [...earnings].sort((a, b) => (IMPACT_RANK[a.impact] ?? 3) - (IMPACT_RANK[b.impact] ?? 3) || a.at - b.at);
      for (const e of ranked.slice(0, EARNINGS_MAX)) out.push({ kind, at: e.at, text: T.earnings.replace('{symbol}', e.symbol).replace('{when}', when(e)), why: T.earningsWhy, href: e.url });
    }
    if (kind === 'macro') {
      for (const e of macro.slice(0, MACRO_MAX)) out.push({ kind, at: e.at, text: T.macro.replace('{title}', e.title).replace('{region}', e.region).replace('{when}', when(e)), why: T.macroWhy });
    }
    if (kind === 'quiet') {
      const busy = new Set(macro.map((e) => dayKey(e.at)));
      for (let d = 0, found = 0; d < 7 && found < WEEKDAY_COUNT; d++) {
        const at = data.now + d * WEEK_MS / 7;
        if (WEEKEND.includes(WEEKDAY.format(at)) || busy.has(dayKey(at))) continue;
        found++;
        out.push({ kind, at, text: T.quiet.replace('{when}', WHEN.format(at)), why: T.quietWhy });
      }
    }
    if (kind === 'avoid' && earnings.length) {
      out.push({ kind, text: T.avoid.replace('{list}', [...new Set(earnings.map((e) => e.symbol))].slice(0, AVOID_MAX).join(', ')) });
    }
    if (kind === 'desk') {
      const busiest = [...cardRows(card, data.rows)].sort((a, b) => b.settled - a.settled).slice(0, DESK_ROWS_MAX);
      for (const r of busiest) out.push({ kind, text: T.deskState.replace('{desk}', r.name).replace('{state}', r.state), why: r.reason });
    }
    if (kind === 'plays') {
      const picked = data.plays
        .map((x) => x.play ?? x)
        .filter((p) => p.status !== STATUS_DONE)
        .filter((p) => coversPlay(card, p));
      for (const p of picked.slice(0, PLAYS_MAX)) {
        out.push({ kind, text: T.play.replace('{title}', p.title).replace('{status}', strings.status[p.status] ?? p.status), why: T.playWhy, href: `plays.html?play=${encodeURIComponent(p.id)}` });
      }
    }
  }
  return out;
}
