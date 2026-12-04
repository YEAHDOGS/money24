<script>
  /**
   * One play in the list: status, the DOGS odds, what the stock needs to do by when, what it can
   * make and lose, and how many rules it is failing or broke on its way to the desk.
   */
  import strings from './strings.json';
  import { entryLine, fill, needsLine, failing, pct, pnl, usd, realized } from './play-format.js';
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert';
  import PlaySchedule from './PlaySchedule.svelte';

  /** @type {{ item: import('./plays-client.svelte.js').Item, selected: boolean, onPick: () => void }} */
  let { item, selected, onPick } = $props();

  const STATUS_CLASS = { draft: 'border-line text-white/70', armed: 'border-paper text-paper', closed: 'border-muted text-muted' };

  const RISK_CLASS = { low: 'border-ok/60 text-ok', medium: 'border-paper/70 text-paper', high: 'border-bad/70 text-bad' };

  const play = $derived(item.play);
  const report = $derived(item.report);
  const fails = $derived(failing(report));
  const broke = $derived(play.broke_rules?.length ?? 0);
  const made = $derived(realized(play));
  const STATUS_ACTIVE = 'armed'; // trading right now
  const entry = $derived(entryLine(play));
  const showMade = $derived(play.status !== 'draft' && (play.result || play.fills?.length));
</script>

<button type="button" onclick={onPick} aria-pressed={selected}
  class="spring relative grid w-full grid-cols-[minmax(0,1fr)_auto] gap-x-3 gap-y-1 px-3 py-3 text-left hover:bg-white/3 focus-visible:bg-white/5 focus-visible:outline-none lg:px-4 {selected ? 'bg-white/5' : play.status === STATUS_ACTIVE ? 'bg-paper/8' : ''}">
  {#if selected}<span class="absolute inset-y-0 left-0 w-0.5 bg-neon-red" aria-hidden="true"></span>{/if}
  {#if play.status === STATUS_ACTIVE}<span class="absolute inset-y-0 right-0 w-1 bg-paper" aria-hidden="true"></span>{/if}
  <span class="flex min-w-0 items-center gap-2">
    {#if play.status === STATUS_ACTIVE}<span class="relative size-2 shrink-0 rounded-full bg-paper text-paper live-dot" title={strings.card.active}></span>{/if}
    <span class="truncate font-mono text-sm font-bold text-white">{play.title}</span>
    <span class="shrink-0 rounded-sm border px-1.5 py-px text-[0.6rem] font-bold uppercase tracking-wider {STATUS_CLASS[play.status] ?? STATUS_CLASS.draft}">{strings.playStatus[play.status] ?? play.status}</span>
  </span>
  <span class="text-right font-mono text-sm font-bold tabular-nums text-neon-red" title={strings.card.odds}>
    {report.odds.dogs_pct ? pct(report.odds.dogs_pct) : '—'}
  </span>
  <span class="col-span-2 truncate font-mono text-xs tabular-nums text-white/80">{needsLine(play, report) || '—'}</span>
  <div class="col-span-2"><PlaySchedule {play} compact /></div>
  <span class="col-span-2 flex flex-wrap items-center gap-x-3 gap-y-0.5 font-mono text-[0.7rem] tabular-nums">
    {#if showMade}
      <span class={made < 0 ? 'text-bad' : 'text-ok'}>{pnl(made)}{play.result ? '' : ' …'}</span>
    {/if}
    {#if entry}<span class={play.entry_order?.lapsed ? 'text-muted' : 'text-warn'} title={play.entry_order?.why}>{entry}</span>{/if}
    <span class="text-ok">{strings.card.maxProfit} +{usd(report.payoff.max_profit_usd)}</span>
    <span class="text-bad">{strings.card.plannedLoss} −{usd(report.payoff.planned_loss_usd)}</span>
    {#if play.stake}
      <span class="rounded-sm border px-1.5 text-[0.62rem] font-bold tracking-wider whitespace-nowrap uppercase {RISK_CLASS[play.stake.risk] ?? RISK_CLASS.high}"
        title={fill(strings.card.riskNote, { pct: pct(play.stake.pct_of_account) })}>{strings.card.risk[play.stake.risk] ?? play.stake.risk} · {pct(play.stake.pct_of_account)}</span>
    {/if}
    {#if play.found_by}<span class="rounded-sm border border-neon-red/60 px-1.5 text-[0.62rem] font-bold tracking-wider text-neon-red uppercase" title={strings.card.foundNote}>{strings.card.found}</span>{/if}
    {#if play.category}<span class="truncate rounded-sm bg-white/8 px-1.5 text-[0.62rem] font-bold tracking-wider text-white/80 uppercase">{play.category}</span>{/if}
    {#if broke || fails.blocks}
      <span class="flex items-center gap-1 text-warn">
        <TriangleAlert class="size-3" aria-hidden="true" />
        {broke ? `${broke} ${broke === 1 ? strings.card.ruleBroken : strings.card.rulesBroken}` : `${fails.blocks} ${fails.blocks === 1 ? strings.card.ruleFailing : strings.card.rulesFailing}`}
      </span>
    {/if}
  </span>
</button>
