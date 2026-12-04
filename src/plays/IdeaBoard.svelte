<script>
  /**
   * The idea desk: the plays the runner thought of on its own. Suggested ideas first (more than one
   * AI app would take them), then the ones waiting on a second vote, then how its past suggestions
   * did, and everything it considered on its last look, the skipped ones included.
   * One column in a narrow pane, two when the pane is wide; only the list scrolls.
   */
  import OpportunityNotebook from './OpportunityNotebook.svelte';
  import strings from './ideas.json';
  import { IDEAS_STATUS } from './ideas-client.svelte.js';
  import { age, fill, fromNow, price, shortWhen, signedPct } from './play-format.js';
  import Lightbulb from '@lucide/svelte/icons/lightbulb';
  import TrendingUp from '@lucide/svelte/icons/trending-up';
  import TrendingDown from '@lucide/svelte/icons/trending-down';

  /**
   * @type {{ client: import('./ideas-client.svelte.js').IdeasClient, now: number, onPlay: (id: string) => void }}
   * onPlay: open a play by id, once an idea has one
   */
  let { client, now, onPlay } = $props();

  const UP = 'up';
  const SUGGESTED = 'suggested';
  const WATCHING = 'watching';
  const PLAYED = 'played';
  const MS_PER_SECOND = 1000;
  const NOTE = { [IDEAS_STATUS.demo]: strings.demo, [IDEAS_STATUS.offline]: strings.offline, [IDEAS_STATUS.older]: strings.older };
  const STATUS_CLASS = { suggested: 'border-neon-red text-neon-red', watching: 'border-line text-white/70', played: 'border-paper text-paper' };

  const desk = $derived(client.desk);
  /** @type {any[]} */
  const ideas = $derived(desk?.ideas ?? []);
  const suggested = $derived(ideas.filter((x) => x.status === SUGGESTED));
  const watching = $derived(ideas.filter((x) => x.status === WATCHING));
  const earlier = $derived(ideas.filter((x) => x.status !== SUGGESTED && x.status !== WATCHING));
  const record = $derived(desk?.record ?? { suggested: 0, hit: 0, miss: 0, open: 0 });
  const stateLine = $derived.by(() => {
    if (!desk) return '';
    const words = /** @type {Record<string, string>} */ (strings.state);
    if (!desk.thought_at && (desk.state === 'waiting' || !desk.state)) return words.never;
    return fill(words[desk.state] ?? desk.state, { ago: desk.thought_at ? `${age(desk.thought_at, now)} ago` : '' });
  });

  async function draft(/** @type {string} */ id) {
    const item = await client.play(id);
    if (item?.play?.id) onPlay(item.play.id);
  }
</script>

