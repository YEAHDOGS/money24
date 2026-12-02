<script>
  /**
   * Strategies (the Strats tab): every way Money 24 can play, dealt as a deck of cards. Each card opens into
   * how it works in plain words, how it pays (animated), where it could play this week, its backtest, its
   * live paper record and where to read more. The catalog is ./strategies.json; the desks' records and the
   * week's calendar come from the server (./strats-data.js).
   * Wide screens: the deck | the opened card, split by a 1px line. Monitors turned upright: the deck above,
   * the card below. Phones: the deck, and a tapped card takes the screen (the back gesture returns).
   */
  import { onMount } from 'svelte';
  import AppHeader from '../lib/AppHeader.svelte';
  import AppFooter from '../lib/AppFooter.svelte';
  import StratCard from './StratCard.svelte';
  import StratDetail from './StratDetail.svelte';
  import strings from './strings.json';
  import { SUIT_ORDER, suitOf } from './suits.js';
  import { allCards, cardRows, loadStrats, weekChances } from './strats-data.js';
  import { demoHref } from '../lib/demo.js';
  import { fill } from '../plays/play-format.js';
  import Search from '@lucide/svelte/icons/search';
  import Layers from '@lucide/svelte/icons/layers';
  import InfinityIcon from '@lucide/svelte/icons/infinity';
  import { motion, setLoop } from './motion.svelte.js';

  const PAGE = 'strats';
  const ALL = 'all';
  const DECK_PAGE = 'deck.html';
  const PHONE_QUERY = '(max-width: 767px)';
  const REFRESH_MS = 120000; // records and the week are read again every two minutes
  const HASH = /^#/;
  const NOT_CHANCES = ['avoid', 'desk']; // context lines in a card's week, not chances to play
  /** @type {Intl.DateTimeFormatOptions} */
  const DEMO_DATE = { month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit' };
  const CHIP = 'spring flex items-center gap-1 rounded-sm border px-2 py-0.5 text-[0.68rem] font-bold tracking-wider uppercase focus-visible:outline-none focus-visible:border-neon-red tv:px-3 tv:py-1.5 tv:text-base';

  /** @type {Awaited<ReturnType<typeof loadStrats>> | null} */
  let data = $state.raw(null);
  let suit = $state(ALL);
  let query = $state('');
  let phone = $state(false);
  let selectedId = $state(decodeURIComponent(location.hash.replace(HASH, '')));

  const cards = $derived(allCards(data?.rows ?? null));
  const wanted = $derived(query.trim().toLowerCase());
  const shown = $derived(cards.filter((c) => (suit === ALL || c.suit === suit)
    && (!wanted || `${c.name} ${c.tagline} ${c.market} ${strings.suits[c.suit] ?? ''}`.toLowerCase().includes(wanted))));
  const rowsOf = $derived((/** @type {any} */ c) => cardRows(c, data?.rows ?? null));
  const chancesOf = $derived((/** @type {any} */ c) => (data ? weekChances(c, data) : []));
  const counted = $derived(cards.map((c) => ({ id: c.id, live: rowsOf(c).reduce((n, r) => n + r.settled, 0), chances: chancesOf(c).filter((x) => !NOT_CHANCES.includes(x.kind)).length })));
  const countOf = $derived((/** @type {string} */ id) => counted.find((x) => x.id === id) ?? { live: 0, chances: 0 });
  const selected = $derived(cards.find((c) => c.id === selectedId) ?? (phone ? null : shown[0] ?? cards[0]));
  const totals = $derived({
    cards: cards.length,
    live: counted.filter((x) => x.live > 0).length,
    week: counted.reduce((n, x) => n + x.chances, 0),
  });

  /** Opens a card. On a phone it takes the screen and the back gesture returns to the deck. */
  function pick(/** @type {string} */ id) {
    selectedId = id;
    const url = `#${encodeURIComponent(id)}`;
    if (phone) history.pushState(null, '', url);
    else history.replaceState(null, '', url);
  }

  function back() {
    if (location.hash) history.back();
    else selectedId = '';
  }

  onMount(() => {
    const media = matchMedia(PHONE_QUERY);
    const sync = () => { phone = media.matches; };
    sync();
    media.addEventListener('change', sync);
    const onHash = () => { selectedId = decodeURIComponent(location.hash.replace(HASH, '')); };
    window.addEventListener('popstate', onHash);
    let request = new AbortController();
    const read = () => {
      request.abort();
      request = new AbortController();
      loadStrats(request.signal).then((d) => { data = d; }).catch(() => {});
    };
    read();
    const timer = setInterval(read, REFRESH_MS);
    return () => {
      media.removeEventListener('change', sync);
      window.removeEventListener('popstate', onHash);
      clearInterval(timer);
      request.abort();
    };
  });
</script>

<svelte:head><title>Money 24 {strings.title}</title></svelte:head>

{#snippet deck()}
  <section aria-label={strings.title} class="flex min-h-0 flex-col">
    <!-- TOOLS: search, the suits, and your own cards -->
    <div class="flex flex-wrap items-center gap-1.5 border-b border-line px-3 py-2 landscape-phone:py-1 lg:px-4 tv:px-6 tv:py-3">
      <label class="spring flex min-w-0 flex-1 items-center gap-1.5 rounded-sm border border-line bg-card px-2 py-1 focus-within:border-neon-red sm:flex-none">
        <Search class="size-3.5 shrink-0 text-muted tv:size-5" aria-hidden="true" />
        <input type="search" bind:value={query} placeholder={strings.search} aria-label={strings.search} class="w-full min-w-0 bg-transparent text-xs text-white placeholder:text-muted focus:outline-none sm:w-36 tv:w-60 tv:text-lg" />
      </label>
      <select bind:value={suit} aria-label={strings.suitLabel} class="rounded-sm border border-line bg-card px-2 py-1 text-xs text-white focus-visible:border-neon-red focus-visible:outline-none md:hidden landscape-phone:block!">
        <option value={ALL}>{strings.all}</option>
        {#each SUIT_ORDER as s (s)}<option value={s}>{strings.suits[s]}</option>{/each}
      </select>
      <div class="hidden flex-wrap gap-1 md:flex landscape-phone:hidden!" role="group" aria-label={strings.suitLabel}>
        {#each [ALL, ...SUIT_ORDER] as s (s)}
          {@const SuitIcon = s === ALL ? null : suitOf(s).icon}
          <button type="button" aria-pressed={suit === s} onclick={() => { suit = s; }}
            class="{CHIP} {suit === s ? 'border-neon-red bg-white/5 text-white' : 'border-line text-white/55 hover:text-white'}">
            {#if SuitIcon}<SuitIcon class="size-3 {suitOf(s).text} tv:size-4" aria-hidden="true" />{/if}{s === ALL ? strings.all : strings.suits[s]}
          </button>
        {/each}
      </div>
      <button type="button" aria-pressed={motion.loop} title={strings.motion.about} onclick={() => setLoop(!motion.loop)}
        class="{CHIP} ml-auto {motion.loop ? 'border-neon-red bg-white/5 text-white' : 'border-line text-white/55 hover:text-white'}">
        <InfinityIcon class="size-3 tv:size-4" aria-hidden="true" />{strings.motion.loop}
      </button>
      <a href={demoHref(DECK_PAGE)} class="{CHIP} border-line text-white/70 hover:text-white">
        <Layers class="size-3 tv:size-4" aria-hidden="true" />{strings.ownDeck}
      </a>
    </div>

    <!-- THE DECK: scrolls inside itself; the page never does. -->
    <div class="list-scroll min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 py-4 lg:px-4 tv:px-6 tv:py-6">
      {#if shown.length}
        <ul class="grid grid-cols-[repeat(auto-fill,minmax(9.5rem,1fr))] gap-3 sm:grid-cols-[repeat(auto-fill,minmax(10.5rem,1fr))] lg:gap-4 tv:grid-cols-[repeat(auto-fill,minmax(17rem,1fr))] tv:gap-6">
          {#each shown as card, i (card.id)}
            {@const n = countOf(card.id)}
            <li><StratCard {card} live={n.live} chances={n.chances} selected={selected?.id === card.id} deal={i} onpick={() => pick(card.id)} /></li>
          {/each}
        </ul>
      {:else}
        <p class="text-sm text-muted">{strings.empty}</p>
      {/if}
    </div>
  </section>
{/snippet}

<div class="flex h-dvh w-full min-w-0 flex-col" class:strats-loop={motion.loop}>
  <AppHeader page={PAGE} />

  <!-- THE TITLE LINE: what this is and how much of it is live -->
  <div class="mx-auto flex w-full max-w-7xl shrink-0 flex-wrap items-baseline gap-x-4 gap-y-0.5 border-b border-line px-3 py-2 lg:px-4 xl:border-x ultrawide:max-w-none tv:px-6 tv:py-4">
    <h1 class="text-lg leading-tight font-extrabold tracking-tight sm:text-xl tv:text-4xl">{strings.title}</h1>
    <p class="flex flex-wrap gap-x-3 font-mono text-[0.7rem] text-muted tabular-nums tv:text-base">
      <span>{fill(strings.summary.cards, { n: totals.cards })}</span>
      <span class="text-paper">{fill(strings.summary.live, { n: totals.live })}</span>
      <span class="text-warn">{fill(strings.summary.week, { n: totals.week })}</span>
    </p>
    {#if data?.demo}
      <p class="w-full truncate text-xs text-paper landscape-phone:hidden">{fill(strings.demo, { when: data.takenAt ? new Date(data.takenAt).toLocaleString(undefined, DEMO_DATE) : '' })}</p>
    {:else if data?.offline}
      <p class="w-full text-xs text-warn" role="status">{strings.offline}</p>
    {:else if !data}
      <p class="w-full text-xs text-muted" role="status">{strings.loading}</p>
    {/if}
  </div>

  {#if phone}
    <main class="flex min-h-0 flex-1 flex-col">
      {#if selected}
        {#key selected.id}
          <StratDetail card={selected} rows={rowsOf(selected)} chances={chancesOf(selected)} offline={!!data?.offline} onback={back} />
        {/key}
      {:else}
        {@render deck()}
      {/if}
    </main>
  {:else}
    <main class="mx-auto grid min-h-0 w-full max-w-7xl flex-1 grid-cols-[minmax(0,1fr)_minmax(0,24rem)] border-line lg:grid-cols-[minmax(0,1fr)_minmax(0,30rem)] xl:border-x desktop-portrait:grid-cols-1! desktop-portrait:grid-rows-[minmax(0,42%)_minmax(0,1fr)] ultrawide:max-w-none ultrawide:grid-cols-[minmax(0,1fr)_minmax(0,40rem)] tv:grid-cols-[minmax(0,1fr)_minmax(0,44rem)]">
      <div class="flex min-h-0 flex-col border-r border-line desktop-portrait:border-r-0 desktop-portrait:border-b">{@render deck()}</div>
      <div class="flex min-h-0 flex-col">
        {#if selected}
          {#key selected.id}
            <StratDetail card={selected} rows={rowsOf(selected)} chances={chancesOf(selected)} offline={!!data?.offline} />
          {/key}
        {:else}
          <p class="px-6 py-10 text-sm text-muted">{strings.detail.pick}</p>
        {/if}
      </div>
    </main>
  {/if}
  <AppFooter recorded={data?.demo ? data.takenAt : ''} />
</div>
