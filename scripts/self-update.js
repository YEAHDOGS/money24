// The supervisor's own updates, on a machine installed as a server (scripts/server.js install). It looks
// for a newer signed release every few minutes and builds it beside the running one, so it is ready to
// switch to in about a second. Then, by the machine's setting:
//   ask   (the default) the desk shows "Update ready" on every device, and it is installed when the owner
//         presses Update there (or runs: node scripts/server.js update)
//   auto  it is installed at once, with no one touching it
// Either way the switch is the same: the services stop, the new build takes the old one's place, and the
// supervisor exits with EXIT_RESTART for the launcher to start the new one, which watches the release's
// first minutes and rolls back on its own if it is not healthy (docs/SERVER.md).
// The desk asks through request files in .run/, written by the runner (engine/cmd/m24d/update.go) or by
// scripts/server.js; what this module knows is in the supervisor's state file, which the runner serves.
import { existsSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { RELEASE_FILE, confirm, newestRelease, notesFor, readRelease, rollback, stage, staged, swapIn } from './updater.js';

const RUN_DIR = dirname(RELEASE_FILE);
/** The supervisor's exit code after a switch or a rollback: the launcher starts it again at once. */
export const EXIT_RESTART = 75;
// Requests, each a file the supervisor looks for every second and removes once it has seen it.
const INSTALL_FILE = join(RUN_DIR, 'update.now'); // check now, and install what is found
const CHECK_FILE = join(RUN_DIR, 'update.check'); // check now; install only when the setting is auto
const ROLLBACK_FILE = join(RUN_DIR, 'rollback.now'); // go back to the release before
const MODE_FILE = join(RUN_DIR, 'update.mode'); // holds "ask" or "auto": change the setting
export const REQUEST_FILES = [ROLLBACK_FILE, INSTALL_FILE, CHECK_FILE, MODE_FILE];
const SETTINGS_FILE = join(RUN_DIR, 'update-settings.json'); // the setting, kept across restarts and releases
const MODE_ASK = 'ask';
const MODE_AUTO = 'auto';
const ENV_MODE = 'M24_UPDATE_MODE'; // the setting until the desk changes it: ask or auto
const ENV_MINUTES = 'M24_UPDATE_MINUTES'; // how often to check; 0 or off checks only when asked
const MINUTES_DEFAULT = 5;
const UPDATES_OFF = ['0', 'off', 'no', 'false'];
const PHASE_IDLE = 'idle'; // nothing newer than what runs
const PHASE_BUILDING = 'building'; // a newer release is being built beside the running one
const PHASE_READY = 'ready'; // built: one press installs it
const PHASE_INSTALLING = 'installing'; // the services are stopping for the switch
const PHASE_FAILED = 'failed'; // it did not build; the running release stays
const REQUEST_POLL_MS = 1000;
const FIRST_CHECK_MS = 20 * 1000; // after a start: find what was waiting before the restart
const BUILD_RETRY_MS = 60 * 60 * 1000; // a release that did not build is tried again after this long
// A new release must keep newsd and m24d answering, with no restart, for this long (three health
// checks), or it is rolled back.
const PROBATION_MS = 3 * 60 * 1000 + 5000;
const PROBATION_CRASHES = 2; // exits of newsd or m24d on probation that roll the release back at once
const MS_PER_MINUTE = 60 * 1000;

/**
 * What the supervisor lends this module.
 * @typedef {{ name: string, exe?: string, child: unknown, restarts: number, health: { ok: boolean } | null }} Watched
 * @typedef {{ env: NodeJS.ProcessEnv, say: (text: string) => void, log: (text: string) => void,
 *   stopServices: () => Promise<void>, finish: (code: number) => void, stopping: () => boolean,
 *   services: () => Watched[], changed: () => void }} Host
 * @typedef {{ tag: string, commit: string, at: number, notes: string[] }} Offer
 */

/** @type {Host | null} set by start() on a server install; null anywhere else */
let host = null;
/** Set while a check, a build, a switch or a rollback runs, so two never overlap. */
let busy = false;
/** The running release was just switched to and has not yet passed its probation. */
let onProbation = false;
let mode = MODE_ASK;
let phase = PHASE_IDLE;
/** @type {Offer | null} the newer signed release found, being built or ready */
let offer = null;
let error = '';
let checkedAt = 0;
let everyMs = 0;
/** @type {Map<string, number>} releases that did not build, and when they were tried */
const failedBuilds = new Map();

/** Moves to a phase and tells the desk. */
function enter(/** @type {string} */ next, /** @type {string} */ why = '') {
  phase = next;
  error = why;
  host?.changed();
}

/** The setting: what the desk last chose, else the environment's, else ask. */
function readMode(/** @type {NodeJS.ProcessEnv} */ env) {
  try {
    const saved = JSON.parse(readFileSync(SETTINGS_FILE, 'utf8')).mode;
    if (saved === MODE_ASK || saved === MODE_AUTO) return saved;
  } catch {
    // Never chosen on this machine.
  }
  return (env[ENV_MODE] ?? '').toLowerCase() === MODE_AUTO ? MODE_AUTO : MODE_ASK;
}

function setMode(/** @type {string} */ asked) {
  if (asked !== MODE_ASK && asked !== MODE_AUTO) return;
  mode = asked;
  writeFileSync(SETTINGS_FILE, JSON.stringify({ mode }));
  host?.say(`Updates: ${mode === MODE_AUTO ? 'installed automatically from now on' : 'offered in the desk, installed when the owner says so'}.`);
  host?.changed();
  if (mode === MODE_AUTO && phase === PHASE_READY) update({ install: true, asked: false });
}

/**
 * What the desk shows about updates, or null on a machine that is not a server install.
 * Times are epoch milliseconds.
 */
export function updateState() {
  const release = host ? readRelease() : null;
  if (!release) return null;
  return {
    managed: true, mode, phase, error, checked_at: checkedAt, check_every_ms: everyMs,
    current: { tag: release.tag, at: release.at, on_probation: Boolean(release.pending) },
    previous: release.previous?.tag ?? '',
    rolled_back: release.rolled_back ?? null,
    available: offer ? { tag: offer.tag, at: offer.at, notes: offer.notes } : null,
  };
}

/**
 * Checks for a newer signed release and builds it beside the running one while the services keep
 * running. With install (the owner asked, or the setting is auto) it then stops the services, switches
 * and exits for the launcher. A release that does not build leaves everything as it was.
 * @param {{ install: boolean, asked: boolean }} how asked: a person is waiting, so say what was found
 */
async function update({ install, asked }) {
  if (!host || busy || host.stopping()) return;
  busy = true;
  try {
    const found = await newestRelease(host.say);
    checkedAt = Date.now();
    // Offline with a build ready: the owner's press still installs it.
    const release = found.release ?? (found.error && phase === PHASE_READY ? staged() : null);
    if (found.error) host.say(`Update check: ${found.error}`);
    if (!release) {
      if (!found.error) offer = null;
      if (!found.error && asked) host.say(`Update check: ${readRelease()?.tag} is the newest signed release`);
      if (!found.error || phase !== PHASE_READY) enter(PHASE_IDLE, found.error ?? '');
      return;
    }
    if (!asked && Date.now() - (failedBuilds.get(release.tag) ?? 0) < BUILD_RETRY_MS) return;
    if (staged()?.tag !== release.tag) {
      offer = { ...release, notes: await notesFor(release) };
      enter(PHASE_BUILDING);
      host.say(`Update: ${release.tag} is signed by the pinned release key. Building it beside the running release...`);
      const built = await stage(release, (text) => host?.log(`update ${release.tag}: ${text}`));
      if (!built.ok) {
        failedBuilds.set(release.tag, Date.now());
        enter(PHASE_FAILED, built.reason ?? 'the build failed');
        host.say(`Update: ${release.tag} did not build, so the running release stays. ${built.reason}`);
        return;
      }
    }
    offer ??= { ...release, notes: await notesFor(release) };
    if (!install && mode !== MODE_AUTO) {
      if (phase !== PHASE_READY) host.say(`Update: ${release.tag} is built and ready. It installs when the owner presses Update in the desk (or: node scripts/server.js update).`);
      enter(PHASE_READY);
      return;
    }
    enter(PHASE_INSTALLING);
    host.say(`Update: switching to ${release.tag}`);
    await host.stopServices();
    await swapIn(release);
    host.finish(EXIT_RESTART);
  } catch (err) {
    const why = err instanceof Error ? err.message : String(err);
    host.say(`Update failed: ${why}`);
    if (host.stopping()) host.finish(EXIT_RESTART); // the services were stopped: the launcher starts whatever is in place
    enter(PHASE_FAILED, why);
  } finally {
    busy = false;
  }
}

/** Goes back to the release before (a failed probation, or a request) and exits for the launcher. */
async function rollbackNow(/** @type {string} */ reason) {
  if (!host || busy || host.stopping()) return;
  busy = true;
  host.say(`Rolling back: ${reason}`);
  await host.stopServices();
  try {
    if (!(await rollback(reason))) host.say('There is no earlier release to go back to: starting this one again.');
  } catch (err) {
    host.say(`Rollback failed: ${err instanceof Error ? err.message : err}`);
  }
  host.finish(EXIT_RESTART);
}

/**
 * A service of ours exited. A release on probation that keeps crashing goes back at once, without
 * waiting out the probation.
 */
export function crashed(/** @type {Watched} */ svc, /** @type {string} */ how) {
  if (!onProbation || svc.exe || svc.restarts < PROBATION_CRASHES) return;
  rollbackNow(`${svc.name} crashed ${svc.restarts} times on the new release (${how})`);
}

/**
 * Acts on the request files, one a pass. A rollback comes first: it is the way out of a bad release.
 * While a build runs, a request waits for it, so pressing Update during one installs it once it is built.
 */
function takeRequests() {
  const taken = REQUEST_FILES.find((file) => existsSync(file));
  if (!taken || (busy && taken !== MODE_FILE)) return;
  const body = taken === MODE_FILE ? readFileSync(taken, 'utf8').trim().toLowerCase() : '';
  rmSync(taken, { force: true });
  if (taken === ROLLBACK_FILE) rollbackNow('asked for from the desk or with server.js rollback');
  else if (taken === INSTALL_FILE) update({ install: true, asked: true });
  else if (taken === CHECK_FILE) update({ install: false, asked: true });
  else setMode(body);
}

/** The probation of a release just switched to. The tunnel is left out: Cloudflare being slow is no fault of the release. */
function startProbation(/** @type {string} */ tag, /** @type {(ms: number) => string} */ span) {
  onProbation = true;
  setTimeout(() => {
    if (!host || host.stopping()) return;
    const sick = host.services().filter((s) => !s.exe && (!s.health?.ok || s.restarts > 0 || !s.child));
    if (sick.length) {
      rollbackNow(`${tag} was not healthy in its first ${span(PROBATION_MS)} (${sick.map((s) => s.name).join(', ')})`);
      return;
    }
    confirm();
    onProbation = false;
    host.say(`Release ${tag} passed its probation and stays.`);
    host.changed();
  }, PROBATION_MS);
}

/**
 * On a server install: the update timer, the requests, and the probation of a release just switched
 * to. Anywhere else it does nothing. Checks on the timer wait out a probation, so a release is proven
 * before the next one replaces it.
 * @param {Host} lent
 * @param {(ms: number) => string} span "45s", "5m": how the supervisor writes a length of time
 */
export function startUpdates(lent, span) {
  const state = readRelease();
  if (!state) return;
  host = lent;
  mode = readMode(host.env);
  const minutes = host.env[ENV_MINUTES] ?? String(MINUTES_DEFAULT);
  everyMs = UPDATES_OFF.includes(minutes.toLowerCase()) ? 0 : Number(minutes) * MS_PER_MINUTE;
  const cadence = everyMs ? `Checking for signed releases every ${span(everyMs)}` : 'Checking for signed releases only when asked';
  host.say(`Release ${state.tag}${state.pending ? ', on probation' : ''}. ${cadence}; ${mode === MODE_AUTO ? 'they install automatically' : 'they install when the owner presses Update in the desk'}.`);
  const timed = () => { if (!onProbation) update({ install: false, asked: false }); };
  if (everyMs > 0) {
    setTimeout(timed, FIRST_CHECK_MS);
    setInterval(timed, everyMs);
  }
  setInterval(takeRequests, REQUEST_POLL_MS);
  if (state.pending) startProbation(state.tag, span);
}
