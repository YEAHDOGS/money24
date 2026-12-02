<script>
  /**
   * What an option structure makes at expiry, played out. A dot rides the payoff line while the stock's
   * ending price sweeps up and down once as the card opens (or keeps sweeping with "Keep moving"), with the
   * dollars it makes or loses read out big. Drag the slider (or use the arrow keys on it) and it stops to
   * follow you. Green above the line, red below it.
   */
  import strings from './strings.json';
  import { ONCE_MS, REDUCED_MOTION, easeInOut, motion } from './motion.svelte.js';
  import { suitOf } from './suits.js';
  import { HIGH, LOW, SPOT, payoffShape } from './payoff-shape.js';
  import { pnl, price } from '../plays/play-format.js';

  /** @type {{ card: any }} */
  let { card } = $props();

  const T = strings.payoff;
  const WIDTH = 600;
  const HEIGHT = 220;
  const SWEEP_MS = 7000; // one trip there and back
  const SLIDER_STEP = 0.5;
  const SHARES = 100; // one contract
  const AMPLITUDE = (HIGH - LOW) / 2 - 2;
  const NEAR_ZERO = 0.005;

  const suit = $derived(suitOf(card.suit));
  const shape = $derived(payoffShape(card.structure, WIDTH, HEIGHT));
  const clipId = $props.id();
  let stock = $state(SPOT);
  let touched = $state(false);

  const made = $derived(shape.pnlAt(stock));
  const verdict = $derived(Math.abs(made) < NEAR_ZERO ? T.flat : made > 0 ? T.make : T.lose);
  const tone = $derived(Math.abs(made) < NEAR_ZERO ? 'text-white' : made > 0 ? 'text-ok' : 'text-bad');

  // One sweep up, down and home over ONCE_MS, eased so it starts and lands at rest; or the endless sweep.
  $effect(() => {
    const loop = motion.loop;
    if (REDUCED_MOTION) return;
    let frame = 0;
    const start = performance.now();
    const step = (/** @type {number} */ now) => {
      if (touched) return;
      const t = (now - start) / (loop ? SWEEP_MS : ONCE_MS);
      if (!loop && t >= 1) {
        stock = SPOT;
        return;
      }
      stock = SPOT + AMPLITUDE * Math.sin((loop ? t : easeInOut(t)) * 2 * Math.PI);
      frame = requestAnimationFrame(step);
    };
    frame = requestAnimationFrame(step);
    return () => cancelAnimationFrame(frame);
  });
</script>

<div class="min-w-0">
  <p class="flex flex-wrap items-baseline gap-x-2 gap-y-0.5" aria-live="off">
    <span class="font-mono text-sm text-white/80 tabular-nums tv:text-xl">{T.ends.replace('{price}', `$${price(stock)}`)}</span>
    <span class="text-sm text-muted tv:text-xl">→ {verdict}</span>
    <span class="font-mono text-2xl font-bold tabular-nums tv:text-4xl {tone}">{pnl(made * SHARES)}</span>
  </p>

  <div class="relative mt-2 aspect-[600/220] w-full overflow-hidden rounded-sm border border-line bg-card">
    <svg viewBox="0 0 {WIDTH} {HEIGHT}" class="absolute inset-0 size-full" role="img" aria-label={T.label}>
      <defs>
        <clipPath id="{clipId}-up"><rect x="0" y="0" width={WIDTH} height={shape.zero} /></clipPath>
        <clipPath id="{clipId}-down"><rect x="0" y={shape.zero} width={WIDTH} height={HEIGHT - shape.zero} /></clipPath>
      </defs>
      <polygon points={shape.area} class="fill-ok/20" clip-path="url(#{clipId}-up)" />
      <polygon points={shape.area} class="fill-bad/20" clip-path="url(#{clipId}-down)" />
      <line x1="0" x2={WIDTH} y1={shape.zero} y2={shape.zero} class="stroke-white/40" stroke-dasharray="4 4" />
      <line x1={shape.x(SPOT)} x2={shape.x(SPOT)} y1="0" y2={HEIGHT} class="stroke-white/20" />
      <polyline points={shape.line} fill="none" class="explorer-line {suit.stroke}" stroke-width="3" stroke-linejoin="round" pathLength="1" />
      <!-- Where the stock ends right now: a drop line and a dot on the payoff. -->
      <line x1={shape.x(stock)} x2={shape.x(stock)} y1={shape.zero} y2={shape.y(made)} class="stroke-white/50" stroke-dasharray="2 3" />
      <circle cx={shape.x(stock)} cy={shape.y(made)} r="8" class="{made >= 0 ? 'fill-ok' : 'fill-bad'} stroke-app" stroke-width="3" />
    </svg>
    <span class="absolute top-1 left-1.5 font-mono text-[0.62rem] text-muted tv:text-sm">{pnl(shape.top * SHARES)}</span>
    <span class="absolute bottom-1 left-1.5 font-mono text-[0.62rem] text-muted tv:text-sm">{pnl(shape.bottom * SHARES)}</span>
    <span class="absolute bottom-1 font-mono text-[0.62rem] text-muted tv:text-sm" style:left="{(shape.x(SPOT) / WIDTH) * 100}%">{T.start.replace('{price}', `$${SPOT}`)}</span>
  </div>

  <label class="mt-2 block">
    <span class="sr-only">{T.slider}</span>
    <input type="range" min={LOW} max={HIGH} step={SLIDER_STEP} bind:value={stock} oninput={() => (touched = true)} onpointerdown={() => (touched = true)}
      class="explorer-range w-full accent-neon-red" aria-valuetext={T.ends.replace('{price}', `$${price(stock)}`)} />
  </label>
  <p class="mt-1 text-[0.7rem] leading-snug text-muted tv:text-sm">{touched ? T.note : `${T.drag} ${T.note}`}</p>
</div>

<style>
  .explorer-line {
    stroke-dasharray: 1;
    animation: explorer-draw 800ms cubic-bezier(0.22, 1, 0.36, 1) both;
  }
  @keyframes explorer-draw {
    from {
      stroke-dashoffset: 1;
    }
  }
  .explorer-range {
    min-height: 2rem;
  }
  @media (prefers-reduced-motion: reduce) {
    .explorer-line {
      animation: none;
    }
  }
</style>
