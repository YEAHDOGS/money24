<script>
  import { onMount } from 'svelte';
  import RefreshCw from '@lucide/svelte/icons/refresh-cw';
  import ChevronDown from '@lucide/svelte/icons/chevron-down';
  import AppHeader from '../lib/AppHeader.svelte';
  import AppFooter from '../lib/AppFooter.svelte';
  import { demoFirst, DEMO_STATUS } from '../lib/demo.js';
  import { fill, usd } from '../plays/play-format.js';
  import { dayName, describe, money, readDaily, shortDay, tone } from './model.js';
  import strings from './strings.json';

  const PAGE = 'daily';
  const CONNECTING = 'connecting';
  const LIVE = 'live';
  const OFFLINE = 'offline';
  const STAGGER_MAX = 12;
  const LABEL = 'block text-xs font-semibold text-muted tv:text-base';
  const FIGURE = 'font-mono font-bold tabular-nums';
  const AMOUNT = `${FIGURE} text-right`;
  const NOTE = 'text-xs leading-snug text-muted tv:text-base';
  const PAD = 'px-3 lg:px-5 tv:px-8';
  const ROW = 'grid min-w-0 grid-cols-[minmax(0,1fr)_auto] items-baseline gap-x-3 gap-y-0.5';

  let record = $state.raw(null);
  let status = $state(CONNECTING);
  let busy = $state(false);
  let request;

  async function refresh() {
    if (busy) return;
    busy = true;
    request = new AbortController();
    const signal = request.signal;
    try {
      record = await readDaily(signal);
      status = LIVE;
    } catch {
      if (!signal.aborted) status = OFFLINE;
    } finally {
      busy = false;
    }
  }

  onMount(() => {
    if (demoFirst()) {
      status = DEMO_STATUS;
    } else {
      refresh();
    }
    return () => request?.abort();
  });
</script>

<svelte:head><title>Money 24 {strings.title}</title></svelte:head>

