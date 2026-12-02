// How the strategy page moves. By default every animation plays once, over ONCE_MS, when a card opens,
// then holds still; "Keep moving" brings back the loops (the sweeping payoff, the turning rings, the
// drifting foil, the storyboard paging itself). The choice is kept on this device.

const STORE_KEY = 'm24.strats.loop';
const ON = '1';
const OFF = '0';

/** One fluid pass, in milliseconds. */
export const ONCE_MS = 2000;

/** Whether the visitor's system asks for less motion: then nothing plays at all. */
export const REDUCED_MOTION = typeof matchMedia === 'function' && matchMedia('(prefers-reduced-motion: reduce)').matches;

function stored() {
  try {
    return localStorage.getItem(STORE_KEY) === ON;
  } catch {
    return false;
  }
}

/** The page's motion setting. `loop` false: play once, then still. */
export const motion = $state({ loop: stored() });

/** Turns the loops on or off and remembers it. */
export function setLoop(/** @type {boolean} */ on) {
  motion.loop = on;
  try {
    localStorage.setItem(STORE_KEY, on ? ON : OFF);
  } catch {
    // Private windows may refuse storage; the setting still holds for this visit.
  }
}

/** Ease in and out along a half cosine: starts and ends at rest. */
export const easeInOut = (/** @type {number} */ t) => (1 - Math.cos(Math.PI * t)) / 2;
