<script>
  /**
   * One strategy as a playing card: its name and rarity, a picture of how it pays, its type, the line that
   * says what it is, its risk and reward in pips, and whether it is on paper or has chances this week.
   * Cards are dealt in from the deck, lean toward the pointer, and the rare ones catch the light. Every
   * motion is transform and opacity, so the grid never reflows.
   */
  import strings from './strings.json';
  import CardArt from './CardArt.svelte';
  import { rarityOf, suitOf } from './suits.js';
  import Gem from '@lucide/svelte/icons/gem';

  /** @type {{ card: any, live: number, chances: number, selected: boolean, deal: number, onpick: () => void }} */
  let { card, live, chances, selected, deal, onpick } = $props();

  const TILT_DEG = 7;
  const PIPS = [1, 2, 3, 4, 5];
  const HALF = 0.5;
  const PERCENT = 100;

  const suit = $derived(suitOf(card.suit));
  const rarity = $derived(rarityOf(card.rarity));
  const Icon = $derived(suit.icon);
  /** @type {HTMLElement | undefined} */
  let face = $state();

  /** Lean toward the pointer and move the light with it. Mouse and pen only: a finger just presses. */
  function lean(/** @type {PointerEvent} */ e) {
    if (!face || e.pointerType === 'touch') return;
    const r = face.getBoundingClientRect();
    const x = (e.clientX - r.left) / r.width;
    const y = (e.clientY - r.top) / r.height;
    face.style.setProperty('--ry', `${(x - HALF) * TILT_DEG * 2}deg`);
    face.style.setProperty('--rx', `${(HALF - y) * TILT_DEG * 2}deg`);
    face.style.setProperty('--mx', `${x * PERCENT}%`);
    face.style.setProperty('--my', `${y * PERCENT}%`);
  }
  function rest() {
    for (const v of ['--rx', '--ry', '--mx', '--my']) face?.style.removeProperty(v);
  }
</script>

