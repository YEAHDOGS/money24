<script>
  /**
   * An open story, with every number shown beside what it was made from: why its articles are one
   * story, how loud and how valid it is, the headline words its angle was read from, the instruments
   * it can move with their volume, the prediction markets that ask about it, the places it touches and
   * its articles. A story with enough articles also has a Plays tab: the strategy cards it deals.
   */
  import { fade } from 'svelte/transition';
  import ArrowUpRight from '@lucide/svelte/icons/arrow-up-right';
  import ArrowDownRight from '@lucide/svelte/icons/arrow-down-right';
  import Minus from '@lucide/svelte/icons/minus';
  import Check from '@lucide/svelte/icons/check';
  import strings from './stories.json';
  import StoryArt from '../lib/StoryArt.svelte';
  import { PICTURE_BANNER } from '../lib/picture.js';
  import { ANGLE_CLASSES, READING_CLASSES, marketHref, pace, placeName, shortDollars, signedPct } from './story-format.js';
  import { age } from './post-format.js';
  import StoryPlays from './StoryPlays.svelte';
  import { MIN_DEAL_ARTICLES, deal, loadCatalog, loadDesk } from './story-deal.js';
  import { fill } from '../plays/play-format.js';

  const PERCENT = 100;
  const MAX_ARTICLES = 40;
  const ANGLE_ICONS = { bullish: ArrowUpRight, bearish: ArrowDownRight };
  const LABEL = 'text-[0.62rem] font-bold tracking-[0.18em] text-muted uppercase';
  const SECTION = 'border-t border-line px-4 py-3 lg:px-6';
  const TAB_STORY = 'story';
  const TAB_PLAYS = 'plays';
  const TABS = [TAB_STORY, TAB_PLAYS];
  const TAB_MS = 150;

  /** @type {{ story: import('./stories-client.svelte.js').Story, detail?: import('./stories-client.svelte.js').StoryDetail, now: number, linkTarget: string|undefined }} */
  let { story, detail, now, linkTarget } = $props();

  const angle = $derived(ANGLE_CLASSES[story.angle.label] ?? ANGLE_CLASSES.unclear);
  const meters = $derived([
    { label: strings.attention, score: story.attention.score, parts: [
      `${story.attention.last_hour} ${strings.lastHour}`, `${story.attention.prev_hour} ${strings.prevHour}`,
      `${story.outlets} ${story.outlets === 1 ? strings.outlet : strings.outlets}`,
    ] },
    { label: strings.validity, score: story.validity.score, parts: [
      `${story.validity.independent} ${strings.independent}`, `${story.validity.known} ${strings.known}`,
      story.validity.primary ? strings.primaryYes : strings.primaryNo,
    ] },
  ]);
  let tab = $state(TAB_STORY);
  let dealer = $state.raw(/** @type {{ cards: any[], desk: import('./story-deal.js').Desk } | null} */ (null));
  const dealable = $derived(story.articles >= MIN_DEAL_ARTICLES);
  const hand = $derived(dealer && dealable ? deal(story, dealer.cards, dealer.desk) : []);
  const words = $derived(story.words ?? []);
  // The catalog and the desk load once a story is big enough to deal; the hand follows the story as it changes.
  $effect(() => {
    if (!dealable || dealer) return;
    Promise.all([loadCatalog(), loadDesk()]).then(([cards, desk]) => { dealer = { cards, desk }; });
  });
  const tabLabel = (/** @type {string} */ id) => (id === TAB_PLAYS && dealer ? fill(strings.tabs.playsCount, { n: hand.length }) : strings.tabs[id]);
  const places = $derived([[strings.from, story.from], [strings.about, story.about]].filter(([, list]) => list.length));
</script>

