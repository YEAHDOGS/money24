<script>
  /**
   * The update notice: a card that rises in the corner of every page when the server has a newer release
   * built and waiting, with what it brings and one button to install it. The same card then says the
   * install is under way, that it is done, or why it did not happen. It floats, so nothing under it moves,
   * and it never takes the focus. The watcher is ./update.svelte.js; the words are in update.json.
   */
  import strings from './update.json';
  import { updates, releaseName } from './update.svelte.js';
  import Download from '@lucide/svelte/icons/download';
  import LoaderCircle from '@lucide/svelte/icons/loader-circle';
  import CircleCheck from '@lucide/svelte/icons/circle-check';
  import RefreshCw from '@lucide/svelte/icons/refresh-cw';
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert';

  const NOTES_SHOWN = 3;
  const DONE_HIDES_AFTER_MS = 12000;
  const TONE = { ready: 'text-neon-red', installing: 'text-warn', done: 'text-ok', stale: 'text-paper', rolledBack: 'text-bad', problem: 'text-bad' };
  const ICON = { ready: Download, installing: LoaderCircle, done: CircleCheck, stale: RefreshCw, rolledBack: TriangleAlert, problem: TriangleAlert };

  $effect(() => {
    updates.start();
  });

  /** What the card says now; the first that applies. Empty: no card. */
  const view = $derived(
    updates.installing ? 'installing'
    : updates.problem ? 'problem'
    : updates.done ? 'done'
    : updates.rolledBack ? 'rolledBack'
    : updates.stale ? 'stale'
    : updates.offer ? 'ready'
    : '',
  );
  const Icon = $derived(ICON[view]);
  const current = $derived(releaseName(updates.info?.current.tag ?? ''));
  const notes = $derived(updates.offer?.notes ?? []);
  const text = $derived.by(() => {
    if (view === 'ready') return strings.ready.text.replace('{tag}', releaseName(updates.offer?.tag ?? ''));
    if (view === 'done') return strings.done.text.replace('{tag}', releaseName(updates.done));
    if (view === 'stale') return strings.stale.text.replace('{tag}', current);
    if (view === 'rolledBack') return strings.rolledBack.text.replace('{tag}', releaseName(updates.rolledBack?.tag ?? '')).replace('{current}', current);
    if (view === 'problem') return updates.problem;
    return strings[view]?.text ?? '';
  });

  // "Updated" has nothing to decide: it leaves by itself.
  $effect(() => {
    if (view !== 'done') return;
    const timer = setTimeout(() => updates.acknowledge('done'), DONE_HIDES_AFTER_MS);
    return () => clearTimeout(timer);
  });

  function reload() {
    location.reload();
  }

  /** OK on a rollback: the pages on screen came from the release that went away, so load the running one's. */
  function acknowledge() {
    const refresh = view === 'rolledBack' && updates.stale;
    updates.acknowledge(view);
    if (refresh) reload();
  }
</script>

<!-- Always in the page, so a screen reader hears the card arrive; empty and out of the way until there is news.
     On phones it sits above a page's bottom tabs, and under the header's panels (z-40) everywhere. -->
