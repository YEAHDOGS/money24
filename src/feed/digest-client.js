// The daily news summaries the runner writes (engine/digest): each finished New York day in three
// lengths. From the runner the page's other data comes from, or the demo's recording (digests.json).
import { DEFAULT_RUNNER, STORE_RUNNER, demoFirst, loadDemo, stored } from '../lib/demo.js';

const DAY_PATH = '/api/news/digest';
const RANGE_PATH = '/api/news/digests';
const DEMO_FILE = 'digests.json';
const HTTP_NOT_FOUND = 404;

/** @typedef {{ day: string, at: string, app: string, model?: string, stories: number, short: string, medium: string, long: string, top: string[] }} Digest */

const base = () => stored(STORE_RUNNER, DEFAULT_RUNNER).replace(/\/+$/, '');

/** The demo's recording, read once. @type {Promise<Record<string, Digest>> | null} */
let demo = null;
const demoDays = () => (demo ??= loadDemo(DEMO_FILE).then((d) => d.days ?? {}).catch(() => ({})));

/** One day's summary, or null when it has not been written. @returns {Promise<Digest | null>} */
export async function readDigest(/** @type {string} */ day, /** @type {AbortSignal} */ signal) {
  if (demoFirst()) return (await demoDays())[day] ?? null;
  const res = await fetch(`${base()}${DAY_PATH}?${new URLSearchParams({ day })}`, { signal });
  if (res.status === HTTP_NOT_FOUND) return null;
  if (!res.ok) throw new Error(String(res.status));
  return res.json();
}

/** The short summary of each written day in a span, by day. @returns {Promise<Record<string, string>>} */
export async function readDigests(/** @type {string} */ from, /** @type {string} */ to, /** @type {AbortSignal} */ signal) {
  if (demoFirst()) {
    const days = await demoDays();
    return Object.fromEntries(Object.entries(days).filter(([day]) => day >= from && day <= to).map(([day, d]) => [day, d.short]));
  }
  const res = await fetch(`${base()}${RANGE_PATH}?${new URLSearchParams({ from, to })}`, { signal });
  if (!res.ok) return {};
  return (await res.json()).days ?? {};
}
