// The headlines about one play's stock or coin, from the news service (newsd): the latest tagged with
// its symbol, then each new one the moment it lands, over the service's live stream. The demo reads
// the recorded feed. Best effort: no news service, no headlines, and the play page says so.
import { DEMO_PARAM, demoFirst, loadDemo } from '../lib/demo.js';

const NEWS_API = (import.meta.env.VITE_NEWS_API || 'http://127.0.0.1:8024').replace(/\/+$/, '');
const EVENTS_PATH = '/api/events';
const STREAM_PATH = '/api/stream';
const DEMO_NEWS = 'news.json';
const LIMIT = 8; // as many as fit beside the chart without becoming a feed
const COIN_SUFFIX = /-USD$/; // BTC-USD is tagged BTC
const STATUS = { loading: 'loading', live: 'live', demo: 'demo', offline: 'offline' };

/** The demo, unless a hosted news service was built in: then only ?demo asks for it (as the feed decides). */
function newsDemo() {
  if (new URLSearchParams(location.search).has(DEMO_PARAM)) return true;
  return !import.meta.env.VITE_NEWS_API && demoFirst();
}

/** When a headline came out: its publish time, else when the service saw it. */
export function postedAt(/** @type {any} */ post) {
  return post.published_at || post.seen_at;
}

/** Newest first. */
function byPosted(/** @type {any} */ a, /** @type {any} */ b) {
  return Date.parse(postedAt(b)) - Date.parse(postedAt(a));
}

export class PlayNews {
  /** @type {any[]} newest first; a headline that arrived while open has fresh: true */
  items = $state([]);
  status = $state(STATUS.loading);

  /** @type {Set<string>} */
  #tags;
  /** @type {EventSource | null} */
  #stream = null;
  #stopped = false;

  /** @param {string} symbol the play's stock or coin */
  constructor(symbol) {
    this.#tags = new Set([symbol.toUpperCase(), symbol.toUpperCase().replace(COIN_SUFFIX, '')]);
  }

  get live() {
    return this.status === STATUS.live;
  }

  get loading() {
    return this.status === STATUS.loading;
  }

  get offline() {
    return this.status === STATUS.offline;
  }

  /** Whether a headline is about this play's symbol. */
  #about(/** @type {any} */ post) {
    return (post.tags ?? []).some((/** @type {string} */ t) => this.#tags.has(t.toUpperCase()));
  }

  async start() {
    this.#stopped = false;
    if (newsDemo()) {
      const snap = await loadDemo(DEMO_NEWS).catch(() => null);
      this.items = (snap?.events ?? []).filter((/** @type {any} */ p) => this.#about(p)).sort(byPosted).slice(0, LIMIT);
      this.status = snap ? STATUS.demo : STATUS.offline;
      return;
    }
    try {
      const lists = await Promise.all([...this.#tags].map(async (tag) => {
        const res = await fetch(`${NEWS_API}${EVENTS_PATH}?${new URLSearchParams({ tag, limit: String(LIMIT) })}`);
        if (!res.ok) throw new Error(`HTTP ${res.status}`);
        return res.json();
      }));
      const byId = new Map(lists.flat().map((/** @type {any} */ p) => [p.id, p]));
      this.items = [...byId.values()].sort(byPosted).slice(0, LIMIT);
      this.status = STATUS.live;
    } catch {
      this.status = STATUS.offline;
      return;
    }
    if (this.#stopped) return;
    const after = Math.max(0, ...this.items.map((p) => p.id));
    // The browser reconnects on its own and sends Last-Event-ID, so nothing is missed while asleep.
    this.#stream = new EventSource(`${NEWS_API}${STREAM_PATH}?after=${after}`);
    this.#stream.onmessage = (m) => {
      const post = JSON.parse(m.data);
      if (!this.#about(post) || this.items.some((p) => p.id === post.id)) return;
      this.items = [{ ...post, fresh: true }, ...this.items].slice(0, LIMIT);
    };
  }

  stop() {
    this.#stopped = true;
    this.#stream?.close();
    this.#stream = null;
  }
}
