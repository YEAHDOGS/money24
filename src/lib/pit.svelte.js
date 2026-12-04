// The Pit's watcher: asks the runner for the plays and turns every new play and every change of phase into an
// event, kept on this device (a log the header's bell shows, and an unread count). It also reads the runner's
// alerts: chains of linked instruments past their bar, at any hour. It runs on every page that wears the
// header, but only against a real runner: the demo has nothing that moves. No data leaves the device.
import { Poller } from '../home/poller.js';
import { DEFAULT_RUNNER, STORE_RUNNER, demoFirst, stored } from './demo.js';
import strings from './pit.json';

const STORE_LOG = 'm24.pit.log';
const STORE_SEEN = 'm24.pit.seen';
const STORE_READ = 'm24.pit.read';
const STORE_ALERT = 'm24.pit.alert';
const MAX_EVENTS = 100;
const POLL_MS = 5000;
const NEW_PLAY = 'new';
const PLAYS_PATH = '/api/plays';
const ALERTS_PATH = '/api/alerts';
const ALERT_MOVE = 'move';
const ALERT_IDEA = 'idea';
const IDEAS_PAGE = 'plays.html'; // the Plays page opens on the idea desk
const MARKET_PAGE = 'markets.html?s=';
const PLAY_PAGE = 'plays.html?play=';

function load(/** @type {string} */ key, /** @type {any} */ fallback) {
  try {
    return JSON.parse(localStorage.getItem(key) ?? 'null') ?? fallback;
  } catch {
    return fallback;
  }
}
function save(/** @type {string} */ key, /** @type {any} */ value) {
  try {
    localStorage.setItem(key, JSON.stringify(value));
  } catch {
    // Not remembered on this device.
  }
}

/**
 * A play that started or changed phase, or an alert the runner raised (text and href set, no phases).
 * @typedef {{ id: string, at: number, play: string, title: string, from: string, to: string, text?: string, href?: string }} PitEvent
 */

class Pit {
  /** @type {PitEvent[]} newest first */
  events = $state(load(STORE_LOG, []));
  #readAt = $state(Number(load(STORE_READ, 0)));
  /** Whether a runner answers: the demo and an offline desk both say no. */
  live = $state(false);
  /** The plays seen so far and the phase each was in, so only a change is news. @type {Record<string, string> | null} */
  #seen = load(STORE_SEEN, null);
  /** When the newest alert already shown was raised; null until the first look, which is a baseline. @type {number | null} */
  #alertAt = load(STORE_ALERT, null);
  #poller = new Poller(() => this.#poll(), () => POLL_MS);
  #started = false;

  get unread() {
    return this.events.filter((e) => e.at > this.#readAt).length;
  }

  start() {
    if (this.#started || demoFirst()) return;
    this.#started = true;
    this.#poller.start();
  }

  markRead() {
    this.#readAt = Date.now();
    save(STORE_READ, this.#readAt);
  }

  async #poll() {
    const base = stored(STORE_RUNNER, DEFAULT_RUNNER).replace(/\/+$/, '');
    try {
      const res = await fetch(base + PLAYS_PATH);
      if (!res.ok) throw new Error(String(res.status));
      this.#take(await res.json());
      this.live = true;
    } catch {
      this.live = false;
      return;
    }
    try {
      // An older runner has no alerts: the plays above still show.
      const res = await fetch(base + ALERTS_PATH);
      if (res.ok) this.#alerts(await res.json());
    } catch {
      // Next poll.
    }
  }

  /** Moves and ideas the runner raised since the last look. Plays it found are left to the plays themselves. */
  #alerts(/** @type {{ id: string, at: string, kind: string, title: string, body: string, symbol?: string }[]} */ items) {
    const since = this.#alertAt;
    const newest = items.reduce((at, a) => Math.max(at, Date.parse(a.at)), since ?? 0);
    this.#alertAt = newest;
    save(STORE_ALERT, newest);
    if (since === null) return;
    const fresh = items
      .filter((a) => (a.kind === ALERT_MOVE || a.kind === ALERT_IDEA) && Date.parse(a.at) > since)
      .map((a) => ({ id: a.id, at: Date.parse(a.at), play: '', title: a.title, from: '', to: '', text: a.body,
        href: a.kind === ALERT_IDEA ? IDEAS_PAGE : MARKET_PAGE + encodeURIComponent(a.symbol ?? '') }));
    this.#announce(fresh);
  }

  /** The first sight of the desk is a baseline, not news: only what happens after it is announced. */
  #take(/** @type {{ play: any }[]} */ items) {
    const first = this.#seen === null;
    const seen = this.#seen ?? {};
    const fresh = [];
    for (const { play } of items) {
      const before = seen[play.id];
      seen[play.id] = play.status;
      if (first || before === play.status) continue;
      fresh.push({ id: `${play.id}:${play.status}`, at: Date.now(), play: play.id, title: play.title, from: before ?? NEW_PLAY, to: play.status });
    }
    this.#seen = seen;
    save(STORE_SEEN, seen);
    this.#announce(fresh);
  }

  /** Files new events at the top of the log and raises a system notification for each. */
  #announce(/** @type {PitEvent[]} */ fresh) {
    if (!fresh.length) return;
    this.events = [...fresh, ...this.events].slice(0, MAX_EVENTS);
    save(STORE_LOG, this.events);
    fresh.forEach((e) => this.#notify(e));
  }

  /** A system notification, only when the page cannot be seen and the visitor asked for it. */
  #notify(/** @type {PitEvent} */ e) {
    if (!document.hidden || typeof Notification === 'undefined' || Notification.permission !== 'granted') return;
    new Notification(e.title, { body: describe(e), tag: e.id });
  }
}

/** Where an event leads: the alert's own page, or the play. */
export function linkOf(/** @type {PitEvent} */ e) {
  return e.href ?? PLAY_PAGE + encodeURIComponent(e.play);
}

/** An alert's own words, or "New play" and "Armed to Open" in the Pit's. */
export function describe(/** @type {PitEvent} */ e) {
  if (e.text) return e.text;
  const name = (/** @type {string} */ phase) => /** @type {Record<string, string>} */ (strings.phases)[phase] ?? phase;
  if (e.from === NEW_PLAY) return `${strings.new}: ${name(e.to)}`;
  return strings.moved.replace('{from}', name(e.from)).replace('{to}', name(e.to));
}

export const pit = new Pit();
