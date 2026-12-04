// The idea desk as the Plays page reads it: the runner's last thinking pass, its ballot, its record
// and every idea on file. It only reads, drafts a play from an idea and dismisses one; the thinking
// happens in the runner (engine/plays/ideas.go). The demo has no AI apps, so it shows nothing.
import { demoFirst } from '../lib/demo.js';

const IDEAS_PATH = '/api/plays/ideas';
const POLL_MS = 15000;
const JSON_HEADERS = { 'Content-Type': 'application/json' };
const NOT_FOUND = 404;
export const IDEAS_STATUS = { connecting: 'connecting', live: 'live', offline: 'offline', demo: 'demo', older: 'older' };

export class IdeasClient {
  /** @type {any} the desk's last pass with its ideas; null until it is read */
  desk = $state.raw(null);
  status = $state(IDEAS_STATUS.connecting);
  /** The id of the idea a request is running for, and the last error a request came back with. */
  busy = $state('');
  error = $state('');

  #base;
  #secret;
  #timer = 0;

  /** @param {string} base runner URL  @param {string} secret webhook secret, empty on the local desk */
  constructor(base, secret) {
    this.#base = base.replace(/\/+$/, '');
    this.#secret = secret;
  }

  async observations(/** @type {string | undefined} */ thesis = undefined) {
    if (demoFirst()) throw new Error('Connect to a live desk to save observations.');
    const headers = new Headers(JSON_HEADERS);
    if (this.#secret) headers.set('Authorization', 'Bearer ' + this.#secret);
    const response = await fetch(this.#base + '/api/plays/opportunities', { headers, ...(thesis ? {method: 'POST', body: JSON.stringify({thesis})} : {}) });
    if (!response.ok) throw new Error('The desk could not load or save the notebook (' + response.status + ').');
    return response.json();
  }

  start() {
    if (demoFirst()) {
      this.status = IDEAS_STATUS.demo;
      return;
    }
    this.#read();
    this.#timer = setInterval(() => this.#read(), POLL_MS);
  }

  stop() {
    clearInterval(this.#timer);
  }

  async #read() {
    try {
      const res = await fetch(this.#base + IDEAS_PATH);
      if (res.status === NOT_FOUND) {
        this.status = IDEAS_STATUS.older;
        return;
      }
      if (!res.ok) throw new Error(String(res.status));
      this.desk = await res.json();
      this.status = IDEAS_STATUS.live;
    } catch {
      this.status = IDEAS_STATUS.offline;
    }
  }

  /** One change to one idea; the runner answers with what it made. Errors carry the runner's words. */
  async #post(/** @type {string} */ id, /** @type {string} */ action) {
    this.busy = id;
    this.error = '';
    /** @type {Record<string, string>} */
    const headers = { ...JSON_HEADERS };
    if (this.#secret) headers.Authorization = `Bearer ${this.#secret}`;
    try {
      const res = await fetch(`${this.#base}${IDEAS_PATH}/${encodeURIComponent(id)}/${action}`, { method: 'POST', headers, body: '{}' });
      const body = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(body.error ?? `HTTP ${res.status}`);
      await this.#read();
      return body;
    } catch (e) {
      this.error = e instanceof Error ? e.message : String(e);
      return null;
    } finally {
      this.busy = '';
    }
  }

  /** Drafts the option play for an idea and returns it, or null when the runner could not. */
  play(/** @type {string} */ id) {
    return this.#post(id, 'play');
  }

  dismiss(/** @type {string} */ id) {
    return this.#post(id, 'dismiss');
  }
}
