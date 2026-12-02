// The Plays page's profit and loss: the paper record by New York day (GET /api/plays/daily), summed over
// the period the P&L figure is set to. The runner does the money math; this only groups its days.
import strings from './pnl.json';
import { loadDemo } from '../lib/demo.js';
import { fill, pnl, usd } from './play-format.js';

const API_PATH = '/api/plays/daily';
const DEMO_FILE = 'daily.json';
const TONE_UP = 'text-ok';
const TONE_DOWN = 'text-bad';
const TONE_FLAT = 'text-white';
const SEPARATOR = ' · ';
const MARKET_ZONE = 'America/New_York';
const MS_PER_DAY = 86400000;
const MONTH_LENGTH = 7; // YYYY-MM
const YEAR_LENGTH = 4; // YYYY
const DAYS_PER_WEEK = 7;
const MONDAY = 1;
const CENTS_PER_DOLLAR = 100;
export const STORE_PERIOD = 'm24.plays.period';
export const STORE_ACCOUNT = 'm24.plays.account';
export const ACCOUNT_PAPER = 'paper';
export const ACCOUNT_REAL = 'real';
export const ACCOUNTS = [ACCOUNT_PAPER, ACCOUNT_REAL];
export const PERIOD_DAY = 'day';
export const PERIOD_WEEK = 'week';
export const PERIOD_MONTH = 'month';
export const PERIOD_YEAR = 'year';
export const PERIOD_TOTAL = 'total';
/** The order a press on the P&L figure walks through. */
export const PERIODS = [PERIOD_DAY, PERIOD_WEEK, PERIOD_MONTH, PERIOD_YEAR, PERIOD_TOTAL];
// The runner names each day as a New York date (YYYY-MM-DD); UTC keeps that date as written.
const DAY = new Intl.DateTimeFormat(undefined, { weekday: 'short', month: 'short', day: 'numeric', year: 'numeric', timeZone: 'UTC' });
// A fill's day is read in New York, the zone the runner's days are in.
const SHORT_DAY = new Intl.DateTimeFormat(undefined, { month: 'short', day: 'numeric', timeZone: MARKET_ZONE });
// en-CA writes a date as YYYY-MM-DD, the way the runner names its days.
const NEW_YORK_DATE = new Intl.DateTimeFormat('en-CA', { timeZone: MARKET_ZONE, year: 'numeric', month: '2-digit', day: '2-digit' });

/**
 * @typedef {{ id: string, title: string, opened_at?: string, cost_usd: number, opened: boolean, closed: boolean,
 *   sold: boolean, pnl_usd: number, trade_usd: number, reason?: string }} DailyPlay
 * @typedef {{ date: string, opened: number, closed: number, wins: number, losses: number, realized_usd: number,
 *   running_usd: number, plays: DailyPlay[] }} DailyDay
 * @typedef {{ realized_usd: number, open_cost_usd: number, closed: number, wins: number, losses: number,
 *   open: DailyPlay[], days: DailyDay[] }} Daily
 */

/** The paper record by day from the runner at base. @returns {Promise<Daily>} */
export async function readDaily(/** @type {string} */ base, /** @type {AbortSignal} */ signal) {
  const response = await fetch(base.replace(/\/+$/, '') + API_PATH, { signal });
  if (!response.ok) throw new Error(String(response.status));
  return checked(await response.json());
}

/** The record the demo was recorded with; null when that demo has none. @returns {Promise<Daily | null>} */
export async function demoDaily() {
  try {
    return checked(await loadDemo(DEMO_FILE));
  } catch {
    return null;
  }
}

function checked(/** @type {any} */ record) {
  if (!Array.isArray(record?.days) || !Array.isArray(record?.open)) throw new Error(strings.offline);
  return record;
}

/** The first New York day (YYYY-MM-DD) a period covers at the time now; '' for the whole record. */
export function periodStart(/** @type {string} */ period, /** @type {number} */ now) {
  const today = NEW_YORK_DATE.format(now);
  if (period === PERIOD_DAY) return today;
  if (period === PERIOD_MONTH) return `${today.slice(0, MONTH_LENGTH)}-01`;
  if (period === PERIOD_YEAR) return `${today.slice(0, YEAR_LENGTH)}-01-01`;
  if (period !== PERIOD_WEEK) return '';
  // The week starts on Monday, like the trading week.
  const noon = Date.parse(`${today}T12:00:00Z`);
  const sinceMonday = (new Date(noon).getUTCDay() - MONDAY + DAYS_PER_WEEK) % DAYS_PER_WEEK;
  return new Date(noon - sinceMonday * MS_PER_DAY).toISOString().slice(0, today.length);
}

/**
 * What the record realized over one period: the dollars, and the plays opened, closed, won and lost in it.
 * @param {Daily} record  @param {string} period  @param {number} now
 */
export function periodTotals(record, period, now) {
  const from = periodStart(period, now);
  const totals = { realized_usd: 0, opened: 0, closed: 0, wins: 0, losses: 0, days: 0 };
  // Day names sort as text, so a plain comparison finds the days in the period.
  for (const day of record.days) {
    if (day.date < from) continue;
    totals.realized_usd += day.realized_usd;
    totals.opened += day.opened;
    totals.closed += day.closed;
    totals.wins += day.wins;
    totals.losses += day.losses;
    totals.days += 1;
  }
  totals.realized_usd = Math.round(totals.realized_usd * CENTS_PER_DOLLAR) / CENTS_PER_DOLLAR;
  return totals;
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
export function describe(/** @type {DailyPlay} */ play) {
  const parts = [];
  if (play.opened) parts.push(fill(strings.openedFor, { cost: usd(play.cost_usd) }));
  if (play.closed) parts.push(fill(strings.closedBy, { reason: play.reason || strings.missing }));
  // The line's dollars are this day's share; the whole trade says why a red day can still be a win.
  if (play.closed && Number.isFinite(play.trade_usd)) parts.push(fill(strings.wholeTrade, { usd: money(play.trade_usd) }));
  if (play.sold && !play.closed) parts.push(strings.soldPart);
  return parts.join(SEPARATOR);
}