<button type="button" onclick={onpick} onpointermove={lean} onpointerleave={rest} aria-pressed={selected}
  aria-label={strings.card.open.replace('{name}', card.name)}
  class="deal group block w-full rounded-lg text-left focus-visible:outline focus-visible:outline-offset-4 focus-visible:outline-neon-red" style:--deal={deal}>
  <span bind:this={face}
    class="card-face relative flex aspect-[5/7] w-full flex-col overflow-hidden rounded-lg border-2 bg-card shadow-lg {rarity.border} {selected ? 'is-picked' : ''}">
    <!-- NAME and RARITY -->
    <span class="flex items-start gap-1.5 px-2.5 pt-2 tv:px-4 tv:pt-3">
      <Icon class="mt-0.5 size-3.5 shrink-0 {suit.text} tv:size-6" aria-hidden="true" />
      <span class="line-clamp-2 min-w-0 flex-1 text-[0.82rem] leading-tight font-extrabold tracking-tight text-white tv:text-xl">{card.name}</span>
      <Gem class="mt-0.5 size-3.5 shrink-0 {rarity.gem} tv:size-6" aria-label={strings.rarities[card.rarity]} />
    </span>

    <!-- ART -->
    <span class="mx-2.5 mt-1.5 block h-[32%] shrink-0 overflow-hidden rounded-sm border border-line tv:mx-4">
      <CardArt {card} />
    </span>

    <!-- TYPE LINE -->
    <span class="mx-2.5 mt-1.5 flex items-center justify-between gap-2 border-b border-line pb-1 text-[0.58rem] font-bold tracking-[0.14em] uppercase tv:mx-4 tv:text-sm">
      <span class="truncate {suit.text}">{strings.suits[card.suit] ?? card.suit}</span>
      <span class="truncate text-muted">{strings.markets[card.market] ?? card.market}</span>
    </span>

    <!-- THE LINE THAT SAYS WHAT IT IS -->
    <span class="mx-2.5 mt-1.5 line-clamp-3 min-h-0 shrink overflow-hidden text-[0.7rem] leading-snug text-white/85 tv:mx-4 tv:text-base">{card.tagline}</span>

    <!-- RISK, REWARD, and where it stands -->
    <span class="mt-auto grid shrink-0 gap-0.5 px-2.5 pt-1 pb-2 tv:px-4 tv:pb-3">
      {#each [['risk', 'bg-bad'], ['reward', 'bg-ok']] as [stat, color] (stat)}
        <span class="flex items-center gap-1.5">
          <span class="w-10 text-[0.55rem] font-bold tracking-wider text-muted uppercase tv:w-16 tv:text-xs">{strings.stats[stat]}</span>
          <span class="flex gap-0.5" aria-label="{strings.stats[stat]} {card.stats[stat]} / 5">
            {#each PIPS as p (p)}<span class="h-1.5 w-2.5 rounded-full tv:h-2.5 tv:w-4 {p <= card.stats[stat] ? color : 'bg-white/10'}"></span>{/each}
          </span>
        </span>
      {/each}
      <span class="mt-1 flex flex-wrap gap-1">
        {#if live}<span class="rounded-sm bg-paper/15 px-1 font-mono text-[0.58rem] font-bold text-paper tv:text-xs">{strings.card.live} {live}</span>{/if}
        {#if chances}<span class="rounded-sm bg-warn/15 px-1 font-mono text-[0.58rem] font-bold text-warn tv:text-xs">{strings.card.chances.replace('{n}', String(chances))}</span>{/if}
      </span>
    </span>

    {#if rarity.foil}<span class="foil pointer-events-none absolute inset-0" aria-hidden="true"></span>{/if}
  </span>
</button>

<style>
  /* Dealt from the deck: each card flips down from its top edge, one after another, like a notecard. */
  .deal {
    perspective: 900px;
    transform-origin: top center;
    animation: deal 560ms cubic-bezier(0.34, 1.3, 0.64, 1) both;
    animation-delay: calc(var(--deal, 0) * 45ms);
  }
  @keyframes deal {
    from {
      opacity: 0;
      transform: perspective(900px) rotateX(-100deg) translateY(-12px);
    }
    40% {
      opacity: 1;
    }
  }
  /* The face leans toward the pointer and lifts; a picked card stays lifted, ringed in red. */
  .card-face {
    transform: rotateX(var(--rx, 0deg)) rotateY(var(--ry, 0deg));
    transition: transform 150ms cubic-bezier(0.34, 1.56, 0.64, 1), box-shadow 150ms ease;
  }
  .deal:hover .card-face,
  .deal:focus-visible .card-face {
    transform: translateY(-6px) rotateX(var(--rx, 0deg)) rotateY(var(--ry, 0deg)) scale(1.03);
  }
  .card-face.is-picked {
    transform: translateY(-8px) rotateX(var(--rx, 0deg)) rotateY(var(--ry, 0deg)) scale(1.04);
    box-shadow: 0 0 0 2px var(--color-neon-red), 0 18px 30px -12px var(--color-neon-red-faint);
  }
  /* Foil: a band of light that follows the pointer. It sweeps across once as the card is dealt and settles in
     the middle; with "Keep moving" (Strats.svelte) it drifts by itself whenever no pointer is on it. */
  .foil {
    background: var(--card-foil);
    background-size: 250% 250%;
    background-position: var(--mx, 50%) var(--my, 50%);
    mix-blend-mode: var(--card-foil-blend);
    opacity: 0.35;
    animation: foil-once 2000ms ease-in-out;
  }
  :global(.strats-loop) .foil {
    animation: foil-drift 7s ease-in-out infinite alternate;
  }
  @keyframes foil-once {
    from {
      background-position: 0% 0%;
    }
    60% {
      background-position: 100% 100%;
    }
    to {
      background-position: 50% 50%;
    }
  }
  .deal:hover .foil {
    animation: none;
    opacity: 0.6;
  }
  @keyframes foil-drift {
    from {
      background-position: 0% 0%;
    }
    to {
      background-position: 100% 100%;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .deal,
    .foil {
      animation: none;
    }
    .card-face {
      transition: none;
    }
  }
</style>
