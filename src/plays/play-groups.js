// The plays list in groups, each under what its plays belong to: the news story that set them off,
// the strategy of the desk that found them, or the owner's own label for plays made by hand.
import catalog from '../strats/strategies.json';
import strings from './strings.json';
import { fill } from './play-format.js';
import { stored } from '../lib/demo.js';

const G = strings.groups;
export const KIND_NEWS = 'news';
export const KIND_STRATEGY = 'strategy';
export const KIND_OWN = 'own';
const EVIDENCE_NEWS = 'news';
const STATUS_ACTIVE = 'armed';
const STORE_FOLDED = 'm24.plays.folded';
const FOLDED_KEEP = 60; // folded groups remembered: a story's group stops mattering once its plays are gone

/**
 * @typedef {{ key: string, kind: string, title: string, note: string }} GroupHead
 * @typedef {GroupHead & { items: import('./plays-client.svelte.js').Item[], count: string, active: string }} Group
 */

/**
 * What one play belongs to: its story when a desk opened it from the news, else its desk's strategy,
 * else the owner's own category.
 * @returns {GroupHead}
 */
function headOf(/** @type {any} */ play) {
  const desk = play.found_by;
  if (!desk) {
    return { key: `${KIND_OWN}:${play.category ?? ''}`, kind: KIND_OWN, title: play.category || G.ownTitle, note: G.ownNote };
  }
  const headline = play.evidence?.find((/** @type {any} */ e) => e.kind === EVIDENCE_NEWS)?.label;
  if (headline) {
    return { key: `${KIND_NEWS}:${play.story_id || headline}`, kind: KIND_NEWS, title: headline, note: G.desks[desk] ?? play.category ?? '' };
  }
  // A desk named by one strategy card is that strategy; a desk with several keeps its own label.
  const cards = catalog.filter((/** @type {any} */ c) => c.plays?.found_by?.includes(desk));
  const card = cards.length === 1 ? cards[0] : null;
  return { key: `${KIND_STRATEGY}:${card?.id ?? desk}`, kind: KIND_STRATEGY, title: card?.name ?? play.category ?? desk,
    note: [card?.tagline, G.desks[desk]].filter(Boolean).join(' ') };
}

/**
 * The list's plays in groups, in the order the list already has: a group sits where its newest play is.
 * @param {import('./plays-client.svelte.js').Item[]} items
 * @returns {Group[]}
 */
export function groupPlays(items) {
  /** @type {Map<string, Group>} */
  const groups = new Map();
  for (const item of items) {
    const head = headOf(item.play);
    const group = groups.get(head.key) ?? { ...head, items: [], count: '', active: '' };
    group.items.push(item);
    groups.set(head.key, group);
  }
  for (const group of groups.values()) {
    const live = group.items.filter((x) => x.play.status === STATUS_ACTIVE).length;
    group.count = group.items.length === 1 ? G.countOne : fill(G.count, { n: group.items.length });
    group.active = live ? fill(G.active, { n: live }) : '';
  }
  return [...groups.values()];
}

/** The groups the reader folded, from this browser's storage. @returns {string[]} */
export function foldedGroups() {
  try {
    const keys = JSON.parse(stored(STORE_FOLDED, '[]'));
    return Array.isArray(keys) ? keys : [];
  } catch {
    return [];
  }
}

/** Folds or unfolds one group and remembers it. @returns {string[]} the folded groups now */
export function toggleFolded(/** @type {string[]} */ folded, /** @type {string} */ key) {
  const next = folded.includes(key) ? folded.filter((k) => k !== key) : [...folded, key].slice(-FOLDED_KEEP);
  try {
    localStorage.setItem(STORE_FOLDED, JSON.stringify(next));
  } catch {
    // Storage can be missing or full: the fold still holds for this visit.
  }
  return next;
}
