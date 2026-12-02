<script>
  /**
   * An open story's Plays tab: the strategy cards it deals, drawn exactly as the Strategies deck draws them,
   * and under them the picked card's reasons, what it wins and loses on, and the desk's plays from this story.
   * Tapping a card picks it; previous and next step through the hand. The hand is dealt in story-deal.js.
   */
  import { fly } from 'svelte/transition';
  import { cubicOut } from 'svelte/easing';
  import ChevronLeft from '@lucide/svelte/icons/chevron-left';
  import ChevronRight from '@lucide/svelte/icons/chevron-right';
  import ArrowUpRight from '@lucide/svelte/icons/arrow-up-right';
  import StratCard from '../strats/StratCard.svelte';
  import stratStrings from '../strats/strings.json';
  import { suitOf } from '../strats/suits.js';
  import strings from './stories.json';
  import { demoHref } from '../lib/demo.js';
  import { fill } from '../plays/play-format.js';

  const T = strings.deal;
  const STRATS_PAGE = 'strats.html';
  const PLAY_PAGE = 'plays.html?play=';
  const SWAP_MS = 150;
  const SWAP_PX = 8;
  const LABEL = 'text-[0.62rem] font-bold tracking-[0.18em] text-muted uppercase';
  const STEP = 'spring grid size-7 place-items-center rounded-sm border border-line text-white/70 hover:border-neon-red hover:text-white focus-visible:border-neon-red focus-visible:outline-none tv:size-10';

  /** @type {{ hand: import('./story-deal.js').Dealt[], loading: boolean }} */
  let { hand, loading } = $props();

  let picked = $state(0);
  const index = $derived(Math.min(picked, Math.max(hand.length - 1, 0)));
  const shown = $derived(hand[index]);
  const suit = $derived(shown ? suitOf(shown.card.suit) : null);

  function step(/** @type {number} */ by) {
    picked = (index + by + hand.length) % hand.length;
  }
</script>

<div class="px-4 py-3 lg:px-6 tv:px-8 tv:py-5">
  {#if loading}
    <p class="text-xs text-muted" role="status">{T.loading}</p>
  {:else if !hand.length}
    <p class="text-xs leading-snug text-muted">{T.none}</p>
  {:else}
    <p class="text-xs leading-snug text-muted tv:text-base">{T.lead}</p>

    <!-- THE HAND -->
    <ul class="mt-3 grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-2 desktop-portrait:grid-cols-4! ultrawide:grid-cols-3 tv:gap-5">
      {#each hand as dealt, i (dealt.card.id)}
        <li><StratCard card={dealt.card} live={0} chances={0} selected={i === index} deal={i} onpick={() => { picked = i; }} /></li>
      {/each}
    </ul>

    <!-- WHY THE PICKED CARD -->
    {#if shown && suit}
      {@const Icon = suit.icon}
      <section class="mt-4 border-t border-line pt-3" aria-live="polite">
        <div class="flex items-center gap-2">
          <Icon class="size-4 shrink-0 {suit.text} tv:size-6" aria-hidden="true" />
          <h3 class="min-w-0 flex-1 truncate text-sm font-extrabold tracking-tight text-white tv:text-xl">{shown.card.name}</h3>
          <span class="font-mono text-xs tabular-nums text-muted">{fill(T.position, { i: index + 1, n: hand.length })}</span>
          <button type="button" class={STEP} onclick={() => step(-1)} aria-label={T.prev}><ChevronLeft class="size-4" aria-hidden="true" /></button>
          <button type="button" class={STEP} onclick={() => step(1)} aria-label={T.next}><ChevronRight class="size-4" aria-hidden="true" /></button>
        </div>
        {#key shown.card.id}
          <div in:fly={{ y: SWAP_PX, duration: SWAP_MS, easing: cubicOut }}>
            <p class="mt-1 text-xs text-white/70 tv:text-base">{shown.card.tagline}</p>

            <h4 class="mt-3 {LABEL}">{T.why}</h4>
            <ul class="mt-1.5 grid gap-1.5">
              {#each shown.why as reason, i (i)}
                <li class="grid grid-cols-[0.75rem_minmax(0,1fr)] gap-x-1.5 text-xs leading-snug text-white/90 tv:text-base">
                  <span class="mt-1.5 size-1.5 rounded-full {suit.bg}" aria-hidden="true"></span>{reason}
                </li>
              {/each}
            </ul>

            <dl class="mt-3 grid gap-2 text-xs leading-snug sm:grid-cols-2 tv:text-base">
              <div><dt class={LABEL}>{T.wins}</dt><dd class="mt-0.5 text-ok">{shown.card.wins}</dd></div>
              <div><dt class={LABEL}>{T.loses}</dt><dd class="mt-0.5 text-bad">{shown.card.loses}</dd></div>
            </dl>

            {#if shown.plays.length}
              <h4 class="mt-3 {LABEL}">{T.onDesk}</h4>
              <ul class="mt-1.5 grid gap-1">
                {#each shown.plays as play (play.id)}
                  <li class="text-xs">
                    <a href={PLAY_PAGE + encodeURIComponent(play.id)} class="spring font-mono font-bold text-white underline decoration-line underline-offset-4 hover:decoration-neon-red focus-visible:decoration-neon-red focus-visible:outline-none">{play.title}</a>
                    <span class="text-muted"> · {stratStrings.status[play.status] ?? play.status}</span>
                  </li>
                {/each}
              </ul>
            {/if}

            <a href="{demoHref(STRATS_PAGE)}#{encodeURIComponent(shown.card.id)}"
              class="spring mt-3 inline-flex items-center gap-1 rounded-sm border border-line px-2 py-1 text-[0.68rem] font-bold tracking-wider text-white/80 uppercase hover:border-neon-red hover:text-white focus-visible:border-neon-red focus-visible:outline-none">
              {T.openCard}<ArrowUpRight class="size-3" aria-hidden="true" />
            </a>
          </div>
        {/key}
      </section>
    {/if}
  {/if}
</div>
