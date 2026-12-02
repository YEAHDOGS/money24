// Option prices and payoffs, for the Strategies page's explorer and backtests. Black-Scholes with no rates
// or dividends: a teaching price, not a quote. Plain functions, no state.

const HALF = 0.5;
const SQRT_TWO = Math.SQRT2;
// Abramowitz and Stegun 7.1.26: erf to about 1e-7, plenty for a teaching price.
const ERF_P = 0.3275911;
const ERF_A = [0.254829592, -0.284496736, 1.421413741, -1.453152027, 1.061405429];
export const TRADING_DAYS = 252;
export const RIGHT_CALL = 'call';
export const RIGHT_PUT = 'put';
export const RIGHT_STOCK = 'stock';

/** @typedef {{ right: string, side: number, strike: number }} Leg  strike is a multiple of the spot at entry */

function erf(/** @type {number} */ x) {
  const sign = Math.sign(x);
  const t = 1 / (1 + ERF_P * Math.abs(x));
  const poly = ERF_A.reduceRight((acc, a) => acc * t + a, 0) * t;
  return sign * (1 - poly * Math.exp(-x * x));
}

/** The standard normal distribution's cumulative probability. */
const normal = (/** @type {number} */ x) => HALF * (1 + erf(x / SQRT_TWO));

/**
 * One option's price. vol is yearly (0.3 is 30%), years is the time to expiry.
 * At expiry, or with no volatility, it is worth exactly what it pays.
 */
export function optionPrice(/** @type {string} */ right, /** @type {number} */ spot, /** @type {number} */ strike, /** @type {number} */ vol, /** @type {number} */ years) {
  const intrinsic = right === RIGHT_CALL ? Math.max(spot - strike, 0) : Math.max(strike - spot, 0);
  if (years <= 0 || vol <= 0) return intrinsic;
  const spread = vol * Math.sqrt(years);
  const d1 = (Math.log(spot / strike) + (vol * vol * years) / 2) / spread;
  const d2 = d1 - spread;
  return right === RIGHT_CALL ? spot * normal(d1) - strike * normal(d2) : strike * normal(-d2) - spot * normal(-d1);
}

/** What one leg costs to open, per share: positive is paid, negative is collected. */
export function legCost(/** @type {Leg} */ leg, /** @type {number} */ spot, /** @type {number} */ vol, /** @type {number} */ years) {
  const price = leg.right === RIGHT_STOCK ? spot : optionPrice(leg.right, spot, spot * leg.strike, vol, years);
  return leg.side * price;
}

/** What one leg is worth at expiry, per share, signed by its side. */
export function legValue(/** @type {Leg} */ leg, /** @type {number} */ entrySpot, /** @type {number} */ endSpot) {
  return leg.side * optionPrice(leg.right === RIGHT_STOCK ? RIGHT_CALL : leg.right, endSpot, leg.right === RIGHT_STOCK ? 0 : entrySpot * leg.strike, 0, 0);
}

/**
 * A structure opened at entrySpot and held to expiry at endSpot: what it cost (net, per share), what it
 * made, and the money at risk the return is measured on.
 */
export function settle(/** @type {Leg[]} */ legs, /** @type {number} */ entrySpot, /** @type {number} */ endSpot, /** @type {number} */ vol, /** @type {number} */ years) {
  const cost = legs.reduce((sum, leg) => sum + legCost(leg, entrySpot, vol, years), 0);
  const value = legs.reduce((sum, leg) => sum + legValue(leg, entrySpot, endSpot), 0);
  return { cost, pnl: value - cost, risk: riskOf(legs, entrySpot, cost) };
}

/**
 * The most a structure can lose, per share: its debit when it pays to open (shares included); for a credit,
 * the widest gap between a short strike and the long one guarding it, less the credit.
 */
export function riskOf(/** @type {Leg[]} */ legs, /** @type {number} */ spot, /** @type {number} */ cost) {
  if (cost > 0) return cost;
  const gaps = [RIGHT_CALL, RIGHT_PUT].map((right) => {
    const shorts = legs.filter((l) => l.right === right && l.side < 0).map((l) => l.strike);
    const longs = legs.filter((l) => l.right === right && l.side > 0).map((l) => l.strike);
    if (!shorts.length) return 0;
    // A short put with nothing under it can lose its whole strike: the cash it is secured by.
    if (!longs.length) return right === RIGHT_PUT ? Math.max(...shorts) : Infinity;
    return Math.max(...shorts.map((s) => Math.min(...longs.map((l) => Math.abs(l - s)))));
  });
  return Math.max(...gaps) * spot + cost;
}