{#snippet card(/** @type {any} */ x, /** @type {number} */ i)}
  {@const up = x.direction === UP}
  <li class="reveal flex min-w-0 flex-col gap-2 border-b border-line px-4 py-3 @3xl:border-r" style="--i:{i}">
    <div class="flex flex-wrap items-center gap-2">
      <span class="font-mono text-base font-bold text-white">{x.symbol}</span>
      <span class="flex items-center gap-1 rounded-sm border px-1.5 py-px text-[0.62rem] font-bold tracking-wider uppercase {up ? 'border-ok text-ok' : 'border-bad text-bad'}">
        {#if up}<TrendingUp class="size-3" aria-hidden="true" />{:else}<TrendingDown class="size-3" aria-hidden="true" />{/if}
        {strings.side[x.direction] ?? x.direction}
      </span>
      <span class="rounded-sm border px-1.5 py-px text-[0.62rem] font-bold tracking-wider uppercase {STATUS_CLASS[x.status] ?? 'border-muted text-muted'}">
        {x.outcome ? strings.outcome[x.outcome] : strings.status[x.status] ?? x.status}
      </span>
      <span class="ml-auto font-mono text-sm font-bold tabular-nums {x.status === SUGGESTED ? 'text-neon-red' : 'text-white/70'}" title={strings.scoreNote}>
        {strings.score} {Math.round(x.score)}
      </span>
    </div>
    <p class="text-sm leading-snug text-white/90">{x.chain}</p>
    <p class="text-xs leading-snug text-muted"><span class="font-bold tracking-wider text-white/60 uppercase">{strings.from}</span> {x.story}</p>
    {#if x.why}<p class="text-xs leading-snug text-warn">{x.why}</p>{/if}
    <p class="flex flex-wrap gap-x-3 gap-y-0.5 font-mono text-[0.7rem] tabular-nums text-white/75">
      <span>{fill(strings.backers, { n: x.backers?.length ?? 0, asked: x.asked })}</span>
      {#if x.primary}<span class="text-kind-filing">{strings.primary}</span>{/if}
      <span>{x.on_map ? strings.onMap : strings.offMap}</span>
      <span>{fill(strings.today, { pct: signedPct(x.day_pct) })}</span>
      <span>{fill(strings.horizon, { days: x.horizon_days, date: shortWhen(x.expires_at) })}</span>
    </p>
    <p class="font-mono text-[0.7rem] tabular-nums text-white/75">
      {fill(strings.price, { symbol: x.symbol, then: price(x.price_at), now: price(x.price), word: x.suggested_at ? strings.priceWord.suggested : strings.priceWord.other })}
      <span class={x.since_pct < 0 ? 'text-bad' : 'text-ok'}>{fill(strings.since, { pct: signedPct(x.since_pct), best: signedPct(x.best_pct) })}</span>
    </p>
    <details class="group text-xs">
      <summary class="spring cursor-pointer list-none font-bold tracking-wider text-white/60 uppercase hover:text-white focus-visible:text-neon-red focus-visible:outline-none">
        {strings.why} <span class="text-muted group-open:hidden">+</span><span class="hidden text-neon-red group-open:inline">−</span>
      </summary>
      <ul class="mt-1.5 flex flex-col gap-1 font-mono text-[0.7rem] tabular-nums text-white/80">
        {#each x.parts ?? [] as part (part.label)}
          <li class="flex justify-between gap-3"><span class="font-sans">{part.label}</span><span>{part.points > 0 ? '+' : ''}{Math.round(part.points)}</span></li>
        {/each}
        {#each x.backers ?? [] as b (b.app)}
          <li class="border-t border-line pt-1 font-sans leading-snug">
            <span class="font-bold text-white">{b.app}</span>
            <span class="font-mono text-muted">{fill(strings.appOdds, { odds: Math.round(b.odds), priced: Math.round(b.priced) })}{b.proposed ? `, ${strings.proposed}` : ''}</span>
            <span class="block text-white/75">{b.why}</span>
          </li>
        {/each}
        {#if x.kill}<li class="border-t border-line pt-1 font-sans leading-snug"><span class="font-bold text-white/60 uppercase">{strings.kill}</span> {x.kill}</li>{/if}
      </ul>
    </details>
    {#if x.status === SUGGESTED || x.status === WATCHING || x.status === PLAYED}
      <div class="flex flex-wrap gap-2 pt-0.5">
        {#if x.play_id}
          <button type="button" onclick={() => onPlay(x.play_id)}
            class="spring rounded-sm border border-paper px-2.5 py-1 text-[0.68rem] font-bold tracking-wider text-paper uppercase hover:bg-paper/10 focus-visible:outline focus-visible:outline-neon-red">{strings.openPlay}</button>
        {:else}
          <button type="button" disabled={client.busy !== ''} onclick={() => draft(x.id)}
            class="spring rounded-sm border border-neon-red bg-neon-red-faint px-2.5 py-1 text-[0.68rem] font-bold tracking-wider text-neon-red uppercase hover:bg-neon-red/25 focus-visible:outline focus-visible:outline-neon-red disabled:opacity-50">
            {client.busy === x.id ? strings.playing : strings.play}
          </button>
          <button type="button" disabled={client.busy !== ''} onclick={() => client.dismiss(x.id)}
            class="spring rounded-sm border border-line px-2.5 py-1 text-[0.68rem] font-bold tracking-wider text-white/70 uppercase hover:text-white focus-visible:outline focus-visible:outline-neon-red disabled:opacity-50">{strings.dismiss}</button>
        {/if}
      </div>
    {/if}
  </li>
{/snippet}

{#snippet heading(/** @type {string} */ title, /** @type {number} */ n)}
  <h3 class="border-b border-line bg-white/3 px-4 py-1.5 text-[0.68rem] font-bold tracking-[0.18em] text-white/80 uppercase">
    {title} <span class="font-mono tabular-nums text-muted">{n}</span>
  </h3>
{/snippet}

<div class="@container flex min-h-0 flex-1 flex-col" data-tour="plays-ideas">
  <header class="flex flex-wrap items-center gap-x-3 gap-y-1 border-b border-line px-4 py-2">
    <h2 class="flex items-center gap-1.5 text-sm font-bold tracking-wider text-white uppercase">
      <Lightbulb class="size-4 text-neon-red" aria-hidden="true" />{strings.title}
    </h2>
    {#if desk}
      <span class="flex items-center gap-1.5 font-mono text-[0.7rem] tabular-nums text-white/75" role="status">
        {#if desk.state === 'thinking'}<span class="relative size-2 rounded-full bg-neon-red text-neon-red live-dot" aria-hidden="true"></span>{/if}
        {stateLine}
      </span>
      {#if desk.next_at && desk.state !== 'thinking'}<span class="font-mono text-[0.7rem] tabular-nums text-muted">{fill(strings.next, { when: fromNow(desk.next_at, now) })}</span>{/if}
      <span class="ml-auto font-mono text-[0.7rem] tabular-nums text-muted">{fill(strings.askedToday, { n: desk.asked_today })}</span>
    {/if}
  </header>
  <div class="list-scroll min-h-0 flex-1 overflow-x-hidden overflow-y-auto [scrollbar-gutter:stable]">
  {#key client}<OpportunityNotebook {client} />{/key}
  {#if NOTE[client.status]}
    <p class="px-4 py-6 text-sm leading-snug text-muted" role="status">{NOTE[client.status]}</p>
  {:else if desk}
      <p class="border-b border-line px-4 py-2 text-xs leading-snug text-muted">{fill(strings.lead, { need: desk.need, bar: desk.bar })}</p>
      {#if desk.why}<p class="border-b border-line px-4 py-2 text-xs leading-snug text-white/75" role="status">{desk.why}</p>{/if}
      {#if client.error}<p class="border-b border-line px-4 py-2 text-xs leading-snug text-bad" role="alert">{client.error}</p>{/if}

      {@render heading(strings.sections.suggested, suggested.length)}
      <ul class="grid grid-cols-1 @3xl:grid-cols-2">
        {#each suggested as x, i (x.id)}{@render card(x, i)}{:else}
          <li class="col-span-full border-b border-line px-4 py-5 text-sm leading-snug text-muted">{strings.empty.suggested}</li>
        {/each}
      </ul>

      {@render heading(strings.sections.watching, watching.length)}
      <ul class="grid grid-cols-1 @3xl:grid-cols-2">
        {#each watching as x, i (x.id)}{@render card(x, i)}{:else}
          <li class="col-span-full border-b border-line px-4 py-3 text-xs leading-snug text-muted">{strings.empty.watching}</li>
        {/each}
      </ul>

      {@render heading(strings.record.title, record.suggested)}
      <p class="border-b border-line px-4 py-3 text-xs leading-snug text-white/75">
        {record.hit + record.miss ? fill(strings.record.line, record) : strings.record.none}
      </p>

      {@render heading(strings.sections.ballot, desk.ballot?.length ?? 0)}
      <ul class="border-b border-line">
        {#each desk.ballot ?? [] as line (line.symbol)}
          <li class="flex flex-wrap items-baseline gap-x-3 gap-y-0.5 px-4 py-1.5 text-xs">
            <span class="font-mono font-bold text-white">{line.symbol}</span>
            <span class="font-mono tabular-nums {line.takes ? 'text-ok' : 'text-muted'}">{fill(strings.ballotLine, line)}</span>
            <span class="text-muted">{line.by?.length ? fill(strings.ballotBy, { apps: line.by.join(', ') }) : strings.ballotMap}</span>
            <span class="min-w-0 basis-full truncate text-white/60">{line.story}</span>
          </li>
        {:else}
          <li class="px-4 py-3 text-xs text-muted">{strings.empty.ballot}</li>
        {/each}
      </ul>

      {#if desk.apps?.length}
        {@render heading(strings.sections.apps, desk.apps.length)}
        <ul class="border-b border-line">
          {#each desk.apps as app (app.app)}
            <li class="flex flex-wrap items-baseline gap-x-3 px-4 py-1.5 text-xs">
              <span class="font-bold text-white">{app.app}</span>
              <span class="font-mono text-muted">{app.model}</span>
              <span class="font-mono tabular-nums {app.state === 'ok' ? 'text-white/75' : 'text-warn'}">
                {fill(strings.appLine, { state: app.state, seconds: Math.round(app.ms / MS_PER_SECOND), proposed: app.proposed, took: app.took })}
              </span>
            </li>
          {/each}
        </ul>
      {/if}

      {#if earlier.length}
        {@render heading(strings.sections.earlier, earlier.length)}
        <ul class="grid grid-cols-1 @3xl:grid-cols-2">
          {#each earlier as x, i (x.id)}{@render card(x, i)}{/each}
        </ul>
      {/if}
  {/if}
  </div>
</div>
