<script>
  /**
   * A card's backtest: its rules run over a year of daily prices for a symbol you pick, read out as what
   * $100 at risk on every trade would have made, with each trade as a bar and the running total as a line.
   * Trend and RSI cards also say whether their signal is on right now. In the demo only the recorded
   * symbols can be picked.
   */
  import strings from './strings.json';
  import { DEFAULT_SYMBOL, DEMO_SYMBOLS, loadCandles } from './strats-data.js';
  import { KIND_RSI, KIND_TREND, RSI_BUY, lastAverage, rsiSeries, runBacktest, summarize, trendOn } from './backtest.js';
  import { demoFirst } from '../lib/demo.js';
  import { pnl } from '../plays/play-format.js';

  /** @type {{ card: any }} */
  let { card } = $props();

  const T = strings.backtest;
  const STAKE = 100; // dollars at risk on every trade, for reading the results in dollars
  const WIDTH = 600;
  const HEIGHT = 120;
  const PAD = 6;
  const BAR_GAP = 1;
  const DECIMALS = 1;
  const SYMBOL_PATTERN = /^[A-Z0-9.^=-]{1,15}$/;
  const PCT = new Intl.NumberFormat(undefined, { style: 'percent', maximumFractionDigits: 0 });
  const SIGNED_PCT = new Intl.NumberFormat(undefined, { style: 'percent', maximumFractionDigits: 1, signDisplay: 'exceptZero' });

  const demo = demoFirst();
  let symbol = $state(DEFAULT_SYMBOL);
  let typed = $state(DEFAULT_SYMBOL);
  /** @type {{ t: number, c: number }[] | null} */
  let candles = $state.raw(null);
  let error = $state('');

  const result = $derived(candles ? runBacktest(card.backtest, candles) : null);
  const sum = $derived(result ? summarize(result) : null);
  /** The trades as bars and the running total as a line, both in dollars per $100 at risk. */
  const chart = $derived.by(() => {
    if (!sum?.n) return null;
    const rets = result.trades.map((t) => t.ret * STAKE);
    const totals = sum.curve.map((v) => v * STAKE);
    const top = Math.max(0, ...rets, ...totals);
    const bottom = Math.min(0, ...rets, ...totals);
    const span = top - bottom || 1;
    const y = (/** @type {number} */ v) => PAD + (1 - (v - bottom) / span) * (HEIGHT - PAD * 2);
    const w = WIDTH / rets.length;
    return {
      zero: y(0),
      bars: rets.map((r, i) => ({ x: i * w + BAR_GAP, w: Math.max(w - BAR_GAP * 2, 1), y: Math.min(y(r), y(0)), h: Math.abs(y(r) - y(0)), up: r >= 0 })),
      line: totals.map((v, i) => `${((i + 1) * w - w / 2).toFixed(DECIMALS)},${y(v).toFixed(DECIMALS)}`).join(' '),
    };
  });
  /** A trend or RSI card's signal at the last close. */
  const now = $derived.by(() => {
    if (!candles?.length || (card.backtest !== KIND_TREND && card.backtest !== KIND_RSI)) return '';
    const closes = candles.map((c) => c.c);
    const last = closes.length - 1;
    const W = strings.week;
    if (card.backtest === KIND_TREND) {
      const on = trendOn(closes, last);
      return `${W.signal.replace('{symbol}', symbol).replace('{state}', on ? W.signalOn : W.signalOff)} · ${W.trendNow.replace('{pct}', SIGNED_PCT.format(closes[last] / lastAverage(closes) - 1))}`;
    }
    const rsi = rsiSeries(closes)[last];
    return `${W.signal.replace('{symbol}', symbol).replace('{state}', rsi < RSI_BUY ? W.signalOn : W.signalOff)} · ${W.rsiNow.replace('{rsi}', rsi.toFixed(0))}`;
  });

  $effect(() => {
    if (!card.backtest) return;
    const request = new AbortController();
    const wanted = symbol;
    [candles, error] = [null, ''];
    loadCandles(wanted, request.signal)
      .then((c) => { candles = c; })
      .catch(() => { if (!request.signal.aborted) error = T.failed.replace('{symbol}', wanted); });
    return () => request.abort();
  });

  function test(/** @type {SubmitEvent} */ e) {
    e.preventDefault();
    const next = typed.trim().toUpperCase();
    if (SYMBOL_PATTERN.test(next)) symbol = next;
  }
</script>