<div role="status" aria-live="polite" aria-label={strings.label}
  class="pointer-events-none fixed inset-x-2 bottom-22 z-40 flex justify-end short:bottom-2 sm:inset-x-auto sm:right-4 sm:bottom-4 tv:right-10 tv:bottom-10">
  {#if view}
    {#key view}
      <section class="update-card pointer-events-auto w-full overflow-hidden rounded-sm border border-line bg-card shadow-lg sm:w-88 tv:w-[34rem]">
        <div class="update-bar h-0.5 bg-current {TONE[view]} {view === 'installing' ? 'is-running' : ''}" aria-hidden="true"></div>
        <div class="px-3.5 py-3 short:py-2 tv:px-6 tv:py-5">
          <h2 class="flex items-center gap-2 text-sm font-extrabold tracking-wide text-white uppercase tv:text-xl">
            <Icon class="size-4 shrink-0 tv:size-6 {TONE[view]} {view === 'installing' ? 'update-spin' : ''}" aria-hidden="true" />
            {strings[view].title}
          </h2>
          <p class="mt-1 text-xs leading-snug text-white/80 tv:mt-2 tv:text-lg">{text}</p>
          {#if view === 'done' && updates.info?.current.on_probation}
            <p class="mt-1 text-xs leading-snug text-muted tv:text-base">{strings.done.probation}</p>
          {/if}
          {#if view === 'rolledBack' && updates.rolledBack?.reason}
            <p class="mt-1 text-xs leading-snug text-muted tv:text-base">{updates.rolledBack.reason}</p>
          {/if}

          {#if view === 'ready' && notes.length}
            <ul class="mt-2 grid gap-1 border-l-2 border-neon-red/60 pl-2.5 short:hidden tv:mt-3">
              {#each notes.slice(0, NOTES_SHOWN) as note, i (i)}
                <li class="update-note line-clamp-2 text-xs leading-snug text-white/70 tv:text-base" style:--i={i}>{note}</li>
              {/each}
              {#if notes.length > NOTES_SHOWN}
                <li class="update-note text-xs text-muted tv:text-base" style:--i={NOTES_SHOWN}>{strings.ready.more.replace('{count}', String(notes.length - NOTES_SHOWN))}</li>
              {/if}
            </ul>
          {/if}

          {#if view !== 'installing'}
            <div class="mt-3 flex items-center justify-end gap-2 short:mt-2 tv:mt-5 tv:gap-4">
              {#if view === 'ready'}
                <button type="button" onclick={() => updates.putOff()}
                  class="spring min-h-9 rounded-sm px-3 text-xs font-bold tracking-wider text-white/70 uppercase hover:bg-white/5 hover:text-white focus-visible:outline focus-visible:outline-offset-2 focus-visible:outline-neon-red tv:min-h-14 tv:px-6 tv:text-lg">{strings.ready.later}</button>
                <button type="button" onclick={() => updates.install()}
                  class="spring update-go min-h-9 rounded-sm bg-neon-red px-4 text-xs font-extrabold tracking-wider text-app uppercase focus-visible:outline focus-visible:outline-offset-2 focus-visible:outline-white tv:min-h-14 tv:px-8 tv:text-lg">{strings.ready.install}</button>
              {:else if view === 'stale'}
                <button type="button" onclick={reload}
                  class="spring update-go min-h-9 rounded-sm bg-neon-red px-4 text-xs font-extrabold tracking-wider text-app uppercase focus-visible:outline focus-visible:outline-offset-2 focus-visible:outline-white tv:min-h-14 tv:px-8 tv:text-lg">{strings.stale.reload}</button>
              {:else}
                <button type="button" onclick={acknowledge}
                  class="spring min-h-9 rounded-sm border border-line px-4 text-xs font-bold tracking-wider text-white uppercase hover:bg-white/5 focus-visible:outline focus-visible:outline-offset-2 focus-visible:outline-neon-red tv:min-h-14 tv:px-8 tv:text-lg">{strings[view].ok}</button>
              {/if}
            </div>
          {/if}
        </div>
      </section>
    {/key}
  {/if}
</div>

<style>
  /* The card rises in on a spring; transform and opacity only, so the page under it holds still. */
  .update-card {
    animation: update-rise 320ms cubic-bezier(0.34, 1.56, 0.64, 1) both;
  }
  @keyframes update-rise {
    from {
      opacity: 0;
      transform: translateY(16px) scale(0.96);
    }
  }
  /* The top line draws across once; while the server switches releases it keeps running. */
  .update-bar {
    transform-origin: left;
    animation: update-draw 520ms cubic-bezier(0.22, 1, 0.36, 1) 120ms both;
  }
  .update-bar.is-running {
    animation: update-run 1.4s ease-in-out infinite;
  }
  @keyframes update-draw {
    from {
      transform: scaleX(0);
    }
  }
  @keyframes update-run {
    0% {
      transform: translateX(-100%) scaleX(0.4);
    }
    100% {
      transform: translateX(100%) scaleX(0.4);
    }
  }
  .update-card :global(.update-spin) {
    animation: update-spin 900ms linear infinite;
  }
  @keyframes update-spin {
    to {
      transform: rotate(360deg);
    }
  }
  /* What the release brings arrives line by line, after the card. */
  .update-note {
    animation: update-note 380ms cubic-bezier(0.22, 1, 0.36, 1) calc(220ms + var(--i, 0) * 60ms) both;
  }
  @keyframes update-note {
    from {
      opacity: 0;
      transform: translateX(-6px);
    }
  }
  .update-go {
    transition: transform 150ms cubic-bezier(0.34, 1.56, 0.64, 1), background-color 150ms ease;
  }
  .update-go:hover,
  .update-go:focus-visible {
    background: var(--color-white);
  }
  @media (prefers-reduced-motion: reduce) {
    .update-card,
    .update-bar,
    .update-bar.is-running,
    .update-note,
    .update-card :global(.update-spin) {
      animation: none;
    }
  }
</style>
