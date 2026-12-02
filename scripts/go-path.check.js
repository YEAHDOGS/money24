// Finding Go when the service's PATH lacks it. Run: node --test scripts/go-path.check.js (named .check, not
// .test, so vitest does not pick up this node:test file).
import assert from 'node:assert/strict';
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { delimiter, join } from 'node:path';
import { after, test } from 'node:test';
import { envWithGo, goCommand, pathWithGo } from './updater.js';

const GO = process.platform === 'win32' ? 'go.exe' : 'go';
const root = mkdtempSync(join(tmpdir(), 'm24-go-'));
after(() => rmSync(root, { recursive: true, force: true }));

/** A folder holding a fake go, as a tools install would. */
function goHome(/** @type {string} */ name) {
  const home = join(root, name);
  mkdirSync(join(home, 'bin'), { recursive: true });
  writeFileSync(join(home, 'bin', GO), '');
  return home;
}

const empty = join(root, 'empty');
mkdirSync(empty);
const tools = goHome('tools-go');
const system = goHome('system-go');

test('plain go when PATH already has it', () => {
  const path = [empty, join(system, 'bin')].join(delimiter);
  assert.equal(goCommand(path, [tools]), GO);
  assert.equal(pathWithGo(path, [tools]), path);
});

test('the first install found when PATH lacks it', () => {
  assert.equal(goCommand(empty, [join(root, 'missing'), tools, system]), join(tools, 'bin', GO));
  assert.equal(pathWithGo(empty, [tools]), [join(tools, 'bin'), empty].join(delimiter));
});

test('an empty PATH still finds the install', () => {
  assert.equal(goCommand('', [tools]), join(tools, 'bin', GO));
  assert.equal(pathWithGo('', [tools]), join(tools, 'bin'));
});

test('null and PATH unchanged when Go is nowhere', () => {
  assert.equal(goCommand(empty, [join(root, 'missing')]), null);
  assert.equal(pathWithGo(empty, [join(root, 'missing')]), empty);
});

test('envWithGo keeps one PATH key and adds the extra', () => {
  const env = envWithGo({ CGO_ENABLED: '0' });
  assert.equal(env.CGO_ENABLED, '0');
  assert.equal(Object.keys(env).filter((name) => name.toUpperCase() === 'PATH').length, 1);
});
