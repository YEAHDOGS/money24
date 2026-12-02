<script>
  /**
   * The picture on a card. A card with an option structure shows its payoff at expiry: green where it
   * makes money, red where it loses. Any other card shows its suit's mark in rings that slowly turn.
   */
  import { suitOf } from './suits.js';
  import { payoffShape } from './payoff-shape.js';

  /** @type {{ card: any }} */
  let { card } = $props();

  const WIDTH = 200;
  const HEIGHT = 100;

  const suit = $derived(suitOf(card.suit));
  const Icon = $derived(suit.icon);
  const shape = $derived(card.structure ? payoffShape(card.structure, WIDTH, HEIGHT) : null);
  const clipId = $props.id();
</script>

<div class="relative size-full overflow-hidden {suit.soft}">
  {#if shape}
    <svg viewBox="0 0 {WIDTH} {HEIGHT}" preserveAspectRatio="none" class="absolute inset-0 size-full" aria-hidden="true">
      <defs>
        <clipPath id="{clipId}-up"><rect x="0" y="0" width={WIDTH} height={shape.zero} /></clipPath>
        <clipPath id="{clipId}-down"><rect x="0" y={shape.zero} width={WIDTH} height={HEIGHT - shape.zero} /></clipPath>
      </defs>
      <polygon points={shape.area} class="fill-ok/30" clip-path="url(#{clipId}-up)" />
      <polygon points={shape.area} class="fill-bad/25" clip-path="url(#{clipId}-down)" />
      <line x1="0" x2={WIDTH} y1={shape.zero} y2={shape.zero} class="stroke-white/35" stroke-dasharray="3 3" vector-effect="non-scaling-stroke" />
      <line x1={WIDTH / 2} x2={WIDTH / 2} y1="0" y2={HEIGHT} class="stroke-white/15" vector-effect="non-scaling-stroke" />
      <polyline points={shape.line} fill="none" class="art-line {suit.stroke}" stroke-width="2" vector-effect="non-scaling-stroke" pathLength="1" />
    </svg>
  {:else}
    <div class="absolute inset-0 grid place-items-center" aria-hidden="true">
      <span class="art-ring absolute size-[70%] rounded-full border border-dashed {suit.border} opacity-40"></span>
      <span class="art-ring art-ring-back absolute size-[48%] rounded-full border {suit.border} opacity-30"></span>
      <Icon class="relative size-[34%] {suit.text}" strokeWidth={1.5} />
    </div>
  {/if}
</div>

<style>
  /* The payoff line draws itself as the card is dealt. */
  .art-line {
    stroke-dasharray: 1;
    animation: art-draw 900ms cubic-bezier(0.22, 1, 0.36, 1) 250ms both;
  }
  @keyframes art-draw {
    from {
      stroke-dashoffset: 1;
    }
  }
  /* The rings behind a suit mark make one easing turn as the card appears, the inner one the other way;
     with "Keep moving" (Strats.svelte) they turn slowly for good. */
  .art-ring {
    animation: art-turn 2000ms cubic-bezier(0.45, 0, 0.55, 1) both;
  }
  .art-ring-back {
    animation-direction: reverse;
  }
  :global(.strats-loop) .art-ring {
    animation: art-turn 24s linear infinite;
  }
  :global(.strats-loop) .art-ring-back {
    animation-direction: reverse;
    animation-duration: 36s;
  }
  @keyframes art-turn {
    to {
      transform: rotate(1turn);
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .art-line,
    .art-ring {
      animation: none;
    }
  }
</style>