<div class="flex h-dvh min-w-0 flex-col">
  <AppHeader page={PAGE} {status} />
  <main class="mx-auto flex min-h-0 w-full max-w-7xl flex-1 flex-col xl:border-x xl:border-line ultrawide:max-w-none">
    <header class="flex shrink-0 items-center justify-between gap-3 border-b border-line {PAD} py-2 lg:py-3 tv:py-5">
      <div class="flex min-w-0 flex-wrap items-baseline gap-x-3 gap-y-0.5">
        <h1 class="text-xl leading-tight font-extrabold tracking-tight sm:text-2xl tv:text-4xl">{strings.title}</h1>
        <span class="text-xs font-semibold text-paper tv:text-lg">{strings.paper}</span>
      </div>
      {#if status !== DEMO_STATUS}
        <button type="button" onclick={refresh} aria-disabled={busy}
          class="spring flex min-h-9 shrink-0 items-center gap-2 rounded-sm border border-line px-2.5 text-xs font-semibold hover:border-muted focus-visible:outline focus-visible:outline-offset-2 focus-visible:outline-neon-red aria-disabled:text-muted tv:min-h-12 tv:text-lg">
          <RefreshCw class="size-3.5 motion-safe:aria-disabled:animate-spin tv:size-5" aria-hidden="true" />
          {strings.refresh}
        </button>
      {/if}
    </header>

    {#if record}
      <!-- A narrow phone gives the total its own line, so a long figure never runs into the next one. -->
      <dl class="grid shrink-0 grid-cols-2 gap-x-3 gap-y-1 border-b border-line {PAD} py-2 sm:grid-cols-[minmax(0,1.3fr)_minmax(0,1fr)_minmax(0,1fr)] landscape-phone:py-1 tv:py-5">
        <div class="col-span-2 flex min-w-0 flex-wrap items-baseline justify-between gap-x-3 sm:col-span-1 sm:block">
          <dt class={LABEL}>{strings.total}</dt>
          <dd class="{FIGURE} text-xl sm:text-3xl landscape-phone:text-lg tv:text-5xl {tone(record.realized_usd)}">{money(record.realized_usd)}</dd>
        </div>
        <div class="min-w-0">
          <dt class={LABEL}>{strings.closed}</dt>
          <dd class="{FIGURE} text-xl sm:text-3xl landscape-phone:text-lg tv:text-5xl">{record.closed}</dd>
          <dd class={NOTE}>{fill(strings.record, { wins: record.wins, losses: record.losses })}</dd>
        </div>
        <div class="min-w-0">
          <dt class={LABEL}>{strings.open}</dt>
          <dd class="{FIGURE} text-xl sm:text-3xl landscape-phone:text-lg tv:text-5xl">{record.open.length}</dd>
          <dd class={NOTE}>{fill(strings.atWork, { cost: usd(record.open_cost_usd) })}</dd>
        </div>
      </dl>
    {/if}

    <!-- svelte-ignore a11y_no_noninteractive_tabindex (the day list needs keyboard scrolling on older browsers) -->
    <section tabindex="0" aria-label={strings.list}
      class="list-scroll min-h-0 flex-1 overflow-x-hidden overflow-y-auto overscroll-contain focus-visible:outline focus-visible:-outline-offset-2 focus-visible:outline-neon-red">
      {#if status === OFFLINE || !record}
        <p role="status" class="{PAD} py-3 text-sm tv:text-lg {status === OFFLINE ? 'text-warn' : 'text-muted'}">
          {status === DEMO_STATUS ? strings.demo : status === OFFLINE ? (record ? strings.stale : strings.offline) : strings.loading}
        </p>
      {/if}

      {#if record}
        {#if record.open.length}
          <h2 class="border-b border-line {PAD} pt-3 pb-1 text-xs font-bold tracking-wider text-paper uppercase tv:text-base">{strings.openNow}</h2>
          <ul>
            {#each record.open as play, i (play.id)}
              <li class="cal-rise {ROW} border-b border-line {PAD} py-2" style:--i={Math.min(i, STAGGER_MAX)}>
                <span class="text-sm font-semibold break-words tv:text-xl">{play.title}</span>
                <span class="{AMOUNT} text-sm tv:text-xl {tone(play.pnl_usd)}">{money(play.pnl_usd)}</span>
                <span class={NOTE}>{fill(strings.openLine, { day: shortDay(play.opened_at), cost: usd(play.cost_usd) })}</span>
                <span class="{NOTE} text-right">{strings.soFar}</span>
              </li>
            {/each}
          </ul>
        {/if}

        <ul>
          {#each record.days as day, i (day.date)}
            <li class="cal-rise border-b border-line" style:--i={Math.min(i, STAGGER_MAX)}>
              <details class="group" open={i === 0}>
                <summary class="spring {ROW} cursor-pointer list-none {PAD} py-2.5 hover:bg-white/5 [&::-webkit-details-marker]:hidden focus-visible:outline focus-visible:-outline-offset-2 focus-visible:outline-neon-red">
                  <span class="flex min-w-0 items-center gap-1.5 text-base font-bold tv:text-2xl">
                    <ChevronDown class="size-4 shrink-0 text-muted transition-transform duration-150 group-open:rotate-180 tv:size-6" aria-hidden="true" />
                    {dayName(day.date)}
                  </span>
                  <span class="{AMOUNT} text-base tv:text-2xl {tone(day.realized_usd)}">{money(day.realized_usd)}</span>
                  <span class={NOTE}>{fill(strings.dayLine, { opened: day.opened, closed: day.closed, wins: day.wins, losses: day.losses })}</span>
                  <span class="{NOTE} text-right tabular-nums">{strings.running} {money(day.running_usd)}</span>
                </summary>
                <ul class="border-t border-line">
                  {#each day.plays as play (play.id)}
                    <li class="{ROW} {PAD} py-2 pl-6 lg:pl-9 tv:pl-14">
                      <span class="text-sm font-semibold break-words tv:text-xl">{play.title}</span>
                      <span class="{AMOUNT} text-sm tv:text-xl {tone(play.pnl_usd)}">{play.closed || play.sold ? money(play.pnl_usd) : strings.missing}</span>
                      <span class="{NOTE} col-span-2">{describe(play)}</span>
                    </li>
                  {/each}
                </ul>
              </details>
            </li>
          {:else}
            <li class="{PAD} py-3 text-sm text-muted tv:text-lg">{strings.empty}</li>
          {/each}
        </ul>
        <p class="{PAD} py-3 {NOTE}">{strings.days}</p>
      {/if}
    </section>
  </main>
  <AppFooter />
</div>
