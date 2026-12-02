// The shape of a play's paper P&L over time, from its replay (engine/plays/record.go): one point per
// candle, banked plus open dollars marked at that candle. Pure arithmetic, so PaperChart.svelte only draws.

const WIDTH = 600;
const HEIGHT = 140;
const PAD = 10; // room above the highest and below the lowest dollar, in chart units
const DECIMALS = 1;
const MS_PER_SECOND = 1000;

/**
 * @param {{ from: number, points: { t: number, pnl_usd: number }[], events: { t: number, kind: string, pnl_usd: number }[] }} curve
 * @returns {{ width: number, height: number, line: string, area: string, zero: number, high: number, low: number,
 *   events: { kind: string, x: number, y: number }[], from: number, to: number }}
 */
export function paperShape(curve) {
  // The trade starts flat at its entry; the first candle only comes after it.
  const series = [{ t: curve.from, pnl_usd: 0 }, ...curve.points];
  const values = series.map((p) => p.pnl_usd);
  const high = Math.max(0, ...values);
  const low = Math.min(0, ...values);
  const span = high - low || 1;
  const first = series[0].t;
  const end = series[series.length - 1];
  const range = end.t - first || 1;
  const x = (/** @type {number} */ t) => ((t - first) / range) * WIDTH;
  const y = (/** @type {number} */ v) => PAD + (1 - (v - low) / span) * (HEIGHT - PAD * 2);
  const at = (/** @type {number} */ px, /** @type {number} */ py) => `${px.toFixed(DECIMALS)},${py.toFixed(DECIMALS)}`;
  const line = series.map((p) => at(x(p.t), y(p.pnl_usd))).join(' ');
  const zero = y(0);
  // The value at an event's moment: the last point at or before it.
  const valueAt = (/** @type {number} */ t) => series.reduce((v, p) => (p.t <= t ? p.pnl_usd : v), 0);
  return {
    width: WIDTH,
    height: HEIGHT,
    line,
    area: `${at(0, zero)} ${line} ${at(x(end.t), zero)}`,
    zero,
    high,
    low,
    events: curve.events.map((e) => ({ kind: e.kind, x: x(e.t), y: y(valueAt(e.t)) })),
    from: first * MS_PER_SECOND,
    to: end.t * MS_PER_SECOND,
  };
}
