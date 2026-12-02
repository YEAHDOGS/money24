// The account menu's plain logic: which tab it opens on, the account figures it shows and the details a
// support message needs. AccountMenu.svelte only draws.
import { DEMO_PARAM, DEFAULT_RUNNER, STORE_RUNNER, demoFirst, loadDemo, stored } from './demo.js';

export const TAB_ACCOUNT = 'account';
export const TAB_SETTINGS = 'settings';
export const TAB_HELP = 'help';
export const TABS = [TAB_ACCOUNT, TAB_SETTINGS, TAB_HELP];
const STORE_TAB = 'm24.account.tab';
const ACCOUNT_PATH = '/api/account';
const DEMO_HOME = 'home.json';
const TRAILING_SLASHES = /\/+$/;

/** The tab the menu opened on last time, else Settings. */
export function savedTab() {
  const saved = stored(STORE_TAB, TAB_SETTINGS);
  return TABS.includes(saved) ? saved : TAB_SETTINGS;
}

/** Keeps the tab for next time. Not persisted where storage is missing. */
export function saveTab(/** @type {string} */ tab) {
  try {
    localStorage.setItem(STORE_TAB, tab);
  } catch {
    // private mode, some WebViews
  }
}

/** The runner this page talks to: its address and the host to show. */
export function runner() {
  const base = stored(STORE_RUNNER, DEFAULT_RUNNER).replace(TRAILING_SLASHES, '');
  const url = new URL(base, location.href);
  return { base: url.href.replace(TRAILING_SLASHES, ''), host: url.host };
}

/**
 * The cash account (engine/signals/account.go): from the runner, or from the demo's recording.
 * Null when there is none to show.
 * @returns {Promise<{ equity_usd: number, buying_power_usd: number, realized_usd: number } | null>}
 */
export async function readAccount(/** @type {AbortSignal} */ signal) {
  if (demoFirst()) return (await loadDemo(DEMO_HOME).catch(() => null))?.account ?? null;
  const res = await fetch(runner().base + ACCOUNT_PATH, { signal });
  if (!res.ok) throw new Error(String(res.status));
  return res.json();
}

/** What to paste in a support message: the page, the release, the device and the time. No names, no keys. */
export function supportDetails(/** @type {string} */ release) {
  const page = location.pathname + (new URLSearchParams(location.search).has(DEMO_PARAM) ? `?${DEMO_PARAM}` : '');
  return [`Money 24 support`, `Page: ${page}`, `Release: ${release || 'unknown'}`, `Browser: ${navigator.userAgent}`, `Time: ${new Date().toISOString()}`].join('\n');
}
