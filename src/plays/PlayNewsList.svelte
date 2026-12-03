<script>
  /**
   * The news about a play's stock: the latest headlines tagged with its symbol, newest first, each with
   * its source and age. A headline that lands while the play is open slides in at the top (play-news.svelte.js).
   */
  import { onMount, untrack } from 'svelte';
  import { fly } from 'svelte/transition';
  import { cubicOut } from 'svelte/easing';
  import strings from './strings.json';
  import { PlayNews, postedAt } from './play-news.svelte.js';
  import { age, fill } from './play-format.js';
  import Radio from '@lucide/svelte/icons/radio';

  /** @type {{ symbol: string, now: number }} */
  let { symbol, now } = $props();

  const T = strings.news;
  const ARRIVE_PX = -8;
  const ARRIVE_MS = 260;

  const news = untrack(() => new PlayNews(symbol));

  onMount(() => {
    news.start();
    return () => news.stop();
  });
</script>

{#if news.live}
  <p class="flex items-center gap-1.5 text-[0.68rem] text-muted"><Radio class="size-3 text-ok" aria-hidden="true" />{T.live}</p>
{/if}
{#if news.items.length}
  <ul class="mt-1 grid divide-y divide-line">
    {#each news.items as post (post.id)}
      <li class="py-1.5" in:fly={{ y: post.fresh ? ARRIVE_PX : 0, duration: post.fresh ? ARRIVE_MS : 0, easing: cubicOut }}>
        <a href={post.url} target="_blank" rel="noopener noreferrer"
          class="spring block text-sm leading-snug text-white hover:text-neon-red focus-visible:text-neon-red focus-visible:outline-none">{post.title}</a>
        <span class="mt-0.5 block font-mono text-[0.65rem] tabular-nums text-muted">
          {#if post.fresh}<span class="mr-1 font-bold text-ok uppercase">{T.new}</span>{/if}{post.source} · {age(postedAt(post), now)} {T.ago}
        </span>
      </li>
    {/each}
  </ul>
{:else}
  <p class="mt-1 text-xs leading-snug text-muted" role="status">
    {news.offline ? T.offline : news.loading ? T.loading : fill(T.none, { symbol })}
  </p>
{/if}
