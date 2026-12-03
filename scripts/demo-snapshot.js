// Records the public demo from the two running services into public/demo/: what every app page
// shows when no runner is set up (src/lib/demo.js). One moment in time, read once, never live.
//
//   plays.json, preview/   every play with its report, the link history, the rulebook, the AI
//                          providers (names only, never keys), the stake dial at every size, and
//                          each play's curve: since its entry, and backtested from BACKTEST_FROM
//   daily.json             the paper record by day: what the Plays page's profit and loss is summed from
//   strats.json            each desk strategy's paper record: what the Strategies page's cards show
//   digests.json           each finished day's news summary (20, 100 and 500 words), for the calendar
//   trading.json           the journal and the source catalog
//   news.json              recent headlines, the calendar, the poll setting and the network meter
//   stories.json           the tradable stories board and the world map: what Home and the Stories tab open on
//   stories-all.json       the board with every story, loaded only when the Tradable switch is turned off
//   stories/               one file per story with its articles and its recorded numbers, loaded when it is opened
//   markets/               a handful of symbols: quote, news, related tickers, a chart per range; and
//                          each play's stock or coin: its chart at the ranges the play page offers
//   home.json              the Home page's quote ribbon, the account, the calendar week and each desk's last pass
//
//   npm start            (in another terminal: the services, with the plays you want to show)
//   node scripts/demo-snapshot.js [runner URL] [news URL] [--only=news,markets]
//
// Left out on purpose: source trust records and stored posts (other people's posts and a score
// on a named account do not belong on a public page), source notes, keys and the webhook secret.
import { mkdirSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const ROOT = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const DEMO_DIR = join(ROOT, 'public', 'demo');
const PREVIEW_DIR = join(DEMO_DIR, 'preview');
const MARKETS_DIR = join(DEMO_DIR, 'markets');
const STORIES_DIR = join(DEMO_DIR, 'stories');
const DEFAULT_RUNNER = 'http://127.0.0.1:8025';
const DEFAULT_NEWS = 'http://127.0.0.1:8024';
const PLAYS_FILE = 'plays.json';
const DAILY_FILE = 'daily.json';
const STRATS_FILE = 'strats.json';
const DIGESTS_FILE = 'digests.json';
const DIGEST_DAYS = 14; // the finished days the calendar can show a summary for
const MS_PER_DAY = 86400000;
const TRADING_FILE = 'trading.json';
const NEWS_FILE = 'news.json';
const STORIES_FILE = 'stories.json';
const STORIES_ALL_FILE = 'stories-all.json';
const MARKETS_INDEX = 'index.json';
const HOME_FILE = 'home.json';
const HOME_DAYS = 8; // today and the week after it, as the Home day strip asks for
// The Home ribbon's set symbols: one list, shared with the page (src/home/home-client.svelte.js).
const RIBBON_FILE = join(ROOT, 'src', 'home', 'ribbon.json');
const RIBBON_MAX = 30; // the most symbols the runner quotes in one request
const PLAY_OPEN = 'armed'; // a play running on the desk
const PREVIEW_BATCH = 8;
const PREVIEW_SIZES_MAX = 64; // the most dial sizes recorded for one play
const JOURNAL_LIMIT = 300;
const NEWS_LIMIT = 400;
// The stories page's own limit (BOARD_LIMIT in src/feed/stories-client.svelte.js), and how much of a story is kept.
const STORIES_LIMIT = 120;
const STORY_ARTICLES = 30;
const STORY_BATCH = 8;
const ONLY_FLAG = '--only=';
// The network page draws rates from the gap between meter readings, so a few are recorded in a row.
const METER_LISTEN_MS = 16000;
const METER_READINGS_MAX = 8;
/** The symbols the markets page can open on the demo. The first is the one it opens on. */
const MARKET_SYMBOLS = ['NVDA', 'SPY', 'BTC-USD', 'AAL', 'DAL', 'UAL'];
const MARKET_FOLLOWING = ['NVDA', 'SPY', 'BTC-USD'];
/** Each range at the candle size the page opens it in. Mirrors INTERVALS in src/markets/market-client.svelte.js. */
const MARKET_RANGES = { '1d': '1m', '5d': '5m', '1mo': '30m', '6mo': '1d', ytd: '1d', '1y': '1d', '5y': '1wk', max: '1mo' };
// The ranges a play's stock chart offers (src/plays/PlayStock.svelte): recorded for every play's symbol too.
const PLAY_CHART_RANGES = ['1d', '5d', '1mo', '6mo'];
const PRICE_DECIMALS = 4; // candles keep four decimals: a third of the bytes, nothing a chart can show
// The demo's backtests enter at this day's close: the Friday the FAA ground stop hit, when these plays were found.
const BACKTEST_FROM = '2026-11-13';
const ENGLISH = 'en'; // the public demo shows English headlines only; the news service names each one's language
const OWNER_NOTE = /owner/i; // a catalog source described as the owner's own stays out of the public demo
const SSE_EVENT = /^event: (.*)$/m;
const SSE_DATA = /^data: (.*)$/m;

const args = process.argv.slice(2);
const urls = args.filter((a) => !a.startsWith('--'));
/** The parts to record, by name; empty records all of them. */
const only = (args.find((a) => a.startsWith(ONLY_FLAG)) ?? ONLY_FLAG).slice(ONLY_FLAG.length).split(',').filter(Boolean);
const runner = (urls[0] ?? DEFAULT_RUNNER).replace(/\/+$/, '');
const news = (urls[1] ?? DEFAULT_NEWS).replace(/\/+$/, '');

async function get(/** @type {string} */ base, /** @type {string} */ path) {
  const res = await fetch(base + path);
  if (!res.ok) throw new Error(`${path}: HTTP ${res.status}`);
  return res.json();
}

function write(/** @type {string} */ dir, /** @type {string} */ file, /** @type {any} */ data) {
  writeFileSync(join(dir, file), JSON.stringify(data));
}

/** An empty folder, so a symbol or play dropped from the demo leaves no stale file behind. */
function emptyDir(/** @type {string} */ dir) {
  mkdirSync(dir, { recursive: true });
  for (const f of readdirSync(dir)) rmSync(join(dir, f));
}

/**
 * The dial's view at each recorded size, keeping only what a resize changes (the page merges it onto the play).
 * The page snaps to the nearest recorded size, so a dial with thousands of sizes (a coin) is sampled.
 */
async function previews(/** @type {{play: any, report: any}} */ item) {
  const { min_units: min, slider_max: max } = item.report.sizing;
  const top = Math.max(max, min + 1);
  const step = Math.max(1, Math.ceil((top - min) / PREVIEW_SIZES_MAX));
  const wanted = [];
  for (let u = min; u <= top; u += step) wanted.push(u);
  /** @type {Record<number, any>} */
  const sizes = {};
  for (let i = 0; i < wanted.length; i += PREVIEW_BATCH) {
    const batch = wanted.slice(i, i + PREVIEW_BATCH);
    const got = await Promise.all(batch.map((k) => get(runner, `/api/plays/${encodeURIComponent(item.play.id)}/preview?units=${k}`)));
    got.forEach((p, n) => {
      sizes[batch[n]] = { play: { qty: p.play.qty, ladder: p.play.ladder, runner: p.play.runner }, report: p.report };
    });
  }
  return sizes;
}

async function recordPlays(/** @type {string} */ takenAt) {
  const items = await get(runner, '/api/plays');
  if (!items.length) throw new Error('the runner has no plays to record. Paste a few links on the plays board first');
  const [links, rules, providers] = await Promise.all([get(runner, '/api/plays/links'), get(runner, '/api/plays/rules'), get(runner, '/api/plays/ai')]);
  // A runner from before the record by day leaves the last recording of it in place.
  const daily = await get(runner, '/api/plays/daily').catch(() => null);
  if (daily) write(DEMO_DIR, DAILY_FILE, daily);
  /** @type {Record<string, any>} */
  const curves = {};
  for (const item of items) {
    const path = `/api/plays/${encodeURIComponent(item.play.id)}/curve`;
    // Best effort: a play with no prices yet has no curve, and the page says so.
    const [live, backtest] = await Promise.all([get(runner, path).catch(() => null), get(runner, `${path}?from=${BACKTEST_FROM}`).catch(() => null)]);
    curves[item.play.id] = { live, backtest };
  }
  emptyDir(PREVIEW_DIR);
  write(DEMO_DIR, PLAYS_FILE, { taken_at: takenAt, backtest_from: BACKTEST_FROM, items, links, rules, providers, curves });
  for (const item of items) write(PREVIEW_DIR, `${item.play.id}.json`, await previews(item));
  return `${items.length} plays`;
}

async function recordStrats(/** @type {string} */ takenAt) {
  const scoreboard = await get(runner, '/api/scoreboard/all');
  write(DEMO_DIR, STRATS_FILE, { taken_at: takenAt, scoreboard });
  return `${scoreboard.length} strategy records`;
}

/** Each finished day's summary the runner has written, for the calendar's day view. */
async function recordDigests(/** @type {string} */ takenAt) {
  const day = (/** @type {number} */ back) => new Date(Date.now() - back * MS_PER_DAY).toISOString().slice(0, 10);
  const { days } = await get(runner, `/api/news/digests?from=${day(DIGEST_DAYS)}&to=${day(0)}`);
  const full = {};
  for (const d of Object.keys(days)) full[d] = await get(runner, `/api/news/digest?day=${d}`);
  write(DEMO_DIR, DIGESTS_FILE, { taken_at: takenAt, days: full });
  return `${Object.keys(full).length} day summaries`;
}

async function recordTrading(/** @type {string} */ takenAt) {
  const [lines, catalog] = await Promise.all([get(runner, `/api/journal?limit=${JOURNAL_LIMIT}`), get(runner, '/api/sources')]);
  // Local times become UTC: the machine's time zone is nobody's business.
  const journal = JSON.parse(JSON.stringify(lines), (key, value) => (key === 'seen_at' && value ? new Date(value).toISOString() : value));
  const sources = (catalog.sources ?? [])
    .filter((/** @type {any} */ s) => !OWNER_NOTE.test(s.note ?? ''))
    .map(({ note: _note, ...rest }) => rest);
  write(DEMO_DIR, TRADING_FILE, { taken_at: takenAt, journal, sources });
  return `${journal.length} journal lines, ${sources.length} sources`;
}

/** Listens to the news stream for a while: the meter's readings in order, and each round's report. */
async function meter() {
  const stats = [];
  const cycles = [];
  const stop = new AbortController();
  const timer = setTimeout(() => stop.abort(), METER_LISTEN_MS);
  try {
    // "after" far past the newest post: only the meter, the plan and the reports are wanted here.
    const res = await fetch(`${news}/api/stream?after=${Number.MAX_SAFE_INTEGER}`, { signal: stop.signal });
    let buffer = '';
    for await (const chunk of res.body.pipeThrough(new TextDecoderStream())) {
      buffer += chunk;
      const messages = buffer.split('\n\n');
      buffer = messages.pop() ?? '';
      for (const message of messages) {
        const name = message.match(SSE_EVENT)?.[1];
        const data = message.match(SSE_DATA)?.[1];
        if (!data) continue;
        if (name === 'stats') stats.push(JSON.parse(data));
        if (name === 'cycle') cycles.unshift(JSON.parse(data));
      }
      if (stats.length >= METER_READINGS_MAX) stop.abort();
    }
  } catch (err) {
    if (!stop.signal.aborted) throw err;
  } finally {
    clearTimeout(timer);
  }
  return { stats, cycles };
}

/** A headline the news service read as English. */
const english = (/** @type {{ lang?: string }} */ e) => e.lang === ENGLISH;

/** One file per story on either board: its articles (the newest few) and its recorded numbers. */
async function recordStories(/** @type {any[]} */ stories) {
  emptyDir(STORIES_DIR);
  const ids = [...new Set(stories.map((s) => s.id))];
  for (let i = 0; i < ids.length; i += STORY_BATCH) {
    const batch = ids.slice(i, i + STORY_BATCH);
    const details = await Promise.all(batch.map((id) => get(news, `/api/stories/${id}`)));
    details.forEach((d, k) => write(STORIES_DIR, `${batch[k]}.json`, { ...d, events: d.events.filter(english).slice(0, STORY_ARTICLES) }));
  }
  return ids.length;
}

async function recordNews(/** @type {string} */ takenAt) {
  const [feed, calendar, settings, stories, storiesAll, world, { stats, cycles }] = await Promise.all([
    get(news, `/api/events?limit=${NEWS_LIMIT}`), get(news, '/api/calendar'), get(news, '/api/settings'),
    get(news, `/api/stories?limit=${STORIES_LIMIT}&tradable=1`), get(news, `/api/stories?limit=${STORIES_LIMIT}`), get(news, '/api/stories/map'), meter(),
  ]);
  const events = feed.filter(english);
  const files = await recordStories([...stories.stories, ...storiesAll.stories]);
  write(DEMO_DIR, NEWS_FILE, { taken_at: takenAt, events, calendar, settings, stats, cycles });
  write(DEMO_DIR, STORIES_FILE, { taken_at: takenAt, stories, world });
  write(DEMO_DIR, STORIES_ALL_FILE, { taken_at: takenAt, stories: storiesAll });
  return `${events.length} headlines, ${calendar.length} calendar events, ${stats.length} meter readings, ${stories.stories.length} tradable stories, ${files} story files`;
}

/** A chart with its candles trimmed to four decimals. */
function slim(/** @type {any} */ chart) {
  const round = (/** @type {number} */ n) => Number(n.toFixed(PRICE_DECIMALS));
  return { ...chart, candles: chart.candles.map((/** @type {any} */ c) => ({ t: c.t, o: round(c.o), h: round(c.h), l: round(c.l), c: round(c.c), v: c.v })) };
}

async function recordMarkets(/** @type {string} */ takenAt) {
  emptyDir(MARKETS_DIR);
  const symbols = [];
  /** @type {Record<string, any>} */
  const quotes = {};
  for (const symbol of MARKET_SYMBOLS) {
    const q = { symbol };
    const [summary, search, related, ...charts] = await Promise.all([
      get(runner, `/api/market/summary?${new URLSearchParams(q)}`),
      get(runner, `/api/market/search?${new URLSearchParams({ q: symbol })}`),
      get(runner, `/api/market/related?${new URLSearchParams(q)}`).catch(() => []),
      ...Object.entries(MARKET_RANGES).map(([range, interval]) => get(runner, `/api/market/chart?${new URLSearchParams({ symbol, range, interval })}`)),
    ]);
    const byRange = Object.fromEntries(Object.keys(MARKET_RANGES).map((range, i) => [range, slim(charts[i])]));
    write(MARKETS_DIR, `${encodeURIComponent(symbol)}.json`, { summary, news: search.news ?? [], related, charts: byRange });
    symbols.push({ symbol, name: summary.name, exchange: summary.exchange, type: summary.type ?? '' });
    quotes[symbol] = { symbol, name: summary.name, price: summary.price, change_pct: summary.change_pct, currency: summary.currency };
  }
  write(MARKETS_DIR, MARKETS_INDEX, { taken_at: takenAt, symbols, following: MARKET_FOLLOWING, quotes });
  // Not in the index: the Markets page never lists them, the play page reads their charts.
  const items = await get(runner, '/api/plays');
  const extra = [...new Set(items.map((/** @type {any} */ x) => x.play.contract?.symbol).filter(Boolean))].filter((sym) => !MARKET_SYMBOLS.includes(sym));
  let charted = 0;
  for (const symbol of extra) {
    const charts = await Promise.all(PLAY_CHART_RANGES.map((range) => get(runner, `/api/market/chart?${new URLSearchParams({ symbol, range, interval: MARKET_RANGES[range] })}`).catch(() => null)));
    const byRange = Object.fromEntries(PLAY_CHART_RANGES.flatMap((range, i) => (charts[i]?.candles ? [[range, slim(charts[i])]] : [])));
    if (!Object.keys(byRange).length) continue;
    write(MARKETS_DIR, `${encodeURIComponent(symbol)}.json`, { charts: byRange });
    charted++;
  }
  return `${symbols.length} symbols, ${charted} play charts`;
}

/**
 * The Home page's own data: quotes for the ribbon's set symbols and the symbols of open plays, the
 * account and its starting capital, the calendar week, and each desk's last pass. A runner from
 * before the account, the calendar or the crypto desk records the page without that part.
 */
async function recordHome(/** @type {string} */ takenAt) {
  const { symbols } = JSON.parse(readFileSync(RIBBON_FILE, 'utf8'));
  const [items, catalog] = await Promise.all([get(runner, '/api/plays'), get(runner, '/api/sources')]);
  const open = items.filter((/** @type {any} */ x) => x.play.status === PLAY_OPEN).map((/** @type {any} */ x) => x.play.contract?.symbol).filter(Boolean);
  const wanted = [...new Set([...symbols, ...open])].slice(0, RIBBON_MAX);
  const quotes = await get(runner, `/api/market/quotes?${new URLSearchParams({ symbols: wanted.join(',') })}`);
  const [account, calendar, crypto, finder, flow] = await Promise.all(
    ['/api/account', `/api/day?days=${HOME_DAYS}`, '/api/plays/crypto', '/api/plays/finder', '/api/plays/flow'].map((path) => get(runner, path).catch(() => null)),
  );
  write(DEMO_DIR, HOME_FILE, { taken_at: takenAt, paper_capital_usd: catalog.go_live?.paper_capital_usd, quotes, account, days: calendar?.days ?? [], crypto, finder, flow });
  return `${quotes.length} ribbon quotes`;
}

const takenAt = new Date().toISOString();
mkdirSync(DEMO_DIR, { recursive: true });
const parts = [['plays', recordPlays], ['strats', recordStrats], ['digests', recordDigests], ['trading', recordTrading], ['news', recordNews], ['markets', recordMarkets], ['home', recordHome]];
let failed = false;
for (const [name, record] of parts) {
  if (only.length && !only.includes(name)) continue;
  try {
    console.log(`${name.padEnd(8)} ${await record(takenAt)}`);
  } catch (err) {
    failed = true;
    console.error(`${name.padEnd(8)} not recorded: ${err instanceof Error ? err.message : err}. Start the services with npm start.`);
  }
}
if (failed) process.exit(1);
console.log(`\nRecorded the demo into public/demo/ (taken ${takenAt}).`);