<div class="text-sm">
  <!-- PICTURE: the outlet's own photo and whose it is, or the story's generated art -->
  <figure class="relative">
    <StoryArt image={story.image} width={PICTURE_BANNER} seed={story.id} category={story.category} overlay="scrim" class="aspect-21/9 w-full" />
    {#if story.image && story.image_by}
      <figcaption class="absolute right-2 bottom-1.5 text-[0.62rem] font-semibold tracking-wide text-white/75">{strings.photoBy} {story.image_by}</figcaption>
    {/if}
  </figure>

  <!-- SECTIONS: the story, and the plays it deals. The underline slides between them. -->
  {#if dealable}
    <div role="tablist" aria-label={strings.tabs.label} class="relative grid grid-cols-2 border-b border-line">
      {#each TABS as id (id)}
        <button type="button" role="tab" aria-selected={tab === id} onclick={() => { tab = id; }}
          class="spring py-2 text-[0.68rem] font-bold tracking-[0.18em] uppercase focus-visible:bg-white/5 focus-visible:outline-none tv:py-3 tv:text-base {tab === id ? 'text-white' : 'text-white/55 hover:text-white'}">{tabLabel(id)}</button>
      {/each}
      <span class="absolute bottom-0 left-0 h-0.5 w-1/2 bg-neon-red transition-transform duration-150 ease-out" style:transform="translateX({TABS.indexOf(tab) * 100}%)" aria-hidden="true"></span>
    </div>
  {/if}

  {#if tab === TAB_PLAYS && dealable}
    <div in:fade={{ duration: TAB_MS }} role="tabpanel"><StoryPlays {hand} loading={!dealer} /></div>
  {:else}
    <div in:fade={{ duration: TAB_MS }} role={dealable ? 'tabpanel' : undefined}>
      <!-- WHY THESE ARTICLES ARE ONE STORY -->
      <section class="px-4 py-3 lg:px-6">
        <h3 class={LABEL}>{strings.grouping.title}</h3>
        <p class="mt-1.5 text-xs leading-snug text-white/80">{fill(words.length ? strings.grouping.lead : strings.grouping.leadNone, { articles: story.articles, outlets: story.outlets })}</p>
        {#if words.length || story.tags.length}
          <p class="mt-1.5 flex flex-wrap items-center gap-1.5 text-xs">
            {#each words as word (word)}<span class="rounded-sm bg-white/8 px-1.5 py-px font-mono text-white/85">{word}</span>{/each}
            {#each story.tags as tag (tag)}<span class="rounded-sm border border-line px-1.5 py-px font-mono font-semibold tracking-wider text-white/80" title={strings.grouping.tags}>{tag}</span>{/each}
          </p>
        {/if}
      </section>

      <!-- COVERAGE AGAINST VOLUME -->
      <section class={SECTION}>
        <h3 class={LABEL}>{strings.reading}</h3>
        <p class="mt-1.5 flex flex-wrap items-center gap-x-2 gap-y-1">
          <span class="rounded-sm border px-1.5 py-px text-[0.68rem] font-bold tracking-wider uppercase {READING_CLASSES[story.reading.label] ?? READING_CLASSES.none}">{strings.readings[story.reading.label] ?? story.reading.label}</span>
          {#if story.reading.symbol}<span class="font-mono text-xs font-bold text-white/90">{story.reading.symbol}</span>{/if}
          <span class="text-white/70">{strings.readingNotes[story.reading.label] ?? ''}</span>
        </p>
        <dl class="mt-3 grid gap-3 sm:grid-cols-2">
          {#each meters as meter (meter.label)}
            <div>
              <dt class="flex items-baseline justify-between gap-2 text-xs text-white/80">
                <span>{meter.label}</span><span class="font-mono font-bold tabular-nums text-white">{Math.round(meter.score)}</span>
              </dt>
              <dd>
                <span class="mt-1 block h-px bg-line" aria-hidden="true">
                  <span class="block h-px origin-left bg-neon-red transition-transform duration-500 ease-out" style:transform="scaleX({meter.score / PERCENT})"></span>
                </span>
                <span class="mt-1.5 block text-xs leading-snug text-muted">{meter.parts.join(' · ')}</span>
              </dd>
            </div>
          {/each}
        </dl>
      </section>

      <!-- ANGLE -->
      <section class={SECTION}>
        <h3 class={LABEL}>{strings.angle}</h3>
        <p class="mt-1.5 flex flex-wrap items-center gap-x-2 gap-y-1.5 text-xs">
          <span class="rounded-sm border px-1.5 py-px text-[0.68rem] font-bold tracking-wider uppercase {angle.text} {angle.border}">{strings.angles[story.angle.label] ?? story.angle.label}</span>
          <span class="text-muted">{story.angle.terms.length ? strings.angleBy : strings.angleNone}</span>
          {#each story.angle.terms as term (term.term)}
            <span class="rounded-sm bg-white/8 px-1.5 py-px font-mono {(ANGLE_CLASSES[term.side] ?? ANGLE_CLASSES.unclear).text}">{term.term} <span class="opacity-60">{term.n}</span></span>
          {/each}
        </p>
      </section>

      <!-- WHAT IT CAN MOVE -->
      <section class={SECTION}>
        <h3 class={LABEL}>{strings.links}</h3>
        {#if story.links.length}
          <ul class="mt-1.5 grid gap-px">
            {#each story.links as link (link.symbol)}
              {@const Icon = ANGLE_ICONS[link.angle] ?? Minus}
              <li class="grid grid-cols-[1rem_4.5rem_minmax(0,1fr)_auto] items-baseline gap-x-2 py-1">
                <Icon class="size-3.5 self-center {(ANGLE_CLASSES[link.angle] ?? ANGLE_CLASSES.unclear).text}" aria-label={strings.angles[link.angle] ?? link.angle} />
                <a href={marketHref(link.symbol)} class="spring truncate font-mono text-xs font-bold text-white underline decoration-line underline-offset-4 hover:decoration-neon-red focus-visible:decoration-neon-red focus-visible:outline-none">{link.symbol}</a>
                <span class="min-w-0 truncate text-xs text-muted" title={link.why}><span class="text-white/70">{strings.relations[link.relation] ?? link.relation}</span> · {link.why}</span>
                <span class="text-right font-mono text-xs tabular-nums">
                  {#if link.quoted}
                    <span class={link.move_pct < 0 ? 'text-bad' : 'text-ok'}>{signedPct(link.move_pct)}</span>
                    {#if link.rel_volume}<span class="ml-1.5 text-white/70" title="{strings.volume}: {pace(link.rel_volume)} {strings.volumeNote}">{pace(link.rel_volume)}</span>{/if}
                  {/if}
                </span>
              </li>
            {/each}
          </ul>
        {:else}
          <p class="mt-1.5 text-xs text-muted">{strings.linksNone}</p>
        {/if}
      </section>

      <!-- PREDICTION MARKETS -->
      {#if story.markets.length}
        <section class={SECTION}>
          <h3 class={LABEL}>{strings.bets}</h3>
          <ul class="mt-1.5 grid gap-1.5">
            {#each story.markets as bet (bet.id)}
              <li class="grid grid-cols-[minmax(0,1fr)_auto] items-baseline gap-x-3">
                <a href={bet.url} target={linkTarget} rel="noopener noreferrer" class="spring truncate text-xs text-white/90 underline decoration-line underline-offset-4 hover:decoration-neon-red focus-visible:decoration-neon-red focus-visible:outline-none">{bet.question}</a>
                <span class="font-mono text-xs tabular-nums text-muted"><span class="font-bold text-white">{strings.betYes} {Math.round(bet.yes * PERCENT)}%</span> · {shortDollars(bet.volume)} {strings.betVolume}</span>
              </li>
            {/each}
          </ul>
        </section>
      {/if}

      <!-- PLACES -->
      {#if places.length}
        <section class="{SECTION} grid gap-2">
          {#each places as [label, list] (label)}
            <p class="flex flex-wrap items-center gap-x-2 gap-y-1 text-xs">
              <span class={LABEL}>{label}</span>
              {#each list as place (place.id)}
                <span class="rounded-sm bg-white/8 px-1.5 py-px text-white/80">{placeName(place.id)} <span class="font-mono opacity-60">{place.n}</span></span>
              {/each}
            </p>
          {/each}
        </section>
      {/if}

      <!-- ARTICLES -->
      <section class={SECTION}>
        <h3 class={LABEL}>{strings.coverage} <span class="font-mono tracking-normal">{story.articles}</span></h3>
        <!-- Room for a few rows is held while they load, so the list does not jump in under the reader. -->
        <ol class="mt-1.5 grid min-h-16 gap-1.5">
          {#each (detail?.events ?? []).slice(0, MAX_ARTICLES) as post (post.id)}
            <li class="grid grid-cols-[2.25rem_minmax(0,1fr)] gap-x-2 text-xs">
              <time class="text-right font-mono tabular-nums text-muted" datetime={post.seen_at}>{age(post.published_at ?? post.seen_at, now)}</time>
              <span class="min-w-0">
                <a href={post.url} target={linkTarget} rel="noopener noreferrer" class="spring text-white/90 underline decoration-line underline-offset-4 hover:decoration-neon-red focus-visible:decoration-neon-red focus-visible:outline-none">{post.title}</a>
                <span class="text-muted"> · {post.source}{#if post.kind !== 'news'} <Check class="inline size-3 text-ok" aria-label={strings.primary} />{/if}</span>
              </span>
            </li>
          {/each}
        </ol>
      </section>
    </div>
  {/if}
</div>
