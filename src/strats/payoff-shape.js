// A structure's payoff at expiry, drawn: what it makes per share at every price a $100 stock could end
// at, with its options priced a week out at a 30% yearly swing. Pure arithmetic over option-math.js, so the
// explorer and the card art only draw.
import { TRADING_DAYS, legCost, legValue } from './option-math.js';

export const SPOT = 100;
const VOL = 0.3;
const DAYS = 5;
export const LOW = 70;
export const HIGH = 130;
const STEP = 0.5;
const PAD = 8; // room above and below the line, in chart units
const DECIMALS = 1;

/**
 * @param {import('./option-math.js').Leg[]} legs
 * @param {number} width  @param {number} height
 */
export function payoffShape(legs, width, height) {
  const years = DAYS / TRADING_DAYS;
  const cost = legs.reduce((sum, leg) => sum + legCost(leg, SPOT, VOL, years), 0);
  /** What the structure makes per share when the stock ends at price. */
  const pnlAt = (/** @type {number} */ price) => legs.reduce((sum, leg) => sum + legValue(leg, SPOT, price), 0) - cost;
  const prices = [];
  for (let p = LOW; p <= HIGH; p += STEP) prices.push(p);
  const values = prices.map(pnlAt);
  const top = Math.max(0, ...values);
  const bottom = Math.min(0, ...values);
  const span = top - bottom || 1;
  const x = (/** @type {number} */ price) => ((price - LOW) / (HIGH - LOW)) * width;
  const y = (/** @type {number} */ v) => PAD + (1 - (v - bottom) / span) * (height - PAD * 2);
  const at = (/** @type {number} */ px, /** @type {number} */ py) => `${px.toFixed(DECIMALS)},${py.toFixed(DECIMALS)}`;
  const line = prices.map((p, i) => at(x(p), y(values[i]))).join(' ');
  const zero = y(0);
  return {
    cost,
    pnlAt,
    x,
    y,
    zero,
    top,
    bottom,
    line,
    area: `${at(0, zero)} ${line} ${at(width, zero)}`,
  };
}
