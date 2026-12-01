// Updates, as the desk sees them. On a machine installed as a server, the supervisor finds each newer
// signed release and builds it; the runner serves what it knows at /api/update. This watcher reads that
// on every page that wears the header, so every device says "Update ready", and it sends the owner's
// answer back: install, check now, go back, or install on their own from now on. It never chooses what
// is installed: the server only ever takes the newest release signed by the key it pinned.
import { Poller } from '../../home/poller.js';
import { DEFAULT_RUNNER, STORE_RUNNER, demoFirst, stored } from '../demo.js';
import strings from './update.json';

const UPDATE_PATH = '/api/update';
const POLL_MS = 60000;
const POLL_FAST_MS = 2000; // while a check, a build or an install is under way
const FAST_FOR_MS = 20000; // how long a press keeps the fast pace, waiting for the supervisor's answer
const INSTALL_GIVE_UP_MS = 5 * 60 * 1000; // a first build on a slow line, then the switch
const STORE_LATER = 'm24.update.later'; // session: the release this tab said Later to
const STORE_DONE = 'm24.update.done'; // session: the release this tab just installed, said once after the reload
const STORE_ROLLBACK = 'm24.update.rollback'; // device: the last rollback that was acknowledged
const STORE_NOTIFIED = 'm24.update.notified'; // device: the last release a system notification was raised for
const TAG_PREFIX = /^release-/;
const REFUSED = 403;
const ACTION = { install: 'install', check: 'check', rollback: 'rollback', ask: 'ask', auto: 'auto' };
const PHASE = { building: 'building', ready: 'ready', installing: 'installing', failed: 'failed' };

/** Reads and writes one small value in session or device storage, which can be missing or throw. */
function recall(/** @type {Storage | undefined} */ store, /** @type {string} */ key) {
  try {
    return store?.getItem(key) ?? '';
  } catch {
    return '';
  }
}
function keep(/** @type {Storage | undefined} */ store, /** @type {string} */ key, /** @type {string} */ value) {
  try {
    if (value) store?.setItem(key, value);
    else store?.removeItem(key);
  } catch {
    // Not remembered on this device.
  }
}
const session = () => (typeof sessionStorage === 'undefined' ? undefined : sessionStorage);
const device = () => (typeof localStorage === 'undefined' ? undefined : localStorage);

/** "release-2026.11.30-1210" as people read it: "2026.11.30-1210". */
export const releaseName = (/** @type {string} */ tag) => tag.replace(TAG_PREFIX, '');

/**
 * @typedef {{ managed: true, mode: 'ask' | 'auto', phase: string, error: string, checked_at: number, check_every_ms: number,
 *   current: { tag: string, at: number, on_probation: boolean }, previous: string,
 *   rolled_back: { tag: string, reason: string, at: number } | null,
 *   available: { tag: string, at: number, notes: string[] } | null }} UpdateInfo
 */

class Updates {
  /** @type {UpdateInfo | null} what the server says; null when it is not a server install or does not answer */
  info = $state(null);
  /**
   * An install (or a step back) this page asked for, until another release answers. rolledAt is the
   * server's last rollback as it stood then: the server's clock is compared only with itself.
   * @type {{ from: string, at: number, rolledAt: number, back: boolean } | null}
   */
  installing = $state(null);
  /** Why the last request was not carried out, in the desk's words; empty when there is nothing to say. */
  problem = $state('');
  /** A check this page asked for is still being answered. */
  checking = $state(false);
  /** The release this page was served by is no longer the one running. */
  stale = $state(false);
  later = $state(recall(session(), STORE_LATER));
  /** The release this tab installed a moment ago, to say so once. */
  done = $state(recall(session(), STORE_DONE));
  #rollbackSeen = $state(Number(recall(device(), STORE_ROLLBACK)) || 0);
  #loadedTag = '';
  #fastUntil = 0;
  #checkedBefore = 0;
  #poller = new Poller(() => this.#poll(), () => this.#pace());
  #started = false;

  /** The release waiting to be installed, when there is one and this tab has not put it off. */
  get offer() {
    const info = this.info;
    return info?.phase === PHASE.ready && info.available && info.available.tag !== this.later ? info.available : null;
  }

  /** Whether a release is ready at all (put off or not): the account button wears a mark for it. */
  get ready() {
    return this.info?.phase === PHASE.ready && Boolean(this.info.available);
  }

  /** A rollback nobody on this device has acknowledged. */
  get rolledBack() {
    const back = this.info?.rolled_back;
    return back && back.at > this.#rollbackSeen ? back : null;
  }

