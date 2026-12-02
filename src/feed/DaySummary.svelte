<script>
  /**
   * A finished day's news in a few lines, at the top of the calendar's day view: about 20, 100 or 500
   * words, picked with the three buttons (the choice is kept), the day's biggest stories, and which AI
   * wrote it from how many stories. A day still going, or not written yet, says so in one line.
   */
  import strings from './archive.json';
  import { readDigest } from './digest-client.js';

  /** @type {{ day: string, today: string }} today: the New York day now, which has no summary yet */
  let { day, today } = $props();

  const T = strings.summary;
  const LENGTHS = ['short', 'medium', 'long'];
  const STORE_LENGTH = 'm24.calendar.summaryLength';

  /** @type {import('./digest-client.js').Digest | null} */
  let digest = $state.raw(null);
  let state = $state('loading');
  let length = $state(LENGTHS.includes(localStorage.getItem(STORE_LENGTH) ?? '') ? localStorage.getItem(STORE_LENGTH) : LENGTHS[0]);

  function pick(/** @type {string} */ next) {
    length = next;
    try {
      localStorage.setItem(STORE_LENGTH, next);
    } catch {
      // not kept on this device
    }
  }

  $effect(() => {
    const wanted = day;
    if (wanted >= today) {
      [digest, state] = [null, 'today'];
      return;
    }
    const request = new AbortController();
    [digest, state] = [null, 'loading'];
    readDigest(wanted, request.signal)
      .then((d) => { [digest, state] = [d, d ? 'ready' : 'missing']; })
      .catch(() => { if (!request.signal.aborted) state = 'failed'; });
    return () => request.abort();
  });
</script>

<section class="border-b border-line px-4 py-2.5 lg:px-6" aria-label={T.label}>
  <div class="flex flex-wrap items-center gap-2">
    <h3 class="text-[0.62rem] font-bold tracking-[0.18em] text-muted uppercase">{T.label}</h3>
    {#if digest}
      <div class="ml-auto grid grid-cols-3 gap-px overflow-hidden rounded-sm border border-line bg-line" role="radiogroup" aria-label={T.lengthLabel}>
        {#each LENGTHS as l (l)}
          <button type="button" role="radio" aria-checked={length === l} onclick={() => pick(l)}
            class="spring px-2 py-0.5 font-mono text-[0.66rem] font-bold tabular-nums focus-visible:outline focus-visible:outline-neon-red {length === l ? 'bg-neon-red text-app' : 'bg-app text-white/60 hover:text-white'}">{T.lengths[l]}</button>
        {/each}
      </div>
    {/if}
  </div>
  {#if digest}
    <div class="list-scroll mt-1.5 max-h-56 overflow-y-auto overscroll-contain short:max-h-28">
      {#key length}
        <p class="summary-in text-sm leading-relaxed text-white/90 tv:text-lg">{digest[length]}</p>
      {/key}
      {#if digest.top?.length}
        <ol class="mt-2 flex flex-wrap gap-1">
          {#each digest.top as t, i (i)}<li class="rounded-sm border border-line px-1.5 py-px text-[0.68rem] text-white/75">{t}</li>{/each}
        </ol>
      {/if}
    </div>
    <p class="mt-1.5 text-[0.66rem] text-muted">{T.by.replace('{app}', digest.model ? `${digest.app} (${digest.model})` : digest.app).replace('{n}', String(digest.stories))}</p>
  {:else}
    <p class="mt-1 text-xs text-muted" role="status">{T[state]}</p>
  {/if}
</section>

<style>
  .summary-in {
    animation: summary-in 220ms cubic-bezier(0.22, 1, 0.36, 1) both;
  }
  @keyframes summary-in {
    from {
      opacity: 0;
      transform: translateY(4px);
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .summary-in {
      animation: none;
    }
  }
</style>
