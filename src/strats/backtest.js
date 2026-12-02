// The Strategies page's backtests: each card's rules run over a year of daily closes. Options are priced
// with Black-Scholes (option-math.js) at the stock's own trailing volatility, the higher of the last month's
// and the last three months', and held a week to expiry;
// stock rules buy and sell at the close. Pure functions over candles, so BacktestPanel.svelte only draws.
import { TRADING_DAYS, settle } from './option-math.js';

const VOL_LOOKBACK = 20; // trading days of returns behind each option price
// A calm month alone prices options far cheaper than any market does; the last three months set a floor.
const VOL_FLOOR_LOOKBACK = 60;
const HOLD_DAYS = 5; // a week, open to expiry
const TREND_AVERAGE = 50; // days in the trend rider's moving average
const TREND_LOOKBACK = 21; // a month of trading days
const RSI_PERIOD = 14;
export const RSI_BUY = 30;
const RSI_SELL = 50;
const RSI_MAX_DAYS = 10;
export const KIND_TREND = 'trend';
export const KIND_RSI = 'rsi';

/** Each option structure the cards test, as legs whose strikes are multiples of the entry price. */
const STRUCTURES = {
  straddle: [{ right: 'call', side: 1, strike: 1 }, { right: 'put', side: 1, strike: 1 }],
  strangle: [{ right: 'call', side: 1, strike: 1.03 }, { right: 'put', side: 1, strike: 0.97 }],
  iron_condor: [
    { right: 'call', side: -1, strike: 1.03 }, { right: 'call', side: 1, strike: 1.06 },
    { right: 'put', side: -1, strike: 0.97 }, { right: 'put', side: 1, strike: 0.94 },
  ],
  covered_call: [{ right: 'stock', side: 1, strike: 1 }, { right: 'call', side: -1, strike: 1.02 }],
  cash_secured_put: [{ right: 'put', side: -1, strike: 0.97 }],
  bull_call: [{ right: 'call', side: 1, strike: 1 }, { right: 'call', side: -1, strike: 1.03 }],
  protective_put: [{ right: 'stock', side: 1, strike: 1 }, { right: 'put', side: 1, strike: 0.95 }],
  long_call: [{ right: 'call', side: 1, strike: 1.02 }],
};

/** @typedef {{ at: number, ret: number }} Trade  at: Unix seconds the trade opened; ret: its return on the money at risk */
/** @typedef {{ trades: Trade[], options: boolean, hold: number, from: number, to: number }} Result */

/** True when a card's backtest prices options. */
export const isOptions = (/** @type {string} */ kind) => kind in STRUCTURES;

/** The yearly volatility of the last n closes up to index i (fewer at the start of the data). */
function trailingVol(/** @type {number[]} */ closes, /** @type {number} */ i, /** @type {number} */ n) {
  const rets = [];
  for (let k = Math.max(1, i - n + 1); k <= i; k++) rets.push(Math.log(closes[k] / closes[k - 1]));
  const mean = rets.reduce((a, b) => a + b, 0) / rets.length;
  const variance = rets.reduce((a, r) => a + (r - mean) ** 2, 0) / (rets.length - 1);
  return Math.sqrt(variance * TRADING_DAYS);
}

/** An option structure opened every week and held to expiry. */
function optionTrades(/** @type {any[]} */ legs, /** @type {{ t: number, c: number }[]} */ candles) {
  const closes = candles.map((c) => c.c);
  /** @type {Trade[]} */
  const trades = [];
  for (let i = VOL_LOOKBACK; i + HOLD_DAYS < closes.length; i += HOLD_DAYS) {
    const { pnl, risk } = settle(legs, closes[i], closes[i + HOLD_DAYS], Math.max(trailingVol(closes, i, VOL_LOOKBACK), trailingVol(closes, i, VOL_FLOOR_LOOKBACK)), HOLD_DAYS / TRADING_DAYS);
    if (risk > 0 && Number.isFinite(risk)) trades.push({ at: candles[i].t, ret: pnl / risk });
  }
  return trades;
}

