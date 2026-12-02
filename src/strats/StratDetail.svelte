<script>
  /**
   * An opened card: everything about one strategy, top to bottom. What it is in plain words, its stats,
   * how it pays (the payoff explorer for option structures, a step-by-step strip for the rest), when it
   * wins and loses, where it could play this week, its backtest, its live paper record, and where to read
   * more. Sections rise in one after another when a card opens.
   */
  import strings from './strings.json';
  import PayoffExplorer from './PayoffExplorer.svelte';
  import Storyboard from './Storyboard.svelte';
  import BacktestPanel from './BacktestPanel.svelte';
  import CardArt from './CardArt.svelte';
  import { rarityOf, suitOf } from './suits.js';
  import { demoHref } from '../lib/demo.js';
  import { pnl } from '../plays/play-format.js';
  import ArrowLeft from '@lucide/svelte/icons/arrow-left';
  import ExternalLink from '@lucide/svelte/icons/external-link';
  import Gem from '@lucide/svelte/icons/gem';
  import TrendingUp from '@lucide/svelte/icons/trending-up';
  import TrendingDown from '@lucide/svelte/icons/trending-down';
  import CalendarDays from '@lucide/svelte/icons/calendar-days';
  import Zap from '@lucide/svelte/icons/zap';
  import Quote from '@lucide/svelte/icons/quote';
  import Activity from '@lucide/svelte/icons/activity';

  /**
   * @type {{ card: any, rows: any[], chances: import('./strats-data.js').Chance[], offline: boolean, onback?: () => void }}
   * rows: the paper records of the desk strategies this card stands for. onback: shown on phones, back to the deck.
   */
  let { card, rows, chances, offline, onback } = $props();

  const D = strings.detail;
  const R = strings.record;
  const HEADING = 'mb-2 text-[0.62rem] font-bold tracking-[0.2em] text-muted uppercase tv:text-sm';
  const SECTION = 'rise border-b border-line px-4 py-4 lg:px-6 tv:px-8 tv:py-6';
  const STATS = ['risk', 'reward', 'skill'];
  const STAT_COLOR = { risk: 'bg-bad', reward: 'bg-ok', skill: 'bg-warn' };
  const PIPS = [1, 2, 3, 4, 5];
  const ROWS_SHOWN = 6; // a desk with many sources (the callers) lists this many, busiest first
  const VERDICT_TONE = { passes: 'text-ok', promising: 'text-paper', losing: 'text-bad', 'not enough data': 'text-warn' };
  const CHANCE_ICON = { earnings: CalendarDays, macro: CalendarDays, quiet: CalendarDays, plays: Zap, desk: Activity };
  const PCT = new Intl.NumberFormat(undefined, { style: 'percent', maximumFractionDigits: 1, signDisplay: 'exceptZero' });
  const RATE = new Intl.NumberFormat(undefined, { style: 'percent', maximumFractionDigits: 0 });

  const suit = $derived(suitOf(card.suit));
  const rarity = $derived(rarityOf(card.rarity));
  const Icon = $derived(suit.icon);
  const shownRows = $derived([...rows].sort((a, b) => b.settled - a.settled).slice(0, ROWS_SHOWN));
</script>