{#if !card.backtest}
  <p class="text-sm leading-snug text-muted tv:text-lg">{T.none}</p>
{:else}
  <form class="flex flex-wrap items-center gap-2" onsubmit={test}>
    <label for="bt-symbol" class="text-xs text-muted tv:text-base">{T.symbol}</label>
    {#if demo}
      <select id="bt-symbol" bind:value={symbol} class="rounded-sm border border-line bg-card px-2 py-1.5 font-mono text-sm text-white focus-visible:border-neon-red focus-visible:outline-none tv:text-lg">
        {#each DEMO_SYMBOLS as s (s)}<option value={s}>{s}</option>{/each}
      </select>
    {:else}
      <input id="bt-symbol" bind:value={typed} autocomplete="off" spellcheck="false" maxlength="15"
        class="w-24 rounded-sm border border-line bg-card px-2 py-1.5 font-mono text-sm text-white uppercase focus-visible:border-neon-red focus-visible:outline-none tv:w-40 tv:text-lg" />
      <button type="submit" class="spring rounded-sm border border-line px-3 py-1.5 text-xs font-bold tracking-wider text-white/80 uppercase hover:bg-white/5 hover:text-white focus-visible:outline focus-visible:outline-offset-2 focus-visible:outline-neon-red tv:text-base">{T.run}</button>
    {/if}
  </form>

  {#if now}<p class="mt-2 text-sm font-semibold text-warn tv:text-lg">{now}</p>{/if}

  {#if error}
    <p class="mt-3 text-sm text-bad" role="status">{error}</p>
  {:else if !sum}
    <p class="mt-3 text-sm text-muted" role="status">{T.loading}</p>
  {:else}
    <dl class="mt-3 grid grid-cols-3 gap-x-3 gap-y-2 sm:grid-cols-6">
      <div><dt class="text-[0.62rem] font-bold tracking-wider text-muted uppercase tv:text-sm">{T.trades}</dt><dd class="font-mono text-lg font-bold tabular-nums tv:text-2xl">{sum.n}</dd></div>
      <div><dt class="text-[0.62rem] font-bold tracking-wider text-muted uppercase tv:text-sm">{T.winRate}</dt><dd class="font-mono text-lg font-bold tabular-nums tv:text-2xl">{PCT.format(sum.winRate)}</dd></div>
      <div><dt class="text-[0.62rem] font-bold tracking-wider text-muted uppercase tv:text-sm">{T.avg}</dt><dd class="font-mono text-lg font-bold tabular-nums tv:text-2xl {sum.avg < 0 ? 'text-bad' : 'text-ok'}">{pnl(sum.avg * STAKE)}</dd></div>
      <div><dt class="text-[0.62rem] font-bold tracking-wider text-muted uppercase tv:text-sm">{T.total}</dt><dd class="font-mono text-lg font-bold tabular-nums tv:text-2xl {sum.total < 0 ? 'text-bad' : 'text-ok'}">{pnl(sum.total * STAKE)}</dd></div>
      <div><dt class="text-[0.62rem] font-bold tracking-wider text-muted uppercase tv:text-sm">{T.best}</dt><dd class="font-mono text-sm font-bold text-ok tabular-nums tv:text-xl">{pnl(sum.best * STAKE)}</dd></div>
      <div><dt class="text-[0.62rem] font-bold tracking-wider text-muted uppercase tv:text-sm">{T.worst}</dt><dd class="font-mono text-sm font-bold text-bad tabular-nums tv:text-xl">{pnl(sum.worst * STAKE)}</dd></div>
    </dl>
    <p class="mt-1 text-[0.7rem] text-muted tv:text-sm">{T.per.replace('{stake}', String(STAKE))} · {T.hold} {symbol} {SIGNED_PCT.format(result.hold)}</p>

    {#if chart}
      <div class="relative mt-2 h-28 w-full overflow-hidden rounded-sm border border-line bg-card tv:h-44">
        <svg viewBox="0 0 {WIDTH} {HEIGHT}" preserveAspectRatio="none" class="absolute inset-0 size-full" role="img" aria-label={T.curve}>
          <line x1="0" x2={WIDTH} y1={chart.zero} y2={chart.zero} class="stroke-white/30" stroke-dasharray="4 4" vector-effect="non-scaling-stroke" />
          {#each chart.bars as b, i (i)}
            <rect x={b.x} y={b.y} width={b.w} height={b.h} class="bar {b.up ? 'fill-ok/60' : 'fill-bad/60'}" style:--i={i} style:transform-origin="0 {chart.zero}px" />
          {/each}
          <polyline points={chart.line} fill="none" class="total-line stroke-white" stroke-width="2" vector-effect="non-scaling-stroke" pathLength="1" />
        </svg>
      </div>
    {/if}
    <p class="mt-2 text-[0.7rem] leading-snug text-muted tv:text-sm">{result.options ? T.options : T.stocks}</p>
  {/if}
{/if}

<style>
  /* Each trade's bar grows from the zero line in turn, then the running total draws across them. */
  .bar {
    animation: bar-grow 360ms cubic-bezier(0.34, 1.3, 0.64, 1) both;
    animation-delay: calc(var(--i, 0) * 18ms);
  }
  @keyframes bar-grow {
    from {
      transform: scaleY(0);
    }
  }
  .total-line {
    stroke-dasharray: 1;
    animation: total-draw 1200ms cubic-bezier(0.22, 1, 0.36, 1) 300ms both;
  }
  @keyframes total-draw {
    from {
      stroke-dashoffset: 1;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .bar,
    .total-line {
      animation: none;
    }
  }
</style>
