<script>
  /**
   * What a play does with the account's money, in plain words and in order: what goes out to get in and
   * how, what comes back at each exit after fees, what comes back at the stop, the time exit, when the
   * sale money settles, and the tax on a gain. With figures=true it is the four numbers at the top of a
   * play instead: in, back if it works, could make, could lose, each with a line on when and on what. Every dollar is the engine's
   * (engine/plays/money_plan.go); this only says it.
   */
  import strings from './strings.json';
  import { fill, pnl, price, units, usd } from './play-format.js';
  import { figureNotes } from './play-header.js';

  /** @type {{ item: import('./plays-client.svelte.js').Item, figures?: boolean, now?: number }} */
  let { item, figures = false, now = Date.now() } = $props();

  const T = strings.plan;
  const MARKET_ZONE = 'America/New_York';
  const WHEN = new Intl.DateTimeFormat(undefined, { timeZone: MARKET_ZONE, weekday: 'short', month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit', timeZoneName: 'short' });
  const KIND_FILLED = 'filled';
  const KIND_TIME = 'time';
  const UNIT_CONTRACT = 'contract';
  const EXIT_RUNNER = 'runner';
  const EXIT_RUNNER_OPEN = 'runner_open';
  const TONE = { out: 'text-white', back: 'text-paper', gain: 'text-ok', loss: 'text-bad' };

  const plan = $derived(item.report.plan);
  const notes = $derived(figures && plan ? figureNotes(item, now) : null);
  const play = $derived(item.play);
  const when = (/** @type {string} */ iso) => (Date.parse(iso) > 0 ? WHEN.format(Date.parse(iso)) : T.noTime);
  /** "2 contracts", "1 share", "0.144 coins". */
  const count = (/** @type {number} */ qty) => `${units(qty)} ${T.units[plan.unit]?.[qty === 1 ? 0 : 1] ?? plan.unit}`;

  /** The plan as sentences, each with its kind for a mark and a color. */
  const lines = $derived.by(() => {
    if (!plan) return [];
    const base = { qty: count(plan.qty), title: play.title, price: `$${price(plan.entry_price)}`, in: usd(plan.in_usd) };
    const out = [];
    const entry = plan.entry_kind === KIND_FILLED ? T.entryFilled : plan.entry_kind === KIND_TIME ? T.entryTime : T.entryLimit;
    out.push({ kind: 'out', text: fill(entry, { ...base, when: when(plan.entry_at) }) });
    if (plan.entry_kind !== KIND_FILLED && plan.entry_until) out.push({ kind: 'note', text: fill(T.entryLapse, { when: when(plan.entry_until) }) });
    if (plan.unit === UNIT_CONTRACT) out.push({ kind: 'note', text: T.contractSize });
    for (const e of plan.exits) {
      const template = e.kind === EXIT_RUNNER ? T.runner : e.kind === EXIT_RUNNER_OPEN ? T.runnerOpen : T.exit;
      out.push({ kind: 'back', text: fill(template, { n: e.n, qty: count(e.qty), price: `$${price(e.price)}`, net: usd(e.net_usd), fees: usd(e.fees_usd) }) });
    }
    out.push({ kind: 'loss', text: fill(T.stop, { price: `$${price(plan.stop.price)}`, net: usd(plan.stop.net_usd), loss: usd(plan.loss_usd) }) });
    if (plan.exit_by) out.push({ kind: 'note', text: fill(T.timeExit, { when: when(plan.exit_by) }) });
    out.push({ kind: 'note', text: plan.settle_at ? fill(T.settle, { when: when(plan.settle_at) }) : T.settleNow });
    out.push({ kind: 'gain', text: fill(T.tax, { back: usd(plan.back_usd), gain: usd(plan.gain_usd), tax: usd(plan.tax_usd), pct: plan.tax_pct, keep: usd(plan.keep_usd) }) });
    out.push({ kind: 'loss', text: fill(T.worst, { worst: usd(plan.worst_usd) }) });
    return out;
  });
  const MARK = { out: '−', back: '+', gain: '+', loss: '!', note: '·' };
  const LINE_TONE = { out: 'text-white', back: 'text-paper', gain: 'text-ok', loss: 'text-bad', note: 'text-white/70' };
</script>

{#if plan}
  {#if figures}
    <dl class="grid grid-cols-2 gap-x-4 gap-y-2 @3xl:grid-cols-4">
      {#each [['in', plan.in_usd, 'out', usd], ['back', plan.back_usd, 'back', usd], ['gain', plan.gain_usd, 'gain', pnl], ['loss', -plan.loss_usd, 'loss', pnl]] as [key, value, tone, format] (key)}
        <div class="min-w-0 rounded-sm border border-line bg-card px-2.5 py-2">
          <dt class="truncate text-[0.62rem] font-bold tracking-wider text-muted uppercase tv:text-sm">{T.figures[key]}</dt>
          <dd class="truncate font-mono text-lg font-bold tabular-nums tv:text-3xl {TONE[tone]}">{format(value)}</dd>
          {#if notes?.[key]}<dd class="mt-0.5 text-[0.68rem] leading-snug text-white/65 tv:text-sm">{notes[key]}</dd>{/if}
        </div>
      {/each}
    </dl>
    <p class="mt-1.5 text-[0.7rem] leading-snug text-muted tv:text-sm">{fill(T.figuresNote, { worst: usd(plan.worst_usd) })}</p>
  {:else}
    <ul class="grid gap-1.5">
      {#each lines as l, i (i)}
        <li class="grid grid-cols-[1rem_minmax(0,1fr)] text-sm leading-snug tabular-nums tv:text-xl {LINE_TONE[l.kind]}">
          <span aria-hidden="true" class="font-mono text-xs leading-5 font-bold">{MARK[l.kind]}</span>
          <span>{l.text}</span>
        </li>
      {/each}
    </ul>
    <p class="mt-2 text-[0.7rem] leading-snug text-muted tv:text-sm">{plan.fees_included ? T.feesCoin : T.feesNote}</p>
  {/if}
{/if}
