import strings from './strings.json';
import { stored, STORE_RUNNER, DEFAULT_RUNNER } from '../lib/demo.js';
import { fill, pnl, signedPct, usd } from '../plays/play-format.js';

const API_PATH = '/api/plays/daily';
const TONE_UP = 'text-ok';
const TONE_DOWN = 'text-bad';
const TONE_FLAT = 'text-white';
const SEPARATOR = ' · ';
// The runner names each day as a New York date (YYYY-MM-DD); UTC keeps that date as written.
const DAY = new Intl.DateTimeFormat(undefined, { weekday: 'short', month: 'short', day: 'numeric', year: 'numeric', timeZone: 'UTC' });
// A fill's day is read in New York, the zone the runner's days are in (its zone data is built in).
const SHORT_DAY = new Intl.DateTimeFormat(undefined, { month: 'short', day: 'numeric', timeZone: 'America/New_York' });

/** Reads the paper record by day from the configured runner. */
export async function readDaily(/** @type {AbortSignal} */ signal) {
  const base = stored(STORE_RUNNER, DEFAULT_RUNNER).replace(/\/+$/, '');
  const response = await fetch(base + API_PATH, { signal });
  if (!response.ok) throw new Error(String(response.status));
  const record = await response.json();
  if (!Array.isArray(record?.days) || !Array.isArray(record?.open)) throw new Error(strings.offline);
  return record;
}

/** "Mon, Nov 30, 2026" from the runner's day name. */
export function dayName(/** @type {string} */ date) {
  const time = Date.parse(`${date}T00:00:00Z`);
  if (!Number.isFinite(time)) return date;
  return DAY.format(time);
}

/** "Nov 30", in New York, from a fill time. */
export function shortDay(/** @type {?string} */ at) {
  const time = Date.parse(at ?? '');
  if (!Number.isFinite(time)) return strings.missing;
  return SHORT_DAY.format(time);
}

/** Signed dollars; a flat zero carries no sign. */
export function money(/** @type {number} */ n) {
  if (n === 0) return usd(0);
  return pnl(n);
}

/** Green above zero, red below, plain at zero. */
export function tone(/** @type {number} */ n) {
  if (n > 0) return TONE_UP;
  if (n < 0) return TONE_DOWN;
  return TONE_FLAT;
}

/** What a play did on one day, in words: opened, sold part, closed and why. */
export function describe(/** @type {any} */ play) {
  const parts = [];
  if (play.opened) parts.push(fill(strings.openedFor, { cost: usd(play.cost_usd) }));
  if (play.closed) parts.push(fill(strings.closedBy, { reason: play.reason || strings.missing }));
  // The line's dollars are this day's share; the whole trade says why a red day can still be a win.
  if (play.closed && Number.isFinite(play.pnl_pct)) parts.push(fill(strings.wholeTrade, { pct: signedPct(play.pnl_pct) }));
  if (play.sold && !play.closed) parts.push(strings.soldPart);
  return parts.join(SEPARATOR);
}