<article class="list-scroll min-h-0 flex-1 overflow-x-hidden overflow-y-auto [scrollbar-gutter:stable]" aria-labelledby="strat-name">
  <!-- HERO: the card's name, kind and stats -->
  <header class="{SECTION} relative overflow-hidden" style="--i:0">
    {#if onback}
      <button type="button" onclick={onback} class="spring mb-3 flex items-center gap-1.5 text-xs font-bold tracking-wider text-white/70 uppercase hover:text-white focus-visible:outline focus-visible:outline-offset-2 focus-visible:outline-neon-red">
        <ArrowLeft class="size-4" aria-hidden="true" />{D.back}
      </button>
    {/if}
    <div class="flex items-start gap-4">
      <div class="hidden h-24 w-36 shrink-0 overflow-hidden rounded-md border-2 sm:block tv:h-40 tv:w-60 {rarity.border}"><CardArt {card} /></div>
      <div class="min-w-0 flex-1">
        <p class="flex flex-wrap items-center gap-x-2 gap-y-1 text-[0.65rem] font-bold tracking-[0.16em] uppercase tv:text-base">
          <span class="flex items-center gap-1 {suit.text}"><Icon class="size-3.5 tv:size-5" aria-hidden="true" />{strings.suits[card.suit] ?? card.suit}</span>
          <span class="text-muted">·</span>
          <span class="text-muted">{strings.markets[card.market] ?? card.market}</span>
          <span class="flex items-center gap-1 {rarity.gem}"><Gem class="size-3.5 tv:size-5" aria-hidden="true" />{strings.rarities[card.rarity]}</span>
        </p>
        <h2 id="strat-name" class="mt-1 text-2xl leading-tight font-extrabold tracking-tight text-white sm:text-3xl tv:text-5xl">{card.name}</h2>
        <p class="mt-1 text-base leading-snug text-white/85 tv:text-2xl">{card.tagline}</p>
      </div>
    </div>
    <dl class="mt-4 grid grid-cols-3 gap-3 tv:gap-6">
      {#each STATS as stat, s (stat)}
        <div>
          <dt class="text-[0.62rem] font-bold tracking-wider text-muted uppercase tv:text-sm">{strings.stats[stat]}</dt>
          <dd class="mt-1 flex gap-1" aria-label="{card.stats[stat]} / 5">
            {#each PIPS as p (p)}
              <span class="h-2 flex-1 overflow-hidden rounded-full bg-white/10 tv:h-3"><span class="pip block size-full {p <= card.stats[stat] ? STAT_COLOR[stat] : ''}" style:--p={s * PIPS.length + p}></span></span>
            {/each}
          </dd>
        </div>
      {/each}
    </dl>
    {#if card.hold}<p class="mt-2 text-xs text-muted tv:text-base">{D.hold}: <span class="text-white/85">{card.hold}</span></p>{/if}
  </header>

  {#if card.movie}
    <section class="{SECTION}" style="--i:1" aria-labelledby="strat-movie">
      <h3 id="strat-movie" class={HEADING}>{D.movie}</h3>
      <blockquote class="flex gap-3 text-lg leading-snug font-semibold text-white italic tv:text-3xl">
        <Quote class="mt-1 size-5 shrink-0 {suit.text} tv:size-8" aria-hidden="true" />{card.movie}
      </blockquote>
    </section>
  {/if}

  <section class="{SECTION}" style="--i:2" aria-labelledby="strat-how">
    <h3 id="strat-how" class={HEADING}>{card.structure ? D.payoff : D.story}</h3>
    {#if card.structure}
      <PayoffExplorer {card} />
      <ol class="mt-4 grid gap-2">
        {#each card.steps as step, i (i)}
          <li class="grid grid-cols-[1.75rem_minmax(0,1fr)] items-baseline gap-2 text-sm leading-snug tv:text-xl">
            <span class="grid size-6 place-items-center rounded-full border font-mono text-xs font-bold {suit.border} {suit.text} tv:size-9 tv:text-base">{i + 1}</span>{step}
          </li>
        {/each}
      </ol>
    {:else}
      <Storyboard {card} />
    {/if}
    {#if card.wins || card.loses}
      <div class="mt-4 grid gap-2 sm:grid-cols-2">
        <div class="rounded-sm border border-ok/40 bg-ok/8 px-3 py-2.5">
          <p class="flex items-center gap-1.5 text-xs font-bold tracking-wider text-ok uppercase tv:text-base"><TrendingUp class="size-4" aria-hidden="true" />{D.wins}</p>
          <p class="mt-1 text-sm leading-snug text-white/90 tv:text-xl">{card.wins}</p>
        </div>
        <div class="rounded-sm border border-bad/40 bg-bad/8 px-3 py-2.5">
          <p class="flex items-center gap-1.5 text-xs font-bold tracking-wider text-bad uppercase tv:text-base"><TrendingDown class="size-4" aria-hidden="true" />{D.loses}</p>
          <p class="mt-1 text-sm leading-snug text-white/90 tv:text-xl">{card.loses}</p>
        </div>
      </div>
    {/if}
  </section>

  <section class="{SECTION}" style="--i:3" aria-labelledby="strat-week">
    <h3 id="strat-week" class={HEADING}>{D.week}</h3>
    {#if chances.length}
      <ul class="grid gap-1.5">
        {#each chances as c, i (c.kind + c.text + i)}
          {@const ChanceIcon = CHANCE_ICON[c.kind] ?? CalendarDays}
          <li class="chance flex items-start gap-2.5 rounded-sm border border-line bg-card px-3 py-2" style:--i={i}>
            <ChanceIcon class="mt-0.5 size-4 shrink-0 {c.kind === 'plays' ? 'text-neon-red' : c.kind === 'avoid' ? 'text-warn' : suit.text}" aria-hidden="true" />
            <span class="min-w-0 flex-1">
              {#if c.href}
                <a href={c.href.startsWith('http') ? c.href : demoHref(c.href)} target={c.href.startsWith('http') ? '_blank' : undefined} rel={c.href.startsWith('http') ? 'noopener noreferrer' : undefined}
                  class="spring text-sm font-semibold text-white underline decoration-white/25 underline-offset-4 hover:decoration-neon-red focus-visible:outline focus-visible:outline-offset-2 focus-visible:outline-neon-red tv:text-xl">{c.text}</a>
              {:else}
                <span class="text-sm font-semibold text-white tv:text-xl">{c.text}</span>
              {/if}
              {#if c.why}<span class="block text-xs leading-snug text-muted tv:text-base">{c.why}</span>{/if}
            </span>
          </li>
        {/each}
      </ul>
    {:else}
      <p class="text-sm text-muted tv:text-lg">{offline ? strings.offline : strings.week.none}</p>
    {/if}
  </section>

  <section class="{SECTION}" style="--i:4" aria-labelledby="strat-test">
    <h3 id="strat-test" class={HEADING}>{D.backtest}</h3>
    {#key card.id}<BacktestPanel {card} />{/key}
  </section>

  <section class="{SECTION}" style="--i:5" aria-labelledby="strat-record">
    <h3 id="strat-record" class={HEADING}>{D.record}</h3>
    {#if shownRows.length}
      <ul class="grid gap-2">
        {#each shownRows as row (row.desk + row.id)}
          <li class="rounded-sm border border-line px-3 py-2.5">
            <p class="flex flex-wrap items-baseline justify-between gap-x-3">
              <span class="text-sm font-bold text-white tv:text-xl">{row.name}</span>
              <span class="text-xs font-bold {VERDICT_TONE[row.verdict] ?? 'text-muted'} tv:text-base">{strings.verdicts[row.verdict] ?? row.verdict}</span>
            </p>
            <dl class="mt-1.5 grid grid-cols-4 gap-2 font-mono text-xs tabular-nums tv:text-lg">
              <div><dt class="font-sans text-[0.6rem] tracking-wider text-muted uppercase tv:text-xs">{R.settled}</dt><dd>{row.settled}</dd></div>
              <div><dt class="font-sans text-[0.6rem] tracking-wider text-muted uppercase tv:text-xs">{R.winRate}</dt><dd>{row.win_rate == null ? strings.missing : RATE.format(row.win_rate)}</dd></div>
              <div><dt class="font-sans text-[0.6rem] tracking-wider text-muted uppercase tv:text-xs">{R.mean}</dt><dd class={row.mean_return < 0 ? 'text-bad' : row.mean_return > 0 ? 'text-ok' : ''}>{row.mean_return == null ? strings.missing : PCT.format(row.mean_return)}</dd></div>
              <div><dt class="font-sans text-[0.6rem] tracking-wider text-muted uppercase tv:text-xs">{R.pnl}</dt><dd class={row.realized_pnl_usd < 0 ? 'text-bad' : row.realized_pnl_usd > 0 ? 'text-ok' : ''}>{pnl(row.realized_pnl_usd)}</dd></div>
            </dl>
            <p class="mt-1 text-[0.7rem] leading-snug text-muted tv:text-sm">{R.state}: {row.state} · {row.reason}</p>
          </li>
        {/each}
      </ul>
      {#if rows.length > shownRows.length}<p class="mt-1.5 text-xs text-muted">{R.more.replace('{n}', String(rows.length - shownRows.length))}</p>{/if}
      <p class="mt-2 text-[0.7rem] leading-snug text-muted tv:text-sm">{R.gate}</p>
    {:else}
      <p class="text-sm text-muted tv:text-lg">{offline ? strings.offline : R.none}</p>
    {/if}
  </section>

  {#if card.sources.length}
    <section class="{SECTION} border-b-0" style="--i:6" aria-labelledby="strat-sources">
      <h3 id="strat-sources" class={HEADING}>{D.sources}</h3>
      <ul class="grid gap-1">
        {#each card.sources as s (s.url + s.label)}
          <li>
            <a href={s.url} target="_blank" rel="noopener noreferrer"
              class="spring group flex items-start gap-2.5 rounded-sm px-2 py-1.5 hover:bg-white/5 focus-visible:bg-white/5 focus-visible:outline-none">
              <span class="mt-0.5 shrink-0 rounded-sm border border-line px-1 text-[0.58rem] font-bold tracking-wider text-muted uppercase tv:text-xs">{D.kinds[s.kind] ?? s.kind}</span>
              <span class="min-w-0 flex-1 text-sm leading-snug text-white/90 group-hover:text-white tv:text-lg">{s.label}</span>
              <ExternalLink class="mt-0.5 size-3.5 shrink-0 text-muted" aria-hidden="true" />
            </a>
          </li>
        {/each}
      </ul>
    </section>
  {/if}
</article>

<style>
  /* An opened card's sections rise in one after another. */
  .rise {
    animation: rise 380ms cubic-bezier(0.22, 1, 0.36, 1) both;
    animation-delay: calc(var(--i, 0) * 55ms);
  }
  @keyframes rise {
    from {
      opacity: 0;
      transform: translateY(10px);
    }
  }
  /* Stat pips fill one by one, like a health bar. */
  .pip {
    transform-origin: left center;
    animation: pip-fill 260ms ease-out both;
    animation-delay: calc(150ms + var(--p, 0) * 35ms);
  }
  @keyframes pip-fill {
    from {
      transform: scaleX(0);
    }
  }
  .chance {
    animation: rise 320ms cubic-bezier(0.22, 1, 0.36, 1) both;
    animation-delay: calc(200ms + var(--i, 0) * 40ms);
  }
  @media (prefers-reduced-motion: reduce) {
    .rise,
    .pip,
    .chance {
      animation: none;
    }
  }
</style>
