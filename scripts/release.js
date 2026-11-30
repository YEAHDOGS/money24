// Makes a Money 24 release: a git tag on master, signed with the owner's SSH release key, which every
// server checks before it installs anything (scripts/updater.js, docs/SERVER.md).
//   npm run release              sign and push a release tag for master as it is on GitHub
//   npm run release -- --setup   make the release key (once, on the owner's PC) and write deploy/release-signers
//   npm run release -- --key     show the release key's fingerprint, to compare with a server's
//   npm run release -- --auto on    from now on every push that moves master on GitHub is released by itself
//   npm run release -- --auto off   back to releasing only on command (--auto alone says which it is)
// The private key never leaves this PC: not to GitHub, not to CI. Losing it means making a new one and
// pinning it again on each server by hand, which is the point. Automatic releases keep to that: they are a
// git hook on this PC (reference-transaction, outside the repo), which signs here, after the push.
// A release reaches no server by itself any more than a push does: each server builds it and offers it in
// the desk, and installs it when the owner presses Update, unless that server is set to install on its own.
import { spawn, spawnSync } from 'node:child_process';
import { chmodSync, existsSync, mkdirSync, mkdtempSync, openSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { homedir, tmpdir } from 'node:os';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const ROOT = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const KEY = process.env.M24_RELEASE_KEY || join(homedir(), '.ssh', 'money24_release');
const SIGNERS = join(ROOT, 'deploy', 'release-signers');
const SIGNERS_PATH_IN_REPO = 'deploy/release-signers';
const PRINCIPAL = 'money24-release';
const BRANCH = 'master';
const REMOTE = 'origin';
const PREFIX = 'release-';
const FLAG = { setup: '--setup', key: '--key', auto: '--auto', hook: '--hook', sign: '--sign-pushed' };
const AUTO = { on: 'on', off: 'off' };
// Automatic releases: git runs this hook after every change to a ref. When a push has moved the remote's
// master, it starts this script with --hook, which starts the signing on its own and returns at once,
// so git is never held up and never fails because of it.
const HOOK_NAME = 'reference-transaction';
const HOOK_MARK = '# money24-auto-release';
const HOOK_STATE = 'committed'; // the hook's first argument once the ref change is final
const TRACKING_REF = `refs/remotes/${REMOTE}/${BRANCH}`;
const ENV_RELEASING = 'M24_RELEASING'; // set while a release is being made, so its own fetch does not start another
const HOOK_MODE = 0o755;
const LOG_DIR = join(ROOT, '.run', 'logs');
const AUTO_LOG = join(LOG_DIR, 'release.log');
const SH_QUOTE_IN_QUOTES = `'\\''`; // how a single quote is written inside single quotes in sh
const GIT_ENV_PREFIX = 'GIT_'; // what git sets for a hook (GIT_DIR and the like), which would mislead the release's own git
const GOOD_SIGNATURE = /^Good "git" signature for \S+ with /m;
const PAD = 2;

function fail(/** @type {string} */ message) {
  console.error(`\n${message}\n`);
  process.exit(1);
}

/** Runs a command; its trimmed output, or a failure with what it printed. */
function sh(/** @type {string} */ command, /** @type {string[]} */ args, quiet = false) {
  const done = spawnSync(command, args, { cwd: ROOT, encoding: 'utf8', windowsHide: true });
  const out = `${done.stdout ?? ''}${done.stderr ?? ''}`.trim();
  if (done.status !== 0 && !quiet) fail(`${command} ${args.join(' ')} failed:\n${out || done.error?.message}`);
  return done.status === 0 ? out : '';
}

/** The allowed-signers line for the release key: who signs, for git only, with which key. */
function signerLine() {
  const pub = readFileSync(`${KEY}.pub`, 'utf8').trim().split(/\s+/).slice(0, 2).join(' ');
  return `${PRINCIPAL} namespaces="git" ${pub}`;
}

function setup() {
  if (!existsSync(KEY)) {
    mkdirSync(dirname(KEY), { recursive: true });
    sh('ssh-keygen', ['-q', '-t', 'ed25519', '-N', '', '-C', PRINCIPAL, '-f', KEY]);
    console.log(`Made the release key ${KEY}. Keep it on this PC; back it up somewhere offline if you like.`);
  }
  writeFileSync(SIGNERS, `${signerLine()}\n`);
  console.log(`Wrote ${SIGNERS_PATH_IN_REPO}. Commit and push it; a server pins it the first time it installs.`);
  console.log(sh('ssh-keygen', ['-l', '-f', `${KEY}.pub`]));
}

/**
 * Signs and pushes a release tag. By hand it releases this checkout's master, which must be clean and the
 * same as GitHub's. pushed: it releases whatever master is on GitHub right now, from any checkout (what the
 * hook does after a push), and says nothing when that is already released.
 */
function release(pushed = false) {
  if (!existsSync(KEY)) fail(`No release key at ${KEY}. Make it once: npm run release -- ${FLAG.setup}`);
  process.env[ENV_RELEASING] = '1';
  if (!pushed && sh('git', ['rev-parse', '--abbrev-ref', 'HEAD']) !== BRANCH) fail(`Releases are made from ${BRANCH}: check it out first.`);
  if (!pushed && sh('git', ['status', '--porcelain', '--untracked-files=no'])) fail('There are uncommitted changes. A release is what is on GitHub: commit and push first.');
  sh('git', ['fetch', '--quiet', REMOTE, BRANCH]);
  const head = sh('git', ['rev-parse', pushed ? `${REMOTE}/${BRANCH}` : 'HEAD']);
  if (head !== sh('git', ['rev-parse', `${REMOTE}/${BRANCH}`])) fail(`This ${BRANCH} is not the one on GitHub. Push or pull until they match, then release.`);
  const signers = sh('git', ['show', `${head}:${SIGNERS_PATH_IN_REPO}`], true);
  if (!signers.includes(signerLine().split(' ').at(-1) ?? '')) fail(`${SIGNERS_PATH_IN_REPO} on ${BRANCH} does not hold this release key. Run --setup, commit and push it.`);
  const already = sh('git', ['tag', '--points-at', head, '--list', `${PREFIX}*`]);
  if (already && pushed) return;
  if (already) fail(`${BRANCH} is already released as ${already.split(/\r?\n/)[0]}.`);
  const now = new Date();
  const two = (/** @type {number} */ n) => String(n).padStart(PAD, '0');
  const tag = `${PREFIX}${now.getUTCFullYear()}.${two(now.getUTCMonth() + 1)}.${two(now.getUTCDate())}-${two(now.getUTCHours())}${two(now.getUTCMinutes())}`;
  const subject = sh('git', ['log', '-1', '--format=%s', head]);
  sh('git', ['-c', 'gpg.format=ssh', '-c', `user.signingkey=${KEY}`, 'tag', '-s', tag, '-m', `Money 24 ${tag}\n\n${subject}`, head]);
  // Checked here the way a server checks it, before anything is pushed.
  const dir = mkdtempSync(join(tmpdir(), 'm24-release-'));
  writeFileSync(join(dir, 'signers'), `${signerLine()}\n`);
  const check = spawnSync('git', ['-c', `gpg.ssh.allowedSignersFile=${join(dir, 'signers')}`, 'verify-tag', '--raw', tag], { cwd: ROOT, encoding: 'utf8' });
  rmSync(dir, { recursive: true, force: true });
  if (check.status !== 0 || !GOOD_SIGNATURE.test(`${check.stdout}${check.stderr}`)) {
    sh('git', ['tag', '-d', tag], true);
    fail(`The new tag did not verify, so it was deleted:\n${check.stdout}${check.stderr}`);
  }
  sh('git', ['push', '--quiet', REMOTE, `refs/tags/${tag}`]);
  console.log(`${pushed ? `${now.toISOString()} ` : ''}Released ${tag} (${head.slice(0, 7)}: ${subject}).\nEach server builds it within a few minutes and offers it in the desk: press Update there (or run: node scripts/server.js update).`);
}

/** Where git looks for hooks in this repository (shared by every worktree of it). */
function hookFile() {
  return join(resolve(ROOT, sh('git', ['rev-parse', '--git-path', 'hooks'])), HOOK_NAME);
}

/** A path as one word of a /bin/sh command line. */
function shWord(/** @type {string} */ path) {
  return `'${path.replace(/\\/g, '/').replace(/'/g, SH_QUOTE_IN_QUOTES)}'`;
}

/** --auto [on|off]: adds or removes the hook, or says whether it is there. Another tool's hook is left alone. */
function auto(/** @type {string | undefined} */ want) {
  const file = hookFile();
  const ours = existsSync(file) && readFileSync(file, 'utf8').includes(HOOK_MARK);
  if (want !== AUTO.on && want !== AUTO.off) {
    console.log(ours ? `Automatic releases are on: every push that moves ${BRANCH} on GitHub is signed and released from this PC.\nLog: ${AUTO_LOG}`
      : `Automatic releases are off: a release is made only by npm run release. Turn them on with: npm run release -- ${FLAG.auto} ${AUTO.on}`);
    return;
  }
  if (existsSync(file) && !ours) fail(`${file} is another tool's hook, so it was left alone. Automatic releases need that hook.`);
  if (want === AUTO.off) {
    rmSync(file, { force: true });
    console.log('Automatic releases are off. A release is made only by: npm run release');
    return;
  }
  if (!existsSync(KEY)) fail(`No release key at ${KEY}. Make it once: npm run release -- ${FLAG.setup}`);
  mkdirSync(dirname(file), { recursive: true });
  // This file lives in .git, outside the repo's tracked files, so this PC's paths stay on this PC.
  writeFileSync(file, [
    '#!/bin/sh',
    `${HOOK_MARK}: written by scripts/release.js ${FLAG.auto} ${AUTO.on}; remove it with ${FLAG.auto} ${AUTO.off}`,
    `[ "$1" = ${HOOK_STATE} ] || exit 0`,
    `[ -z "$${ENV_RELEASING}" ] || exit 0`,
    `grep -q ' ${TRACKING_REF}$' || exit 0`,
    `${shWord(process.execPath)} ${shWord(join(ROOT, 'scripts', 'release.js'))} ${FLAG.hook}`,
    'exit 0', ''].join('\n'));
  chmodSync(file, HOOK_MODE);
  console.log(`Automatic releases are on: every push that moves ${BRANCH} on GitHub is signed and released from this PC, within seconds.\nLog: ${AUTO_LOG}\nTurn them off with: npm run release -- ${FLAG.auto} ${AUTO.off}`);
}

/**
 * --hook: what the git hook runs. Starts the signing as a process of its own, free of the hook's git
 * environment, with its output in the log, and returns at once.
 */
function fromHook() {
  mkdirSync(LOG_DIR, { recursive: true });
  const log = openSync(AUTO_LOG, 'a');
  const env = Object.fromEntries(Object.entries(process.env).filter(([name]) => !name.startsWith(GIT_ENV_PREFIX)));
  spawn(process.execPath, [fileURLToPath(import.meta.url), FLAG.sign], { cwd: ROOT, env: { ...env, [ENV_RELEASING]: '1' }, detached: true, stdio: ['ignore', log, log], windowsHide: true }).unref();
}

if (process.argv.includes(FLAG.setup)) setup();
else if (process.argv.includes(FLAG.auto)) auto(process.argv[process.argv.indexOf(FLAG.auto) + 1]);
else if (process.argv.includes(FLAG.hook)) fromHook();
else if (process.argv.includes(FLAG.sign)) release(true);
else if (process.argv.includes(FLAG.key)) console.log(existsSync(KEY) ? sh('ssh-keygen', ['-l', '-f', `${KEY}.pub`]) : `No release key at ${KEY}.`);
else release();
