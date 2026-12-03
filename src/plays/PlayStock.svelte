<script>
  /**
   * The play's stock (or coin) on a chart, with what the play needs drawn across it: where the stop
   * triggers today, the breakeven and every exit by the exit time. A few ranges, remembered on this
   * device. A live desk reads it again every minute; the demo shows what it recorded.
   * The drawing is the Markets page's chart engine.
   */
  import { onMount, untrack } from 'svelte';
  import strings from './strings.json';
  import { levelName, isExitLevel, price, move } from './play-format.js';
  import { ChartEngine } from '../markets/chart-engine.js';
  import { THEME_EVENT } from '../lib/theme.js';
  import LoaderCircle from '@lucide/svelte/icons/loader-circle';

  /** @type {{ play: any, report: any, client: import('./plays-client.svelte.js').PlaysClient }} */
  let { play, report, client } = $props();

  const T = strings.stock;
  // Each range at the candle size the Markets page opens it in, so the demo's recorded charts fit.
  const RANGES = [
    { range: '1d', interval: '1m' },
    { range: '5d', interval: '5m' },
    { range: '1mo', interval: '30m' },
    { range: '6mo', interval: '1d' },
  ];
  const DEFAULT_RANGE = '5d';
  const STORE_RANGE = 'm24.plays.stockRange';
  const LIVE_POLL_MS = 60000;
  const BASELINE_RANGE = '1d'; // only the one-day view marks the previous close
  const LEVEL_STOP = 'stop';
  const LEVEL_BREAKEVEN = 'breakeven';
  const TONE_UP = 'up';
  const TONE_DOWN = 'down';
  const TONE_MUTED = 'muted';
  const PERCENT = 100;
  const NO_EVENTS = { onLegend: () => {}, onDrawings: () => {}, onTool: () => {} };
  const BUTTON = 'spring rounded-sm border px-1.5 py-0.5 font-mono text-[0.65rem] font-bold focus-visible:outline-none focus-visible:border-neon-red';

  /** A saved range when it is still offered, else the default. */
  function savedRange() {
    try {
      const saved = localStorage.getItem(STORE_RANGE) ?? '';
      return RANGES.some((r) => r.range === saved) ? saved : DEFAULT_RANGE;
    } catch {
      return DEFAULT_RANGE;
    }
  }

  let range = $state(savedRange());
  /** @type {any} the candles for the range; null while the first read is out */
  let chart = $state.raw(null);
  let problem = $state('');
  /** @type {any} the newest bar, or the one under the pointer */
  let legend = $state(null);
  /** @type {HTMLDivElement} */
  let el;
  /** @type {ChartEngine | undefined} */
  let engine = $state();
  /** True when the next load is a new range: the chart zooms to fit it. */
  let refit = true;

  const symbol = $derived(play.contract.symbol);

  /** The stock prices that matter, as dashed lines: the stop now, the breakeven and each exit by the exit time. */
  const marks = $derived.by(() => {
    const out = [];
    let firstExit = true;
    for (const l of report?.levels ?? []) {
      const stop = l.name === LEVEL_STOP;
      const at = stop ? l.spot_now : l.spot_by_exit;
      if (!(at > 0) || (!stop && l.reachable === false)) continue;
      const exit = isExitLevel(l);
      const tone = stop ? TONE_DOWN : exit ? TONE_UP : TONE_MUTED;
      out.push({ price: at, title: stop ? T.stopNow : levelName(l.name), tone, fit: stop || l.name === LEVEL_BREAKEVEN || (exit && firstExit) });
      if (exit) firstExit = false;
    }
    return out;
  });
  // The report is read again every few seconds: the lines are only redrawn when one of them moved.
  const marksKey = $derived(JSON.stringify(marks));

  onMount(() => {
    const made = new ChartEngine(el, { ...NO_EVENTS, onLegend: (l) => { legend = l; } });
    made.setStudies([]);
    engine = made;
    const retheme = () => made.retheme();
    window.addEventListener(THEME_EVENT, retheme);
    return () => {
      window.removeEventListener(THEME_EVENT, retheme);
      made.destroy();
    };
  });

  // Reads the range for the symbol, then again every minute on a live desk.
  $effect(() => {
    const wanted = RANGES.find((r) => r.range === range) ?? RANGES[0];
    const name = symbol;
    const request = new AbortController();
    refit = true;
    problem = '';
    const read = () => client.chart(name, wanted.range, wanted.interval, request.signal)
      .then((c) => {
        if (request.signal.aborted) return;
        problem = c?.candles?.length ? '' : T.empty;
        chart = c;
      })
      .catch((err) => {
        if (request.signal.aborted) return;
        problem = err instanceof Error ? err.message : String(err);
        chart = null;
      });
    read();
    const timer = untrack(() => client.demo) ? 0 : setInterval(read, LIVE_POLL_MS);
    return () => {
      clearInterval(timer);
      request.abort();
    };
  });

  $effect(() => {
    if (!engine || !chart?.candles?.length) return;
    engine.load(chart.candles, {
      interval: chart.interval,
      timezone: chart.timezone,
      previousClose: chart.previous_close,
      baseline: chart.range === BASELINE_RANGE,
      regular: chart.regular,
      fit: refit,
    });
    refit = false;
  });

  $effect(() => {
    engine?.setMarks(JSON.parse(marksKey));
  });

  function pick(/** @type {string} */ wanted) {
    range = wanted;
    try {
      localStorage.setItem(STORE_RANGE, wanted);
    } catch {
      // Not persisted on this device; still used for this visit.
    }
  }

  const last = $derived(legend?.bar?.close ?? chart?.price ?? 0);
  /** From the previous close: the day's move, or the move to the bar under the pointer. */
  const change = $derived(chart?.previous_close > 0 && last > 0 ? (last / chart.previous_close - 1) * PERCENT : 0);
</script>

<div class="flex flex-wrap items-center gap-x-3 gap-y-1">
  <span class="font-mono text-sm font-bold text-white">{symbol}</span>
  {#if last > 0}
    <span class="font-mono text-sm tabular-nums text-white">${price(last)}</span>
    <span class="font-mono text-xs tabular-nums {change < 0 ? 'text-bad' : 'text-ok'}">{move(change)}</span>
  {/if}
  <div class="ml-auto flex gap-1" role="group" aria-label={T.range}>
    {#each RANGES as r (r.range)}
      <button type="button" aria-pressed={range === r.range} onclick={() => pick(r.range)}
        class="{BUTTON} {range === r.range ? 'border-neon-red bg-neon-red/15 text-white' : 'border-line text-white/60 hover:text-white'}">{T.ranges[r.range]}</button>
    {/each}
  </div>
</div>
<!-- The chart keeps its height while it loads or fails, so nothing under it moves. -->
<div class="relative mt-2 h-[clamp(10rem,28dvh,17rem)] tv:h-[clamp(16rem,32dvh,26rem)]">
  <div bind:this={el} class="absolute inset-0 {problem ? 'opacity-0' : ''}"></div>
  {#if problem || !chart}
    <p class="absolute inset-0 grid place-items-center px-4 text-center text-xs text-muted" role="status">
      {#if problem}
        {problem}
      {:else}
        <span class="flex items-center gap-1.5"><LoaderCircle class="spin size-3.5" aria-hidden="true" />{T.loading}</span>
      {/if}
    </p>
  {/if}
</div>
<p class="mt-1 text-[0.68rem] leading-snug text-muted">{T.note}</p>
