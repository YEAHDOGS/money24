<script>
  /**
   * The one header every Money 24 page wears, the Terms of Use included: the work-in-progress
   * notice, then the wordmark (home) and the page's section, the page's own tools (a search box),
   * and the same nav to every app in the same order. It also carries the update notice, which floats in
   * the corner when the server has a newer release waiting. A page says it is offline in its own body.
   * Nothing in it changes size from page to page: the row has one height and the tabs are equally wide.
   * So moving between pages moves nothing.
   * One slim row from tablet up; on phones the nav goes full width under the wordmark and the
   * tools take a third row. The page list lives in app-nav.json.
   */
  import nav from './app-nav.json';
  import NoticeBar from './NoticeBar.svelte';
  import AccountMenu from './AccountMenu.svelte';
  import PitBell from './PitBell.svelte';
  import Tour from './tour/Tour.svelte';
  import UpdateToast from './update/UpdateToast.svelte';
  import { demoHref } from './demo.js';
  import House from '@lucide/svelte/icons/house';
  import Zap from '@lucide/svelte/icons/zap';
  import Wallet from '@lucide/svelte/icons/wallet';
  import ChartCandlestick from '@lucide/svelte/icons/chart-candlestick';
  import Newspaper from '@lucide/svelte/icons/newspaper';
  import ListOrdered from '@lucide/svelte/icons/list-ordered';

  /**
   * @type {{
   *   page: 'home' | 'plays' | 'desk' | 'deck' | 'markets' | 'news' | 'wallet' | 'scoreboard' | 'terms',
   *   tools?: import('svelte').Snippet,
   * }}
   */
  let { page, tools } = $props();

  const HOME = './';
  const ICONS = { home: House, plays: Zap, markets: ChartCandlestick, news: Newspaper, wallet: Wallet, scoreboard: ListOrdered };
  /** A tab is the current one on its own page and on the pages filed under it (the journal, under Plays). */
  const owns = (/** @type {any} */ p) => p.id === page || (p.also ?? []).includes(page);

  const current = $derived(page === nav.terms.id ? nav.terms : nav.pages.find(owns));
</script>

<!-- Above the page (relative z-40): a page part that lifts itself (a chart, a search list) must never paint over the header's panels. -->
<div class="app-header relative z-40 bg-app">
  <NoticeBar />
  <header class="border-b border-line">
    <div class="mx-auto flex max-w-7xl flex-wrap items-center gap-x-3 gap-y-1 px-3 py-1.5 sm:h-12 sm:flex-nowrap sm:px-4 sm:py-0 lg:px-6 short:sm:h-10 ultrawide:max-w-none tv:h-20">
      <a href={demoHref(HOME)} aria-label={nav.home} class="spring group flex h-8 shrink-0 items-center rounded-sm focus-visible:outline focus-visible:outline-offset-4 focus-visible:outline-neon-red short:h-6">
        <span class="text-xl leading-none font-extrabold tracking-tight whitespace-nowrap short:text-base md:text-2xl tv:text-4xl">
          {nav.brand}<span class="text-neon-red">{nav.brandAccent}</span><span
            class="ml-1.5 align-middle text-[0.6rem] font-bold tracking-[0.3em] text-muted transition-colors duration-150 group-hover:text-white/80 max-[399px]:hidden tv:text-sm">{current?.section}</span>
        </span>
      </a>

      {#if tools}
        <div class="order-2 flex min-w-0 basis-full items-center sm:order-none sm:flex-1 sm:basis-auto">{@render tools()}</div>
      {:else}
        <span class="flex-1" aria-hidden="true"></span>
      {/if}

      <!-- NAV: equal columns, so every tab is as wide as the widest. Phones: a full-width row under the wordmark; page tools go below it. -->
      <nav aria-label={nav.label} data-tour="nav" class="shrink-0 max-sm:order-1 max-sm:-mx-1 max-sm:basis-full">
        <ul class="grid auto-cols-fr grid-flow-col items-center gap-0.5">
          {#each nav.pages as p (p.id)}
            {@const Icon = ICONS[p.id]}
            {@const here = owns(p)}
            <li>
              <a href={demoHref(p.href)} aria-current={here ? 'page' : undefined} title={p.label}
                class="spring nav-link relative flex items-center justify-center gap-1.5 rounded-sm px-2 py-1.5 text-xs font-bold tracking-wider uppercase max-sm:flex-col max-sm:gap-0.5 max-sm:px-1.5 max-sm:py-1 max-sm:text-[0.6rem] max-sm:tracking-normal hover:bg-white/5 focus-visible:bg-white/5 focus-visible:outline-none short:py-1 tv:px-4 tv:py-3 tv:text-base {here ? 'text-white' : 'text-white/55 hover:text-white'}">
                <Icon class="size-4 shrink-0 transition-transform duration-150 tv:size-6 {here ? 'scale-110 text-neon-red' : ''}" aria-hidden="true" />
                <span class="sm:max-lg:sr-only">{p.label}</span>
                <span class="nav-mark pointer-events-none absolute inset-x-2 -bottom-px h-0.5 bg-neon-red {here ? 'is-here' : ''}" aria-hidden="true"></span>
              </a>
            </li>
          {/each}
        </ul>
      </nav>

      <!-- THE PIT and ACCOUNT: icon buttons. The end of row 1 on phones, the end of the row from tablet up. -->
      <div class="flex shrink-0 items-center gap-x-3 max-sm:ml-auto">
        <PitBell />
        <AccountMenu />
      </div>
    </div>
  </header>
</div>

<UpdateToast />

<!-- The demo's first-run tour. The Terms of Use are read, not toured. -->
{#if page !== nav.terms.id}
  <Tour {page} />
{/if}

<style>
  /* Between pages the browser carries the header across as one piece (view transitions, see
     src/styles/shell.css): the header holds still while the red mark slides to the new tab. */
  .app-header {
    view-transition-name: m24-header;
  }
  .nav-mark.is-here {
    view-transition-name: m24-nav-mark;
  }

  /* The red mark under the current page draws in from the middle; a hovered link previews it. */
  .nav-mark {
    transform: scaleX(0);
    transition: transform 150ms cubic-bezier(0.34, 1.56, 0.64, 1);
  }
  .nav-mark.is-here {
    transform: scaleX(1);
  }
  .nav-link:hover .nav-mark:not(.is-here),
  .nav-link:focus-visible .nav-mark:not(.is-here) {
    transform: scaleX(0.35);
  }
  @media (prefers-reduced-motion: reduce) {
    .nav-mark {
      transition: none;
    }
  }
</style>
