<script>
  /**
   * The Plays page's profit and loss, across the top: the dollars every play's paper trade realized over a
   * period, and the plays behind them. Paper trading is part of every play, so there is no account to pick.
   * Pressing the figure walks the periods (today, this week,
   * this month, this year, all time); from tablet up the periods are also there to pick directly.
   * One row of one height at every size, so changing the period moves nothing.
   */
  import strings from './pnl.json';
  import { fill, usd } from './play-format.js';
  import { PERIODS, money, periodTotals, tone } from './pnl.js';

  /**
   * @type {{
   *   record: import('./pnl.js').Daily | null,
   *   period: string,
   *   now: number,
   *   onPeriod: (period: string) => void,
   * }} record: the paper record, null until it is read. now: the clock, so "today" rolls over at midnight in New York.
   */
  let { record, period, now, onPeriod } = $props();

  const CHIP = 'spring rounded-sm border px-2 py-0.5 text-[0.68rem] font-bold tracking-wider uppercase focus-visible:border-neon-red focus-visible:outline-none tv:px-3 tv:py-1.5 tv:text-base';
  const CHIP_ON = 'border-neon-red bg-white/5 text-white';
  const CHIP_OFF = 'border-line text-white/55 hover:text-white';
  const STAT = 'min-w-0 truncate font-mono text-[0.7rem] tabular-nums text-white/80 tv:text-base';

  const totals = $derived(record ? periodTotals(record, period, now) : null);
  const amount = $derived(totals ? money(totals.realized_usd) : strings.missing);
  const next = $derived(PERIODS[(PERIODS.indexOf(period) + 1) % PERIODS.length]);
</script>

<section aria-label={strings.label} data-tour="plays-pnl"
  class="mx-auto flex h-12 w-full max-w-7xl shrink-0 items-center gap-x-3 border-b border-line px-3 lg:gap-x-5 lg:px-4 xl:border-x short:h-9 ultrawide:max-w-none tv:h-20 tv:px-8">
  <button type="button" onclick={() => onPeriod(next)}
    aria-label={fill(strings.cycle, { period: strings.periods[period], amount })}
    class="spring flex min-w-0 shrink-0 items-baseline gap-2 rounded-sm px-1 focus-visible:outline focus-visible:outline-offset-2 focus-visible:outline-neon-red">
    {#key `${period}${amount}`}
      <span class="num-flash font-mono text-xl leading-none font-bold tabular-nums short:text-base tv:text-4xl {totals ? tone(totals.realized_usd) : 'text-muted'}">{amount}</span>
    {/key}
    <span class="text-[0.68rem] font-bold tracking-wider text-muted uppercase md:hidden tv:text-base">{strings.periods[period]}</span>
  </button>

  <div role="radiogroup" aria-label={strings.period} class="hidden shrink-0 gap-1 md:flex">
    {#each PERIODS as p (p)}
      <button type="button" role="radio" aria-checked={period === p} title={strings.periods[p]} onclick={() => onPeriod(p)}
        class="{CHIP} {period === p ? CHIP_ON : CHIP_OFF}">{strings.periodsShort[p]}</button>
    {/each}
  </div>

  {#if totals && record}
    <p class="{STAT} ml-auto max-sm:hidden">{strings.closed} {totals.closed} · {fill(strings.record, { wins: totals.wins, losses: totals.losses })}</p>
    <p class="{STAT} max-sm:ml-auto">{strings.open} {record.open.length}<span class="max-lg:hidden"> · {fill(strings.atWork, { cost: usd(record.open_cost_usd) })}</span></p>
  {:else}
    <p class="min-w-0 flex-1 truncate text-xs text-muted tv:text-base" role="status">{strings.loading}</p>
  {/if}
</section>
