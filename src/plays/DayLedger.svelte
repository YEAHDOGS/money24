<script>
  /**
   * The plays by day, in the list pane: what is open now, then each New York day with the dollars it
   * realized and the plays that moved on it. A press on a play opens it in the detail pane.
   */
  import ChevronDown from '@lucide/svelte/icons/chevron-down';
  import strings from './pnl.json';
  import { fill, usd } from './play-format.js';
  import { dayName, describe, money, shortDay, tone } from './pnl.js';

  /** @type {{ record: import('./pnl.js').Daily | null, offline: boolean, selectedId: string, onPick: (id: string) => void }} */
  let { record, offline, selectedId, onPick } = $props();

  const STAGGER_MAX = 12;
  const FIGURE = 'font-mono font-bold tabular-nums text-right';
  const NOTE = 'text-xs leading-snug text-muted tv:text-base';
  const PAD = 'px-3 lg:px-4';
  const ROW = 'grid min-w-0 grid-cols-[minmax(0,1fr)_auto] items-baseline gap-x-3 gap-y-0.5';
  const PLAY = `spring ${ROW} w-full text-left hover:bg-white/3 focus-visible:bg-white/5 focus-visible:outline-none`;
</script>

<div class="list-scroll min-h-0 flex-1 overflow-x-hidden overflow-y-auto [scrollbar-gutter:stable]" aria-label={strings.list}>
  {#if !record}
    <p role="status" class="{PAD} py-10 text-sm {offline ? 'text-bad' : 'text-muted'}">{offline ? strings.offline : strings.loading}</p>
  {:else}
    {#if record.open.length}
      <h3 class="border-b border-line {PAD} pt-3 pb-1 text-xs font-bold tracking-wider text-paper uppercase tv:text-base">{strings.openNow}</h3>
      <ul>
        {#each record.open as play, i (play.id)}
          <li class="cal-rise border-b border-line" style:--i={Math.min(i, STAGGER_MAX)}>
            <button type="button" aria-pressed={selectedId === play.id} onclick={() => onPick(play.id)} class="{PLAY} {PAD} py-2 {selectedId === play.id ? 'bg-white/5' : 'bg-paper/8'}">
              <span class="text-sm font-semibold break-words tv:text-xl">{play.title}</span>
              <span class="{FIGURE} text-sm tv:text-xl {tone(play.pnl_usd)}">{money(play.pnl_usd)}</span>
              <span class={NOTE}>{fill(strings.openLine, { day: shortDay(play.opened_at), cost: usd(play.cost_usd) })}</span>
              <span class="{NOTE} text-right">{strings.soFar}</span>
            </button>
          </li>
        {/each}
      </ul>
    {/if}

    <ul>
      {#each record.days as day, i (day.date)}
        <li class="cal-rise border-b border-line" style:--i={Math.min(i, STAGGER_MAX)}>
          <details class="group" open={i === 0}>
            <summary class="spring {ROW} list-none {PAD} py-2.5 hover:bg-white/5 focus-visible:bg-white/5 focus-visible:outline-none [&::-webkit-details-marker]:hidden">
              <span class="flex min-w-0 items-center gap-1.5 text-sm font-bold tv:text-2xl">
                <ChevronDown class="size-4 shrink-0 text-muted transition-transform duration-150 group-open:rotate-180 tv:size-6" aria-hidden="true" />
                {dayName(day.date)}
              </span>
              <span class="{FIGURE} text-sm tv:text-2xl {tone(day.realized_usd)}">{money(day.realized_usd)}</span>
              <span class={NOTE}>{fill(strings.dayLine, { opened: day.opened, closed: day.closed, wins: day.wins, losses: day.losses })}</span>
              <span class="{NOTE} text-right tabular-nums">{strings.running} {money(day.running_usd)}</span>
            </summary>
            <ul class="border-t border-line">
              {#each day.plays as play (play.id)}
                <li>
                  <button type="button" aria-pressed={selectedId === play.id} onclick={() => onPick(play.id)} class="{PLAY} {PAD} py-2 pl-6 lg:pl-9 {selectedId === play.id ? 'bg-white/5' : ''}">
                    <span class="text-sm font-semibold break-words tv:text-xl">{play.title}</span>
                    <span class="{FIGURE} text-sm tv:text-xl {tone(play.pnl_usd)}">{play.closed || play.sold ? money(play.pnl_usd) : strings.missing}</span>
                    <span class="{NOTE} col-span-2">{describe(play)}</span>
                  </button>
                </li>
              {/each}
            </ul>
          </details>
        </li>
      {:else}
        <li class="{PAD} py-10 text-sm text-muted">{strings.empty}</li>
      {/each}
    </ul>
    <p class="{PAD} py-3 {NOTE}">{strings.days}</p>
  {/if}
</div>
