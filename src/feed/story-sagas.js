// The stories board by subject and by market. The news service names each story's saga (every story
// on one company or one event) and its stock market; this folds a saga into one row under its
// loudest story, and picks the story each market leads with, so one subject cannot fill the screen.
import strings from './stories.json';

const S = strings.sagas;
const TAG_PREFIX = 'tag:';

/** @typedef {import('./stories-client.svelte.js').Story} Story */
/** @typedef {{ key: string, head: Story, more: Story[], label: string }} SagaRow */

/**
 * One row a saga, in the order the stories arrive: a saga sits where its first story is.
 * @param {Story[]} stories
 * @returns {SagaRow[]}
 */
export function sagaRows(stories) {
  /** @type {Map<string, SagaRow>} */
  const rows = new Map();
  for (const story of stories) {
    const key = story.saga || `story:${story.id}`;
    const row = rows.get(key);
    if (row) row.more.push(story);
    else rows.set(key, { key, head: story, more: [], label: '' });
  }
  for (const row of rows.values()) {
    if (!row.more.length) continue;
    const subject = row.key.startsWith(TAG_PREFIX) ? row.key.slice(TAG_PREFIX.length) : '';
    const outlets = row.more.reduce((n, s) => n + s.outlets, 0);
    row.label = (subject ? S.moreOn : S.more).replace('{n}', String(row.more.length)).replace('{subject}', subject).replace('{outlets}', String(outlets));
  }
  return [...rows.values()];
}

/**
 * The story each market leads with: its loudest whose saga no earlier market already shows.
 * @param {Story[]} stories loudest first
 * @param {{ id: string, name: string, stories: number }[]} markets
 * @returns {{ id: string, name: string, stories: number, story: Story | undefined }[]}
 */
export function marketLeads(stories, markets) {
  const taken = new Set();
  return markets.map((market) => {
    const story = stories.find((s) => s.market === market.id && !taken.has(s.saga || s.id));
    if (story) taken.add(story.saga || story.id);
    return { ...market, story };
  });
}
