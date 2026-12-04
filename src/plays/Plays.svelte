<script>
  /**
   * Money 24 Plays: everything that is active, in one place. The paper profit and loss across the top (by
   * day, week, month, year or all time; every play is paper traded), every play with what has to happen
   * for it to pay, the same plays by day, a link inbox that turns a pasted Robinhood or Webull link into a
   * trade at once, the rulebook, and the idea desk: the plays the runner thought of on its own, which is
   * what the page opens on.
   * Wide screens: plays | detail, split by 1px lines; the inbox (paste a link, its history, the runner)
   * slides in over the list from the Inbox button and out again.
   * Phones: one pane at a time with tabs at the bottom. Phones on their side: icon rail | list | detail.
   */
  import { onMount, untrack } from 'svelte';
  import { fade } from 'svelte/transition';
  import strings from './strings.json';
  import { PlaysClient, DEFAULT_RUNNER, STORE_RUNNER, STORE_SECRET, stored } from './plays-client.svelte.js';
  import { failing, fill } from './play-format.js';
  import LinkInbox from './LinkInbox.svelte';
  import ScribePanel from './ScribePanel.svelte';
  import scribeStrings from './scribe.json';
  import Terminal from '@lucide/svelte/icons/terminal';
  import PlayCard from './PlayCard.svelte';
  import PlayGroup from './PlayGroup.svelte';
  import { groupPlays, foldedGroups, toggleFolded } from './play-groups.js';
  import PlayDetail from './PlayDetail.svelte';
  import PnlBar from './PnlBar.svelte';
  import DayLedger from './DayLedger.svelte';
  import pnlStrings from './pnl.json';
  import { PERIODS, PERIOD_DAY, STORE_PERIOD, demoDaily, readDaily } from './pnl.js';
  import RulesEditor from './RulesEditor.svelte';
  import IdeaBoard from './IdeaBoard.svelte';
  import { IdeasClient } from './ideas-client.svelte.js';
  import ideaStrings from './ideas.json';
  import Lightbulb from '@lucide/svelte/icons/lightbulb';
  import AppHeader from '../lib/AppHeader.svelte';
  import AppFooter from '../lib/AppFooter.svelte';
  import RunnerSettings from '../trading/RunnerSettings.svelte';
  import Zap from '@lucide/svelte/icons/zap';
  import Inbox from '@lucide/svelte/icons/inbox';
  import PanelLeftClose from '@lucide/svelte/icons/panel-left-close';
  import Scale from '@lucide/svelte/icons/scale';
  import Crosshair from '@lucide/svelte/icons/crosshair';
  import Layers from '@lucide/svelte/icons/layers';
  import ScrollText from '@lucide/svelte/icons/scroll-text';
  import { demoHref } from '../lib/demo.js';

  const CLOCK_TICK_MS = 1000;
  const SCRIM_FADE_MS = 150;
  const JOURNAL_PAGE = 'trading.html'; // the journal: filed under the Plays tab
  const DECK_PAGE = 'deck.html'; // the strategy deck: filed under the Plays tab
  const PHONE_QUERY = '(max-width: 767px)';
  const LANDSCAPE_QUERY = '(orientation: landscape) and (max-height: 500px) and (max-width: 1023px)';
  const MODE_WIDE = 'wide';
  const MODE_PHONE = 'phone';
  const MODE_LANDSCAPE = 'landscape';
  const TAB_PLAYS = 'plays';
  const TAB_PLAY = 'play';
  const TAB_INBOX = 'inbox';
  const TAB_RULES = 'rules';
  const TAB_SCRIBE = 'scribe';
  const TAB_IDEAS = 'ideas';
  const PHONE_TABS = [
    { id: TAB_IDEAS, icon: Lightbulb },
    { id: TAB_PLAYS, icon: Zap },
    { id: TAB_PLAY, icon: Crosshair },
    { id: TAB_INBOX, icon: Inbox },
    { id: TAB_SCRIBE, icon: Terminal },
    { id: TAB_RULES, icon: Scale },
  ];
  const PLAY_PARAM = 'play'; // plays.html?play=<id> opens on that play (Home's open positions link here)
  const FILTER_ALL = 'all';
  const FILTERS = [FILTER_ALL, 'armed', 'draft', 'closed'];
  const FILTER_DAYS = 'days'; // the same plays grouped by the day their money moved
  const RECORD_POLL_MS = 15000; // how often the profit and loss is read again
  const STATUS_CONNECTING = 'connecting';
  const STATUS_DEMO = 'demo';
  const STATUS_OFFLINE = 'offline';
  /** @type {Intl.DateTimeFormatOptions} */
  const DEMO_DATE = { month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit' };

  let runnerUrl = $state(stored(STORE_RUNNER, DEFAULT_RUNNER));
  let runnerSecret = $state(stored(STORE_SECRET, ''));
  let client = $state(untrack(() => new PlaysClient(runnerUrl, runnerSecret)));
  let ideas = $state(untrack(() => new IdeasClient(runnerUrl, runnerSecret)));
  let now = $state(Date.now());
  let mode = $state(MODE_WIDE);
  const linkedId = new URLSearchParams(location.search).get(PLAY_PARAM) ?? '';
  let tab = $state(linkedId ? TAB_PLAY : TAB_IDEAS);
  let filter = $state(FILTER_ALL);
  let selectedId = $state(linkedId);
  /** @type {import('./pnl.js').Daily | null} the paper record by day; null until it is read */
  let record = $state.raw(null);
  let period = $state(pickFrom(PERIODS, stored(STORE_PERIOD, PERIOD_DAY)));
  /** Wide screens: whether the inbox rail is slid in over the list. Hidden until asked for. */
  let railOpen = $state(false);

  /** A saved choice when it is still one of the choices, else the first. */
  function pickFrom(/** @type {string[]} */ choices, /** @type {string} */ saved) {
    return choices.includes(saved) ? saved : choices[0];
  }

  /** Keeps a choice for the next visit. Not persisted where storage is missing; still used for this one. */
  function remember(/** @type {string} */ key, /** @type {string} */ value) {
    try {
      localStorage.setItem(key, value);
    } catch {
      // private mode, some WebViews
    }
  }

  // The record follows the runner: read when the page connects, then on a slow clock. The demo reads its recording once.
  $effect(() => {
    const [status, base] = [client.status, runnerUrl];
    if (status === STATUS_CONNECTING) return;
    if (status === STATUS_DEMO) {
      demoDaily().then((r) => { record = r; });
      return;
    }
    const request = new AbortController();
    const read = () => readDaily(base, request.signal).then((r) => { record = r; }).catch(() => {});
    read();
    const timer = setInterval(read, RECORD_POLL_MS);
    return () => {
      clearInterval(timer);
      request.abort();
    };
  });

  function saveRunner(/** @type {string} */ url, /** @type {string} */ secret) {
    try {
      localStorage.setItem(STORE_RUNNER, url || DEFAULT_RUNNER);
      localStorage.setItem(STORE_SECRET, secret);
    } catch {
      // Not persisted on this device; still used for this visit.
    }
    client.stop();
    runnerUrl = url || DEFAULT_RUNNER;
    runnerSecret = secret;
    client = new PlaysClient(runnerUrl, runnerSecret);
    client.start();
    ideas.stop();
    ideas = new IdeasClient(runnerUrl, runnerSecret);
    ideas.start();
  }

  function pick(/** @type {string} */ id) {
    selectedId = id;
    tab = TAB_PLAY;
    railOpen = false;
  }

  function onKey(/** @type {KeyboardEvent} */ e) {
    if (e.key === 'Escape' && railOpen) railOpen = false;
  }

  onMount(() => {
    client.start();
    ideas.start();
    const phone = matchMedia(PHONE_QUERY);
    const landscape = matchMedia(LANDSCAPE_QUERY);
    const sync = () => {
      mode = landscape.matches ? MODE_LANDSCAPE : phone.matches ? MODE_PHONE : MODE_WIDE;
    };
    sync();
    phone.addEventListener('change', sync);
    landscape.addEventListener('change', sync);
    const tick = setInterval(() => { now = Date.now(); }, CLOCK_TICK_MS);
    return () => {
      clearInterval(tick);
      client.stop();
      ideas.stop();
      phone.removeEventListener('change', sync);
      landscape.removeEventListener('change', sync);
    };
  });

  const counts = $derived(client.items.reduce((acc, x) => {
    acc[x.play.status] = (acc[x.play.status] ?? 0) + 1;
    return acc;
  }, /** @type {Record<string, number>} */ ({})));
  const visible = $derived(filter === FILTER_ALL ? client.items : client.items.filter((x) => x.play.status === filter));
  // The list under headers: each group is one news story or one strategy, and folds.
  const groups = $derived(groupPlays(visible));
  let folded = $state(foldedGroups());
  const selected = $derived(client.items.find((x) => x.play.id === selectedId) ?? client.items[0]);
  const showList = $derived(mode === MODE_WIDE || (mode === MODE_LANDSCAPE ? tab !== TAB_INBOX : tab === TAB_PLAYS));
  const showDetail = $derived(mode !== MODE_PHONE || tab === TAB_PLAY || tab === TAB_RULES || tab === TAB_SCRIBE || tab === TAB_IDEAS);
  const detailIsRules = $derived(tab === TAB_RULES);
  /** The name each tab goes by: the idea desk and the scribe keep theirs with their own strings. */
  const tabName = (/** @type {string} */ id) => ({ [TAB_SCRIBE]: scribeStrings.title, [TAB_IDEAS]: ideaStrings.title })[id] ?? strings.tabs[id];
  /** Ideas the desk suggests right now: the count on the Ideas button. */
  const suggestedCount = $derived((ideas.desk?.ideas ?? []).filter((/** @type {any} */ x) => x.status === 'suggested').length);
</script>

<svelte:head><title>{strings.title}</title></svelte:head>
<svelte:window onkeydown={onKey} />

{#snippet offline()}
  {#if client.status === 'offline'}
    <p class="border-b border-line px-4 py-2 text-xs leading-snug text-bad" role="alert">{strings.offlineHint}</p>
  {:else if client.status === 'demo'}
    <p class="shrink-0 border-b border-line px-4 py-1.5 max-md:truncate text-xs leading-snug text-paper short:py-1" role="status">
      {fill(strings.demo.hint, { when: new Date(client.demoTakenAt).toLocaleString(undefined, DEMO_DATE) })}
    </p>
  {/if}
{/snippet}

{#snippet playsList()}
  <section aria-label={strings.tabs.plays} data-tour="plays-list" class="flex min-h-0 flex-col">
    <div class="flex flex-wrap items-center gap-1.5 border-b border-line px-3 py-2 lg:px-4">
      {#if mode === MODE_WIDE}
        <button type="button" aria-expanded={railOpen} aria-controls="inbox-rail" title={railOpen ? strings.tabs.hideInbox : strings.tabs.showInbox} onclick={() => { railOpen = !railOpen; }}
          class="spring flex items-center gap-1 rounded-sm border px-2 py-0.5 text-[0.68rem] font-bold uppercase tracking-wider focus-visible:outline-none focus-visible:border-neon-red {railOpen ? 'border-neon-red text-neon-red' : 'border-line text-white/70 hover:text-white'}">
          <Inbox class="size-3" aria-hidden="true" />{strings.tabs.inbox} <span class="font-mono tabular-nums text-muted">{client.links.length}</span>
        </button>
      {/if}
      {#if mode === MODE_WIDE}
        <button type="button" aria-pressed={tab === TAB_IDEAS} onclick={() => { tab = tab === TAB_IDEAS ? TAB_PLAY : TAB_IDEAS; }}
          class="spring flex items-center gap-1 rounded-sm border px-2 py-0.5 text-[0.68rem] font-bold uppercase tracking-wider focus-visible:outline-none focus-visible:border-neon-red {tab === TAB_IDEAS ? 'border-neon-red text-neon-red' : 'border-line text-white/70 hover:text-white'}">
          <Lightbulb class="size-3" aria-hidden="true" />{ideaStrings.title} <span class="font-mono tabular-nums text-muted">{suggestedCount}</span>
        </button>
      {/if}
      {#each FILTERS as f (f)}
        <button type="button" aria-pressed={filter === f} onclick={() => { filter = f; }}
          class="spring rounded-sm border px-2 py-0.5 text-[0.68rem] font-bold uppercase tracking-wider focus-visible:outline-none focus-visible:border-neon-red {filter === f ? 'border-neon-red bg-white/5 text-white' : 'border-line text-white/55 hover:text-white'}">
          {strings.filters[f]} <span class="font-mono tabular-nums text-muted">{f === FILTER_ALL ? client.items.length : counts[f] ?? 0}</span>
        </button>
      {/each}
      <button type="button" aria-pressed={filter === FILTER_DAYS} onclick={() => { filter = filter === FILTER_DAYS ? FILTER_ALL : FILTER_DAYS; }}
        class="spring rounded-sm border px-2 py-0.5 text-[0.68rem] font-bold uppercase tracking-wider focus-visible:outline-none focus-visible:border-neon-red {filter === FILTER_DAYS ? 'border-neon-red bg-white/5 text-white' : 'border-line text-white/55 hover:text-white'}">
        {pnlStrings.byDay}
      </button>
      <a href={demoHref(JOURNAL_PAGE)} class="spring ml-auto flex items-center gap-1 rounded-sm border border-line px-2 py-0.5 text-[0.68rem] font-bold tracking-wider text-white/70 uppercase hover:text-white focus-visible:border-neon-red focus-visible:outline-none">
        <ScrollText class="size-3" aria-hidden="true" />{strings.journal}
      </a>
      <a href={demoHref(DECK_PAGE)} class="spring flex items-center gap-1 rounded-sm border border-line px-2 py-0.5 text-[0.68rem] font-bold tracking-wider text-white/70 uppercase hover:text-white focus-visible:border-neon-red focus-visible:outline-none">
        <Layers class="size-3" aria-hidden="true" />{strings.deck}
      </a>
      {#if mode === MODE_WIDE}
        <button type="button" aria-pressed={tab === TAB_SCRIBE} onclick={() => { tab = tab === TAB_SCRIBE ? TAB_PLAY : TAB_SCRIBE; }}
          class="spring flex items-center gap-1 rounded-sm border px-2 py-0.5 text-[0.68rem] font-bold uppercase tracking-wider focus-visible:outline-none focus-visible:border-neon-red {tab === TAB_SCRIBE ? 'border-neon-red text-neon-red' : 'border-line text-white/70 hover:text-white'}">
          <Terminal class="size-3" aria-hidden="true" />{scribeStrings.title}
        </button>
        <button type="button" aria-pressed={detailIsRules} onclick={() => { tab = detailIsRules ? TAB_PLAY : TAB_RULES; }}
          class="spring flex items-center gap-1 rounded-sm border px-2 py-0.5 text-[0.68rem] font-bold uppercase tracking-wider focus-visible:outline-none focus-visible:border-neon-red {detailIsRules ? 'border-neon-red text-neon-red' : 'border-line text-white/70 hover:text-white'}">
          <Scale class="size-3" aria-hidden="true" />{strings.tabs.rules}
        </button>
      {/if}
    </div>
    {#if filter === FILTER_DAYS}
      <DayLedger {record} offline={client.status === STATUS_OFFLINE} selectedId={detailIsRules ? '' : selected?.play.id ?? ''} onPick={pick} />
    {:else}
      <ul class="list-scroll min-h-0 flex-1 overflow-x-hidden overflow-y-auto [scrollbar-gutter:stable]">
        {#each groups as group, i (group.key)}
          <PlayGroup {group} id="play-group-{i}" {i} folded={folded.includes(group.key)} onToggle={() => { folded = toggleFolded(folded, group.key); }}>
            {#each group.items as item (item.play.id)}
              <li>
                <PlayCard {item} selected={!detailIsRules && tab !== TAB_IDEAS && selected?.play.id === item.play.id} onPick={() => pick(item.play.id)} />
              </li>
            {/each}
          </PlayGroup>
        {:else}
          <li class="px-5 py-10 text-sm text-muted">{client.status === 'offline' ? strings.offlineHint : strings.empty}</li>
        {/each}
      </ul>
    {/if}
  </section>
{/snippet}

{#snippet inboxPane()}
  <div data-tour="plays-inbox" class="flex min-h-0 flex-1 flex-col">
    <LinkInbox {client} onPick={pick} />
  </div>
{/snippet}

{#snippet detail()}
  <section aria-label={tab === TAB_PLAYS || tab === TAB_INBOX ? strings.tabs.play : tabName(tab)} class="@container flex min-h-0 flex-col border-line">
    {#if tab === TAB_IDEAS}
      <IdeaBoard client={ideas} {now} onPlay={(id) => { client.refreshPlays().catch(() => {}); pick(id); }} />
    {:else if tab === TAB_SCRIBE}
      {#key client}
        <ScribePanel {runnerUrl} {runnerSecret} providers={client.providers} status={client.status} />
      {/key}
    {:else if detailIsRules}
      <RulesEditor {client} />
    {:else if selected}
      {#key selected.play.id}
        <PlayDetail item={selected} {client} {now} compact={mode !== MODE_WIDE} />
      {/key}
    {:else}
      <p class="px-6 py-10 text-sm text-muted">{client.status === 'offline' ? strings.offlineHint : strings.pickOne}</p>
    {/if}
  </section>
{/snippet}

<div class="flex h-dvh w-full flex-col">
<AppHeader page="plays" />
<!-- A demo recorded before the record existed has none to show: no bar, rather than one that never loads. -->
{#if record || client.status !== STATUS_DEMO}
  <PnlBar {record} {period} {now} onPeriod={(p) => { period = p; remember(STORE_PERIOD, p); }} />
{/if}

{#if mode === MODE_WIDE}
  <div class="relative mx-auto grid min-h-0 w-full max-w-7xl flex-1 grid-cols-[17rem_minmax(0,1fr)] overflow-hidden border-line select-text lg:grid-cols-[21rem_minmax(0,1fr)] xl:border-x desktop-portrait:grid-cols-1! desktop-portrait:grid-rows-[minmax(0,36%)_minmax(0,1fr)] ultrawide:max-w-none ultrawide:grid-cols-[28rem_minmax(0,1fr)]">
    <div class="flex min-h-0 flex-col border-r border-line desktop-portrait:border-r-0">
      {@render offline()}
      {@render playsList()}
    </div>
    <div class="flex min-h-0 flex-col desktop-portrait:border-t desktop-portrait:border-line">
      {@render detail()}
    </div>
    {#if railOpen}
      <button type="button" class="absolute inset-0 z-20 bg-app/50" aria-label={strings.tabs.hideInbox} tabindex="-1"
        onclick={() => { railOpen = false; }} transition:fade={{ duration: SCRIM_FADE_MS }}></button>
    {/if}
    <aside id="inbox-rail" aria-label={strings.tabs.inbox} inert={!railOpen}
      class="inbox-rail absolute inset-y-0 left-0 z-30 flex w-[min(20rem,90%)] flex-col border-r border-line bg-app shadow-2xl ultrawide:w-[24rem] {railOpen ? 'is-open' : ''}">
      <div class="flex items-center justify-end border-b border-line px-2 py-1">
        <button type="button" onclick={() => { railOpen = false; }} aria-label={strings.tabs.hideInbox} title={strings.tabs.hideInbox}
          class="spring grid size-7 place-items-center rounded-sm text-white/60 hover:text-white focus-visible:outline focus-visible:outline-neon-red">
          <PanelLeftClose class="size-4" aria-hidden="true" />
        </button>
      </div>
      {@render inboxPane()}
      <RunnerSettings url={runnerUrl} secret={runnerSecret} onSave={saveRunner} />
    </aside>
  </div>
{:else if mode === MODE_LANDSCAPE}
  <div class="grid min-h-0 w-full flex-1 grid-cols-[3rem_15rem_minmax(0,1fr)] select-text">
    <nav class="theme-flip bg-app text-white flex flex-col items-center gap-1 border-r border-line py-2" aria-label="Sections">
      {#each PHONE_TABS.filter((t) => t.id !== TAB_PLAY) as t (t.id)}
        <button type="button" aria-pressed={tab === t.id || (t.id === TAB_PLAYS && tab === TAB_PLAY)} aria-label={tabName(t.id)} onclick={() => { tab = t.id; }}
          class="spring grid size-9 place-items-center rounded-sm focus-visible:outline focus-visible:outline-neon-red {tab === t.id || (t.id === TAB_PLAYS && tab === TAB_PLAY) ? 'bg-white/5 text-neon-red' : 'text-white/55'}">
          <t.icon class="size-5" aria-hidden="true" />
        </button>
      {/each}
    </nav>
    <div class="flex min-h-0 flex-col border-r border-line">
      {@render offline()}
      {#if tab === TAB_INBOX}{@render inboxPane()}{:else}{@render playsList()}{/if}
    </div>
    {@render detail()}
  </div>
{:else}
  <div class="grid min-h-0 w-full flex-1 grid-rows-[minmax(0,1fr)_auto] select-text">
    <div class="flex min-h-0 flex-col">
      {@render offline()}
      {#if tab === TAB_INBOX}
        {@render inboxPane()}
        <RunnerSettings url={runnerUrl} secret={runnerSecret} onSave={saveRunner} />
      {:else if showList}
        {@render playsList()}
      {:else if showDetail}
        {@render detail()}
      {/if}
    </div>
    <nav data-tour="plays-tabs" class="theme-flip bg-app text-white grid grid-cols-6 border-t border-line" aria-label="Sections">
      {#each PHONE_TABS as t (t.id)}
        {@const alert = t.id === TAB_PLAY && selected ? failing(selected.report).blocks : 0}
        <button type="button" aria-pressed={tab === t.id} onclick={() => { tab = t.id; }}
          class="spring relative flex min-w-0 flex-col items-center gap-0.5 py-2.5 text-[0.6rem] font-bold uppercase tracking-wide focus-visible:bg-white/5 focus-visible:outline-none {tab === t.id ? 'text-neon-red' : 'text-white/55'}">
          <t.icon class="size-5" aria-hidden="true" />
          {tabName(t.id)}
          {#if alert}<span class="absolute top-1.5 right-[calc(50%-1.4rem)] size-1.5 rounded-full bg-warn" aria-hidden="true"></span>{/if}
        </button>
      {/each}
    </nav>
  </div>
{/if}
<AppFooter recorded={client.demoTakenAt} />
</div>
