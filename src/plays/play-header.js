// The words at the top of a play: a line under each of its four figures (when the money goes in, when
// it is back and settled, what the stock has to do for the gain, where the stop sits) and where the play
// stands now. Every number is the engine's (report.plan, report.levels); this only says it.
import strings from './strings.json';
import { fill, price, pnl, isExitLevel, isBearish, realized } from './play-format.js';
import { entryBlock } from './play-schedule.js';

const N = strings.plan.notes;
const H = strings.header;
const NO_TIME = strings.plan.noTime;
const MARKET_ZONE = 'America/New_York';
const WHEN = new Intl.DateTimeFormat(undefined, { timeZone: MARKET_ZONE, weekday: 'short', month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit', timeZoneName: 'short' });
const DATE = new Intl.DateTimeFormat(undefined, { timeZone: MARKET_ZONE, month: 'short', day: 'numeric' });
const LOCAL_DATE = new Intl.DateTimeFormat(undefined, { weekday: 'short', month: 'short', day: 'numeric' });
const MS_PER_DAY = 86400000;
const NEAR_DAYS = 2; // a window this short reads "today or tomorrow"; longer, "Dec 3 to Dec 8"
const KIND_FILLED = 'filled';
const LEVEL_STOP = 'stop';
const STATUS_DRAFT = 'draft';
const STATUS_CLOSED = 'closed';

/** "today", "tomorrow", or the date, on this device's calendar. */
function dayWord(/** @type {number} */ t, /** @type {number} */ now) {
  const day = new Date(t).toDateString();
  if (day === new Date(now).toDateString()) return N.today;
  if (day === new Date(now + MS_PER_DAY).toDateString()) return N.tomorrow;
  return LOCAL_DATE.format(t);
}

/** When the money goes in: when it went, or the days the entry order can fill on. */
function inNote(/** @type {any} */ plan, /** @type {number} */ now) {
  const start = Date.parse(plan.entry_at);
  const until = Date.parse(plan.entry_until);
  if (!(start > 0)) return '';
  if (plan.entry_kind === KIND_FILLED) return fill(N.inFilled, { when: dayWord(start, now) });
  if (until > 0 && until < now) return fill(N.inLapsed, { when: dayWord(until, now) });
  const from = Math.max(start, now);
  const a = dayWord(from, now);
  if (!(until > from)) return a;
  const b = dayWord(until, now);
  if (a === b) return a;
  return fill(until - from <= NEAR_DAYS * MS_PER_DAY ? N.inEither : N.inBetween, { a, b });
}

/** "$150.00 – $141.36": two stock prices, the nearer first; one when they round the same. */
function span(/** @type {number} */ a, /** @type {number} */ b, /** @type {boolean} */ rising) {
  const [near, far] = rising ? [Math.min(a, b), Math.max(a, b)] : [Math.max(a, b), Math.min(a, b)];
  if (!(far > 0) || price(near) === price(far)) return `$${price(near || far)}`;
  return fill(N.range, { a: `$${price(near)}`, b: `$${price(far)}` });
}

/**
 * The line under each figure: in, back, gain, loss. Empty where the engine has nothing to say.
 * @param {import('./plays-client.svelte.js').Item} item
 * @param {number} now
 * @returns {{ in: string, back: string, gain: string, loss: string }}
 */
export function figureNotes(item, now) {
  const { play, report } = item;
  const plan = report.plan;
  const sym = play.contract.symbol;
  const bearish = isBearish(play);
  const exitAt = Date.parse(plan.exit_by || report.payoff?.exit_at);
  const by = exitAt > 0 ? WHEN.format(exitAt) : NO_TIME;
  const levels = report.levels ?? [];

  const exits = levels.filter((l) => isExitLevel(l) && l.spot_by_exit > 0);
  const top = exits.reduce((best, l) => (!best || (bearish ? l.spot_by_exit < best.spot_by_exit : l.spot_by_exit > best.spot_by_exit) ? l : best), null);
  const stop = levels.find((l) => l.name === LEVEL_STOP);
  const settle = Date.parse(plan.settle_at);

  return {
    in: inNote(plan, now),
    back: settle > 0 ? fill(N.backSettled, { when: WHEN.format(settle) }) : N.backNow,
    gain: top ? fill(bearish ? N.gainDown : N.gainUp, { sym, spot: `$${price(top.spot_by_exit)}`, when: by }) : '',
    loss: stop?.spot_now > 0
      ? fill(bearish ? N.lossUp : N.lossDown, { sym, range: span(stop.spot_now, stop.spot_by_exit, bearish), date: exitAt > 0 ? DATE.format(exitAt) : NO_TIME })
      : '',
  };
}

/**
 * Where the play stands now, in a few words, with its tone: playing, waiting for the entry, a draft, closed.
 * @param {import('./plays-client.svelte.js').Item} item
 * @param {number} now
 * @returns {{ text: string, tone: 'live' | 'wait' | 'idle' | 'done' }}
 */
export function playStatus(item, now) {
  const { play, report } = item;
  if (play.status === STATUS_CLOSED) return { text: fill(H.closed, { pnl: pnl(realized(play)) }), tone: 'done' };
  if (play.status === STATUS_DRAFT) {
    const opens = Date.parse(play.expected_entry_at);
    if (entryBlock(play, now) && opens > now) return { text: fill(H.draftLater, { when: WHEN.format(opens) }), tone: 'idle' };
    return { text: H.draft, tone: 'idle' };
  }
  if (report.plan?.entry_kind === KIND_FILLED) return { text: H.playing, tone: 'live' };
  if (play.entry_order?.lapsed) return { text: H.lapsed, tone: 'done' };
  return { text: fill(H.waiting, { price: `$${price(report.plan?.entry_price ?? play.entry)}` }), tone: 'wait' };
}
