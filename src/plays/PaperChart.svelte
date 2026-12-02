<script>
  /**
   * Every play's paper trade, live: its P&L since it entered (or, for a play still waiting, since it was
   * made, entered at its own limit) drawn over time and read again every half minute. Paper trading is part
   * of every play, so this sits at the top of each one. The line is the play's own bracket replayed on the
   * market's prices: the ladder, the climbing stop and the clock, as the desk runs them.
   */
  import { onMount } from 'svelte';
  import strings from './strings.json';
  import { fromNow, pnl } from './play-format.js';
  import { paperShape } from './paper-chart.js';

  /** @type {{ item: import('./plays-client.svelte.js').Item, client: import('./plays-client.svelte.js').PlaysClient }} */
  let { item, client } = $props();

  const T = strings.paperChart;
  const REFRESH_MS = 30000; // how often the paper trade is read again
  const STATUS_DRAFT = 'draft';
  const STATUS_ARMED = 'armed';
  const EVENT_CLASS = { entry: 'fill-white', stop: 'fill-bad', time: 'fill-warn', expiry: 'fill-warn' };

  const play = $derived(item.play);
  /** @type {any} */
  let curve = $state.raw(null);
  let error = $state('');
  let readAt = $state(0);

  const shape = $derived(curve?.points?.length ? paperShape(curve) : null);
  // A finished play shows what it actually closed for; the others, the trade marked now.
  const value = $derived(play.result ? play.result.pnl_usd : (curve?.pnl_usd ?? null));
  const down = $derived(value !== null && value < 0);
  const tone = $derived(value === null ? 'text-muted' : down ? 'text-bad' : value > 0 ? 'text-ok' : 'text-white');
  const label = $derived(play.result ? T.closed : play.status === STATUS_DRAFT ? T.waiting : T.live);

  onMount(() => {
    let gone = false;
    const read = () => {
      client
        .curve(play.id)
        .then((c) => {
          if (!gone) [curve, error, readAt] = [c, '', Date.now()];
        })
        .catch((err) => {
          if (!gone) error = err instanceof Error ? err.message : String(err);
        });
    };
    read();
    // A finished play does not move; only a live or waiting one is read again.
    const timer = play.result ? 0 : setInterval(read, REFRESH_MS);
    return () => {
      gone = true;
      clearInterval(timer);
    };
  });
</script>

<div class="min-w-0">
  <div class="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-0.5">
    <p class="flex flex-wrap items-baseline gap-x-2">
      {#key value}<span class="num-flash font-mono text-2xl font-bold tabular-nums tv:text-4xl {tone}">{value === null ? '—' : pnl(value)}</span>{/key}
      <span class="text-xs font-semibold text-muted tv:text-base">{label}</span>
    </p>
    <p class="flex items-center gap-1.5 font-mono text-[0.7rem] text-muted tv:text-sm">
      {#if play.status === STATUS_ARMED && !play.result}<span class="live-dot relative size-1.5 rounded-full bg-ok text-ok" aria-hidden="true"></span>{/if}
      {readAt ? `${T.read} ${fromNow(new Date(readAt).toISOString())}` : T.reading}
    </p>
  </div>

  <!-- The chart keeps its height while it loads, so nothing under it moves. -->
  <div class="relative mt-2 h-28 w-full border border-line bg-card tv:h-48">
    {#if shape}
      <svg viewBox="0 0 {shape.width} {shape.height}" preserveAspectRatio="none" class="absolute inset-0 size-full" role="img" aria-label={T.label}>
        <line x1="0" x2={shape.width} y1={shape.zero} y2={shape.zero} vector-effect="non-scaling-stroke" class="stroke-white/30" stroke-dasharray="4 4" />
        <polygon points={shape.area} class={down ? 'fill-bad/15' : 'fill-ok/15'} />
        <polyline points={shape.line} fill="none" vector-effect="non-scaling-stroke" class="paper-line {down ? 'stroke-bad' : 'stroke-ok'}" stroke-width="1.5" pathLength="1" />
        {#each shape.events as e (e.kind + e.x)}
          <circle cx={e.x} cy={e.y} r="3" vector-effect="non-scaling-stroke" class={EVENT_CLASS[e.kind] ?? 'fill-ok'}><title>{strings.record.events[e.kind] ?? e.kind}</title></circle>
        {/each}
      </svg>
      <span class="absolute top-1 left-1.5 font-mono text-[0.62rem] text-muted">{pnl(shape.high)}</span>
      <span class="absolute bottom-1 left-1.5 font-mono text-[0.62rem] text-muted">{pnl(shape.low)}</span>
      <span class="absolute right-1.5 bottom-1 font-mono text-[0.62rem] text-muted">{fromNow(new Date(shape.from).toISOString())}</span>
    {:else}
      <p class="absolute inset-0 grid place-items-center px-4 text-center text-xs text-muted">{error || (curve ? T.noPrices : T.reading)}</p>
    {/if}
  </div>
  <p class="mt-1.5 text-[0.7rem] leading-snug text-muted tv:text-sm">{play.status === STATUS_DRAFT ? T.waitingNote : T.note}</p>
</div>

<style>
  /* The line draws itself in from the entry each time the trade is read. */
  .paper-line {
    stroke-dasharray: 1;
    animation: paper-draw 600ms cubic-bezier(0.22, 1, 0.36, 1) both;
  }
  @keyframes paper-draw {
    from {
      stroke-dashoffset: 1;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .paper-line {
      animation: none;
    }
  }
</style>
