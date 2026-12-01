<script>
  /**
   * Software, in the account panel: the release the server runs, whether a newer one is waiting, a button
   * to check or install, the switch for installing updates without asking, and the way back to the
   * release before. Shown only on a machine installed as a server. The watcher is ./update.svelte.js.
   */
  import strings from './update.json';
  import { updates, releaseName } from './update.svelte.js';
  import Download from '@lucide/svelte/icons/download';
  import RefreshCw from '@lucide/svelte/icons/refresh-cw';
  import Undo2 from '@lucide/svelte/icons/undo-2';

  const TIME_FORMAT = { hour: 'numeric', minute: '2-digit' };
  const CONFIRM_FOR_MS = 4000; // how long "press again" waits before the step back is forgotten
  const MODE_AUTO = 'auto';
  const STATE_TONE = { idle: 'text-ok', ready: 'text-neon-red', failed: 'text-bad', probation: 'text-warn' };
  const menu = strings.menu;

  let confirming = $state(false);

  const info = $derived(updates.info);
  /** One word for where things stand, in the order that matters to the person looking. */
  const stateKey = $derived.by(() => {
    if (!info) return 'idle';
    if (updates.installing) return 'installing';
    if (updates.checking) return 'checking';
    if (info.phase !== 'idle') return info.phase;
    return info.current.on_probation ? 'probation' : 'idle';
  });
  const busy = $derived(['installing', 'checking', 'building'].includes(stateKey));
  const checked = $derived(info?.checked_at ? menu.checked.replace('{time}', new Date(info.checked_at).toLocaleTimeString([], TIME_FORMAT)) : menu.never);

  // A step back is two presses; the second has a few seconds to come.
  $effect(() => {
    if (!confirming) return;
    const timer = setTimeout(() => (confirming = false), CONFIRM_FOR_MS);
    return () => clearTimeout(timer);
  });

  function back() {
    if (!confirming) {
      confirming = true;
      return;
    }
    confirming = false;
    updates.rollback();
  }
</script>

{#if info}
  <section class="mt-3 border-t border-line pt-3 tv:mt-5 tv:pt-5" aria-label={menu.title}>
    <h2 class="text-[0.62rem] font-bold tracking-[0.2em] text-muted uppercase tv:text-sm">{menu.title}</h2>
    <p class="mt-2 flex items-baseline justify-between gap-2 text-xs tv:text-base">
      <span class="truncate font-mono text-white tabular-nums">{strings.release.replace('{tag}', releaseName(info.current.tag))}</span>
      <span class="state shrink-0 font-bold tracking-wider uppercase {STATE_TONE[stateKey] ?? 'text-warn'}" aria-live="polite">{menu.state[stateKey] ?? stateKey}</span>
    </p>

    {#if info.phase === 'ready' && info.available}
      <button type="button" onclick={() => updates.install()} disabled={busy}
        class="spring mt-2 flex min-h-9 w-full items-center justify-center gap-2 rounded-sm bg-neon-red px-3 text-xs font-extrabold tracking-wider text-app uppercase hover:bg-white focus-visible:outline focus-visible:outline-offset-2 focus-visible:outline-white disabled:opacity-50 tv:min-h-14 tv:text-lg">
        <Download class="size-4 shrink-0 tv:size-6" aria-hidden="true" />{menu.install.replace('{tag}', releaseName(info.available.tag))}
      </button>
    {:else}
      <button type="button" onclick={() => updates.check()} disabled={busy}
        class="spring mt-2 flex min-h-9 w-full items-center justify-center gap-2 rounded-sm border border-line px-3 text-xs font-bold tracking-wider text-white/80 uppercase hover:bg-white/5 hover:text-white focus-visible:outline focus-visible:outline-offset-2 focus-visible:outline-neon-red disabled:opacity-50 tv:min-h-14 tv:text-lg">
        <RefreshCw class="size-4 shrink-0 tv:size-6 {busy ? 'turning' : ''}" aria-hidden="true" />{menu.check}
      </button>
    {/if}
    <p class="mt-1.5 text-xs leading-snug text-muted tv:text-sm">{info.phase === 'failed' && info.error ? info.error : checked}</p>
    {#if updates.problem}
      <p class="mt-1 text-xs leading-snug text-bad tv:text-sm" role="alert">{updates.problem}</p>
    {/if}

    <button type="button" role="switch" aria-checked={info.mode === MODE_AUTO} onclick={() => updates.setAuto(info.mode !== MODE_AUTO)}
      class="spring mt-2 flex min-h-9 w-full items-center justify-between gap-3 rounded-sm text-left text-xs font-semibold text-white/80 hover:text-white focus-visible:outline focus-visible:outline-offset-2 focus-visible:outline-neon-red tv:min-h-14 tv:text-base">
      <span>{menu.auto}</span>
      <span class="track relative h-5 w-9 shrink-0 rounded-full border border-line {info.mode === MODE_AUTO ? 'bg-neon-red' : 'bg-white/10'}" aria-hidden="true">
        <span class="knob absolute top-0.5 left-0.5 size-3.5 rounded-full bg-white {info.mode === MODE_AUTO ? 'is-on' : ''}"></span>
      </span>
    </button>
    {#if info.mode !== MODE_AUTO}
      <p class="text-xs leading-snug text-muted tv:text-sm">{menu.autoHint}</p>
    {/if}

    {#if info.previous}
      <button type="button" onclick={back} disabled={busy}
        class="spring mt-2 flex min-h-8 items-center gap-1.5 rounded-sm text-xs font-semibold underline decoration-neon-red/70 underline-offset-4 focus-visible:outline focus-visible:outline-offset-2 focus-visible:outline-neon-red disabled:opacity-50 tv:text-base {confirming ? 'text-warn' : 'text-white/70 hover:text-white'}">
        <Undo2 class="size-3.5 shrink-0" aria-hidden="true" />{confirming ? menu.backConfirm : menu.back.replace('{tag}', releaseName(info.previous))}
      </button>
    {/if}
  </section>
{/if}

<style>
  .state,
  .track {
    transition: color 200ms ease, background-color 200ms ease;
  }
  /* The switch's knob slides; nothing else moves. */
  .knob {
    transition: transform 200ms cubic-bezier(0.34, 1.56, 0.64, 1);
  }
  .knob.is-on {
    transform: translateX(1rem);
  }
  section :global(.turning) {
    animation: update-turn 900ms linear infinite;
  }
  @keyframes update-turn {
    to {
      transform: rotate(360deg);
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .knob,
    .state,
    .track {
      transition: none;
    }
    section :global(.turning) {
      animation: none;
    }
  }
</style>