  start() {
    if (this.#started || demoFirst()) return;
    this.#started = true;
    keep(session(), STORE_DONE, '');
    this.#poller.start();
  }

  /** Installs the newest signed release now. The page reloads once the new one answers. */
  install() {
    return this.#switch(ACTION.install);
  }

  /** Goes back to the release before. */
  rollback() {
    return this.#switch(ACTION.rollback);
  }

  async #switch(/** @type {string} */ action) {
    const info = this.info;
    if (!info || this.installing || !(await this.#ask(action))) return;
    this.installing = { from: info.current.tag, at: Date.now(), rolledAt: info.rolled_back?.at ?? 0, back: action === ACTION.rollback };
    this.#hurry();
  }

  async check() {
    if (this.checking || !(await this.#ask(ACTION.check))) return;
    this.checking = true;
    this.#checkedBefore = this.info?.checked_at ?? 0;
    this.#hurry();
  }

  async setAuto(/** @type {boolean} */ on) {
    if (!this.info || !(await this.#ask(on ? ACTION.auto : ACTION.ask))) return;
    this.info.mode = on ? ACTION.auto : ACTION.ask;
    this.#hurry();
  }

  putOff() {
    this.later = this.info?.available?.tag ?? '';
    keep(session(), STORE_LATER, this.later);
  }

  /** OK on one of the notices: 'problem', 'done' or 'rolledBack'. */
  acknowledge(/** @type {string} */ notice) {
    if (notice === 'problem') this.problem = '';
    if (notice === 'done') this.done = '';
    if (notice !== 'rolledBack' || !this.rolledBack) return;
    this.#rollbackSeen = this.rolledBack.at;
    keep(device(), STORE_ROLLBACK, String(this.#rollbackSeen));
  }

  /** Sends one request to the runner. False, with the reason in problem, when it was not taken. */
  async #ask(/** @type {string} */ action) {
    this.problem = '';
    try {
      const res = await fetch(this.#url(), { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ action }) });
      if (res.ok) return true;
      this.problem = res.status === REFUSED ? strings.problem.refused : (await res.text()).trim() || strings.problem.offline;
    } catch {
      this.problem = strings.problem.offline;
    }
    return false;
  }

  #url() {
    return stored(STORE_RUNNER, DEFAULT_RUNNER).replace(/\/+$/, '') + UPDATE_PATH;
  }

  /** Asks again at once, and quickly for a while: the supervisor answers a request within seconds. */
  #hurry() {
    this.#fastUntil = Date.now() + FAST_FOR_MS;
    this.#poller.stop();
    this.#poller.start();
  }

  #pace() {
    const busy = this.installing || this.info?.phase === PHASE.building || this.info?.phase === PHASE.installing;
    return busy || Date.now() < this.#fastUntil ? POLL_FAST_MS : POLL_MS;
  }

  async #poll() {
    try {
      const res = await fetch(this.#url(), { cache: 'no-store' });
      if (!res.ok) throw new Error(String(res.status));
      this.#take(await res.json());
    } catch {
      // The runner is restarting for the install, or is away: keep what was known and ask again.
      if (this.installing && Date.now() - this.installing.at > INSTALL_GIVE_UP_MS) this.#stop(strings.problem.slow);
    }
  }

  #stop(/** @type {string} */ why) {
    this.installing = null;
    this.problem = why;
  }

  #take(/** @type {UpdateInfo | { managed: false }} */ answer) {
    const info = answer.managed ? answer : null;
    this.info = info;
    if (!info) return;
    const tag = info.current.tag;
    this.#loadedTag ||= tag;
    if (this.checking && (info.checked_at !== this.#checkedBefore || Date.now() > this.#fastUntil)) this.checking = false;
    if (this.installing) this.#follow(info);
    else if (tag !== this.#loadedTag) this.stale = true;
    this.#notify(info);
  }

  /** An install this page asked for: reload on the new release, or say why it did not arrive. */
  #follow(/** @type {UpdateInfo} */ info) {
    const asked = this.installing;
    if (!asked) return;
    if (info.current.tag !== asked.from) {
      keep(session(), STORE_DONE, info.current.tag);
      keep(session(), STORE_LATER, '');
      // A step back the owner asked for is no news to them.
      if (asked.back) keep(device(), STORE_ROLLBACK, String(info.rolled_back?.at ?? 0));
      location.reload();
      return;
    }
    if (info.rolled_back && info.rolled_back.at !== asked.rolledAt) this.installing = null; // the rollback notice says the rest
    else if (info.phase === PHASE.failed) this.#stop(info.error || strings.problem.failed);
  }

  /** A system notification for a release this device has not been told about, only while the page is out of sight. */
  #notify(/** @type {UpdateInfo} */ info) {
    const tag = info.phase === PHASE.ready ? info.available?.tag ?? '' : '';
    if (!tag || tag === recall(device(), STORE_NOTIFIED)) return;
    if (!document.hidden || typeof Notification === 'undefined' || Notification.permission !== 'granted') return;
    keep(device(), STORE_NOTIFIED, tag);
    new Notification(strings.menu.notify, { body: strings.ready.text.replace('{tag}', releaseName(tag)), tag });
  }
}

export const updates = new Updates();