/** Wilder's RSI for every close (NaN until there are enough). */
export function rsiSeries(/** @type {number[]} */ closes) {
  const out = closes.map(() => NaN);
  let gain = 0;
  let loss = 0;
  for (let i = 1; i < closes.length; i++) {
    const change = closes[i] - closes[i - 1];
    const up = Math.max(change, 0);
    const down = Math.max(-change, 0);
    if (i <= RSI_PERIOD) {
      gain += up / RSI_PERIOD;
      loss += down / RSI_PERIOD;
    } else {
      gain = (gain * (RSI_PERIOD - 1) + up) / RSI_PERIOD;
      loss = (loss * (RSI_PERIOD - 1) + down) / RSI_PERIOD;
    }
    if (i >= RSI_PERIOD) out[i] = loss === 0 ? 100 : 100 - 100 / (1 + gain / loss);
  }
  return out;
}

/** Whether the trend rider is in at index i: above the 50-day average and up over the last month. */
export function trendOn(/** @type {number[]} */ closes, /** @type {number} */ i) {
  if (i < TREND_AVERAGE) return false;
  const average = closes.slice(i - TREND_AVERAGE + 1, i + 1).reduce((a, b) => a + b, 0) / TREND_AVERAGE;
  return closes[i] > average && closes[i] > closes[i - TREND_LOOKBACK];
}

/** The 50-day average at the last close, for the card's "right now". */
export function lastAverage(/** @type {number[]} */ closes) {
  const tail = closes.slice(-TREND_AVERAGE);
  return tail.reduce((a, b) => a + b, 0) / tail.length;
}

/** A stock rule: in at the close the rule turns on, out at the close it turns off. */
function stockTrades(/** @type {string} */ kind, /** @type {{ t: number, c: number }[]} */ candles) {
  const closes = candles.map((c) => c.c);
  const rsi = kind === KIND_RSI ? rsiSeries(closes) : [];
  /** @type {Trade[]} */
  const trades = [];
  let entry = -1;
  for (let i = 1; i < closes.length; i++) {
    if (entry < 0) {
      const enter = kind === KIND_RSI ? rsi[i] < RSI_BUY : trendOn(closes, i);
      if (enter) entry = i;
      continue;
    }
    const exit = kind === KIND_RSI ? rsi[i] > RSI_SELL || i - entry >= RSI_MAX_DAYS : !trendOn(closes, i);
    if (!exit && i < closes.length - 1) continue;
    trades.push({ at: candles[entry].t, ret: closes[i] / closes[entry] - 1 });
    entry = -1;
  }
  return trades;
}

/**
 * Runs a card's backtest over daily candles. Null when the card has no backtest of its own.
 * @param {string} kind  @param {{ t: number, c: number }[]} candles
 * @returns {Result | null}
 */
export function runBacktest(kind, candles) {
  if (!kind || candles.length <= VOL_LOOKBACK + HOLD_DAYS) return null;
  const options = isOptions(kind);
  const trades = options ? optionTrades(STRUCTURES[kind], candles) : stockTrades(kind, candles);
  const first = candles[0].c;
  const last = candles[candles.length - 1].c;
  return { trades, options, hold: last / first - 1, from: candles[0].t, to: candles[candles.length - 1].t };
}

/** The numbers a backtest is read by. */
export function summarize(/** @type {Result} */ result) {
  const rets = result.trades.map((t) => t.ret);
  const n = rets.length;
  if (!n) return { n: 0, winRate: 0, avg: 0, total: 0, best: 0, worst: 0, curve: [] };
  let running = 0;
  const curve = rets.map((r) => (running += r));
  return {
    n,
    winRate: rets.filter((r) => r > 0).length / n,
    avg: running / n,
    total: running,
    best: Math.max(...rets),
    worst: Math.min(...rets),
    curve,
  };
}
