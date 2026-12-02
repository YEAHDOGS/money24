<script>
  /**
   * The account button at the end of the header and its panel: three tabs, all visible as it opens.
   * Account: who this desk is for, the paper account's figures, the server it talks to, and the lock on phones.
   * Settings: how the site looks (Auto follows the sun, or Light, or Dark), the desktop app's choices
   * (./desktop/ClientMenu.svelte) and, on a server install, the software and its updates (./update/UpdateMenu.svelte).
   * Help: the page's tour, the Terms of Use, a way to reach DOGS and the details a support message needs.
   * It opens on the tab used last. The panel floats, so opening it or changing tab moves nothing on the page.
   * The theme choice and the sunset math live in ./theme.js; the rest of the logic in ./account-panel.js.
   */
  import strings from './account.json';
  import nav from './app-nav.json';
  import { MODES, THEME_EVENT, getMode, setMode, resolve, knowsLocation, shareLocation } from './theme.js';
  import { TABS, TAB_ACCOUNT, TAB_SETTINGS, TAB_HELP, savedTab, saveTab, readAccount, runner, supportDetails } from './account-panel.js';
  import { demoFirst, demoHref } from './demo.js';
  import { tour } from './tour/tour.svelte.js';
  import HeaderPopover from './HeaderPopover.svelte';
  import CircleUser from '@lucide/svelte/icons/circle-user';
  import Settings from '@lucide/svelte/icons/settings';
  import LifeBuoy from '@lucide/svelte/icons/life-buoy';
  import Sun from '@lucide/svelte/icons/sun';
  import Moon from '@lucide/svelte/icons/moon';
  import SunMoon from '@lucide/svelte/icons/sun-moon';
  import MapPin from '@lucide/svelte/icons/map-pin';
  import LockKeyhole from '@lucide/svelte/icons/lock-keyhole';
  import Compass from '@lucide/svelte/icons/compass';
  import ScrollText from '@lucide/svelte/icons/scroll-text';
  import Mail from '@lucide/svelte/icons/mail';
  import ClipboardCopy from '@lucide/svelte/icons/clipboard-copy';
  import Wallet from '@lucide/svelte/icons/wallet';
  import Zap from '@lucide/svelte/icons/zap';
  import ChevronRight from '@lucide/svelte/icons/chevron-right';
  import { isMobileLock, lockApp } from './app-lock/session.js';
  import lockStrings from './app-lock/strings.json';
  import UpdateMenu from './update/UpdateMenu.svelte';
  import ClientMenu from './desktop/ClientMenu.svelte';
  import { updates, releaseName } from './update/update.svelte.js';
  import { fill, pnl, usd } from '../plays/play-format.js';

  const ICONS = { auto: SunMoon, light: Sun, dark: Moon };
  const TAB_ICONS = { [TAB_ACCOUNT]: CircleUser, [TAB_SETTINGS]: Settings, [TAB_HELP]: LifeBuoy };
  const TIME_FORMAT = { hour: 'numeric', minute: '2-digit' };
  const WALLET_PAGE = 'wallet.html';
  const PLAYS_PAGE = 'plays.html';
  const NOTE_MS = 3000; // how long "Copied" stays
  const ACCOUNT_TIMEOUT_MS = 8000; // a server that has not answered by then is shown as not answering
  const HEADING = 'text-[0.62rem] font-bold tracking-[0.2em] text-muted uppercase tv:text-sm';
  const ROW_LINK = 'spring flex min-h-11 w-full items-center gap-3 rounded-sm px-2 py-2 text-left hover:bg-white/5 focus-visible:bg-white/5 focus-visible:outline-none tv:min-h-16';
  const ROW_ICON = 'size-4 shrink-0 text-neon-red tv:size-6';
  const ROW_TITLE = 'block text-sm font-semibold text-white tv:text-lg';
  const ROW_HINT = 'block text-xs leading-snug text-muted tv:text-sm';

  let tab = $state(savedTab());
  let mode = $state(getMode());
  let sun = $state(resolve());
  let located = $state(knowsLocation());
  let denied = $state(false);
  /** @type {{ equity_usd: number, buying_power_usd: number, realized_usd: number } | null} */
  let account = $state.raw(null);
  let offline = $state(false);
  let note = $state('');

  const demo = demoFirst();
  const server = runner();
  const untilText = $derived(new Date(sun.until).toLocaleTimeString([], TIME_FORMAT));
  const nowText = $derived(strings.now.replace('{theme}', strings.themes[sun.theme]).replace('{time}', untilText));
  const release = $derived(updates.info?.current?.tag ? releaseName(updates.info.current.tag) : '');
  const tabIndex = $derived(TABS.indexOf(tab));

  function pick(/** @type {string} */ next) {
    tab = next;
    saveTab(next);
  }

  /** Arrow keys move along the tabs, as a tab list does. */
  function tabKey(/** @type {KeyboardEvent} */ e) {
    const step = { ArrowRight: 1, ArrowLeft: -1 }[e.key];
    if (!step) return;
    e.preventDefault();
    const next = TABS[(tabIndex + step + TABS.length) % TABS.length];
    pick(next);
    /** @type {HTMLElement | null} */ (document.getElementById(`account-tab-${next}`))?.focus();
  }

  function choose(/** @type {string} */ next) {
    setMode(next);
    mode = getMode();
    sun = resolve();
  }

  async function locate() {
    denied = !(await shareLocation());
    located = knowsLocation();
    sun = resolve();
  }

  /** The account figures, read each time the panel opens. */
  async function load() {
    try {
      account = await readAccount(AbortSignal.timeout(ACCOUNT_TIMEOUT_MS));
      offline = !account && !demo;
    } catch {
      offline = true;
    }
  }

  async function copyDetails() {
    try {
      await navigator.clipboard.writeText(supportDetails(release));
      note = strings.help.copied;
    } catch {
      note = strings.help.copyFailed;
    }
    setTimeout(() => (note = ''), NOTE_MS);
  }

  $effect(() => {
    const refresh = () => {
      mode = getMode();
      sun = resolve();
    };
    window.addEventListener(THEME_EVENT, refresh);
    return () => window.removeEventListener(THEME_EVENT, refresh);
  });
</script>

<HeaderPopover icon={CircleUser} label={strings.button} tour="account" badge={updates.ready ? 1 : 0} onopen={load} width="w-80">
  {#snippet children(/** @type {() => void} */ close)}
    <!-- TABS: all three in view from the start; the red mark slides to the one that is open. -->
    <div role="tablist" aria-label={strings.tabsLabel} tabindex="-1" onkeydown={tabKey} class="relative grid grid-cols-3 border-b border-line">
      {#each TABS as t (t)}
        {@const Icon = TAB_ICONS[t]}
        <button type="button" role="tab" id="account-tab-{t}" aria-selected={tab === t} aria-controls="account-pane" tabindex={tab === t ? 0 : -1} onclick={() => pick(t)}
          class="spring flex min-h-11 items-center justify-center gap-1.5 text-xs font-bold tracking-wider uppercase focus-visible:bg-white/5 focus-visible:outline-none tv:min-h-16 tv:text-base {tab === t ? 'text-white' : 'text-white/55 hover:text-white'}">
          <Icon class="size-4 shrink-0 tv:size-6 {tab === t ? 'text-neon-red' : ''}" aria-hidden="true" />{strings.tabs[t]}
        </button>
      {/each}
      <span class="tab-mark pointer-events-none absolute bottom-0 left-0 h-0.5 w-1/3 bg-neon-red" style:--at={tabIndex} aria-hidden="true"></span>
    </div>

    <div id="account-pane" role="tabpanel" aria-labelledby="account-tab-{tab}" class="p-3 tv:p-5">
      {#key tab}
        <div class="pane-in">
          {#if tab === TAB_ACCOUNT}
            <p class="text-base font-bold text-white tv:text-2xl">{strings.account.who}</p>
            <p class="mt-0.5 text-xs leading-snug text-muted tv:text-sm">{demo ? strings.account.demo : strings.account.kind}</p>

            <dl class="mt-3 grid grid-cols-3 gap-2 border-y border-line py-2.5">
              {#each [['equity', account?.equity_usd, usd], ['cash', account?.buying_power_usd, usd], ['realized', account?.realized_usd, pnl]] as [key, value, format] (key)}
                <div class="min-w-0">
                  <dt class="truncate text-[0.62rem] font-bold tracking-wider text-muted uppercase tv:text-sm">{strings.account[key]}</dt>
                  <dd class="truncate font-mono text-sm font-bold tabular-nums tv:text-xl {key === 'realized' && typeof value === 'number' ? (value < 0 ? 'text-bad' : 'text-ok') : 'text-white'}">
                    {typeof value === 'number' ? format(value) : '—'}
                  </dd>
                </div>
              {/each}
            </dl>
            {#if !account}<p class="mt-1.5 text-xs text-muted" role="status">{offline ? strings.account.offline : strings.account.loading}</p>{/if}

            {#if !demo}
              <p class="mt-3 flex items-center justify-between gap-3 text-xs tv:text-base">
                <span class="text-muted">{strings.account.server}</span>
                <span class="min-w-0 truncate font-mono text-white/85" title={server.host}>{server.host}</span>
              </p>
              <p class="mt-1 flex items-center justify-end gap-1.5 text-xs font-semibold tv:text-base {offline ? 'text-bad' : account ? 'text-ok' : 'text-muted'}">
                <span class="size-1.5 rounded-full bg-current" aria-hidden="true"></span>{offline ? strings.account.notConnected : strings.account.connected}
              </p>
            {/if}

            <div class="mt-3 grid grid-cols-2 gap-1">
              <a href={demoHref(PLAYS_PAGE)} class="spring flex items-center justify-center gap-1.5 rounded-sm border border-line px-2 py-2 text-xs font-bold tracking-wide text-white/80 uppercase hover:bg-white/5 hover:text-white focus-visible:outline focus-visible:outline-offset-2 focus-visible:outline-neon-red tv:text-base">
                <Zap class="size-3.5 tv:size-5" aria-hidden="true" />{strings.account.pnl}
              </a>
              <a href={demoHref(WALLET_PAGE)} class="spring flex items-center justify-center gap-1.5 rounded-sm border border-line px-2 py-2 text-xs font-bold tracking-wide text-white/80 uppercase hover:bg-white/5 hover:text-white focus-visible:outline focus-visible:outline-offset-2 focus-visible:outline-neon-red tv:text-base">
                <Wallet class="size-3.5 tv:size-5" aria-hidden="true" />{strings.account.wallet}
              </a>
            </div>

            {#if isMobileLock()}
              <button type="button" onclick={lockApp} class="spring mt-3 flex min-h-11 w-full items-center gap-2 border-t border-line pt-3 text-sm font-bold text-white hover:text-neon-red focus-visible:outline focus-visible:outline-offset-2 focus-visible:outline-neon-red">
                <LockKeyhole class="size-4" aria-hidden="true" />{lockStrings.lock}
              </button>
            {/if}
          {:else if tab === TAB_SETTINGS}
            <h2 class={HEADING}>{strings.appearance}</h2>
            <div role="radiogroup" aria-label={strings.appearance} class="mt-2 grid grid-cols-3 gap-1">
              {#each MODES as m (m)}
                {@const Icon = ICONS[m]}
                <button type="button" role="radio" aria-checked={mode === m} title={strings.modes[m].hint} onclick={() => choose(m)}
                  class="spring flex flex-col items-center gap-1 rounded-sm border px-2 py-2 text-xs font-bold tracking-wide uppercase focus-visible:outline focus-visible:outline-offset-2 focus-visible:outline-neon-red tv:py-3 tv:text-base {mode === m ? 'border-neon-red bg-neon-red/10 text-white' : 'border-line text-white/70 hover:bg-white/5 hover:text-white'}">
                  <Icon class="size-4 tv:size-6 {mode === m ? 'text-neon-red' : ''}" aria-hidden="true" />
                  {strings.modes[m].label}
                </button>
              {/each}
            </div>

            {#if mode === 'auto'}
              <p class="mt-2.5 text-xs leading-snug text-white/80 tv:text-base" aria-live="polite">{nowText}</p>
              {#if located}
                <p class="mt-1 text-xs leading-snug text-muted tv:text-sm">{strings.locationOn}</p>
              {:else}
                <p class="mt-1 text-xs leading-snug text-muted tv:text-sm">{denied ? strings.locationDenied : strings.guess}</p>
                <button type="button" onclick={locate}
                  class="spring mt-2 flex items-center gap-1.5 rounded-sm px-1 py-1 text-xs font-semibold text-white/80 underline decoration-neon-red/70 underline-offset-4 hover:text-white focus-visible:outline focus-visible:outline-offset-2 focus-visible:outline-neon-red tv:text-base">
                  <MapPin class="size-3.5 shrink-0" aria-hidden="true" />{strings.useLocation}
                </button>
              {/if}
            {/if}
            <ClientMenu />
            <UpdateMenu />
          {:else}
            <ul class="-mx-1 grid gap-0.5">
              <li>
                <button type="button" class={ROW_LINK} onclick={() => { close(); tour.restart(); }}>
                  <Compass class={ROW_ICON} aria-hidden="true" />
                  <span class="min-w-0 flex-1"><span class={ROW_TITLE}>{strings.help.tour}</span><span class={ROW_HINT}>{strings.help.tourHint}</span></span>
                  <ChevronRight class="size-4 shrink-0 text-muted" aria-hidden="true" />
                </button>
              </li>
              <li>
                <a href={demoHref(nav.terms.href)} class={ROW_LINK}>
                  <ScrollText class={ROW_ICON} aria-hidden="true" />
                  <span class="min-w-0 flex-1"><span class={ROW_TITLE}>{strings.help.terms}</span><span class={ROW_HINT}>{strings.help.termsHint}</span></span>
                  <ChevronRight class="size-4 shrink-0 text-muted" aria-hidden="true" />
                </a>
              </li>
              <li>
                <a href={nav.footer.dogsUrl} target="_blank" rel="noopener noreferrer" class={ROW_LINK}>
                  <Mail class={ROW_ICON} aria-hidden="true" />
                  <span class="min-w-0 flex-1"><span class={ROW_TITLE}>{strings.help.contact}</span><span class={ROW_HINT}>{strings.help.contactHint}</span></span>
                  <ChevronRight class="size-4 shrink-0 text-muted" aria-hidden="true" />
                </a>
              </li>
              <li>
                <button type="button" class={ROW_LINK} onclick={copyDetails}>
                  <ClipboardCopy class={ROW_ICON} aria-hidden="true" />
                  <span class="min-w-0 flex-1"><span class={ROW_TITLE}>{strings.help.copy}</span><span class={ROW_HINT}>{strings.help.copyHint}</span></span>
                </button>
              </li>
            </ul>
            <p class="mt-2 min-h-4 text-xs text-ok tv:text-sm" role="status">{note}</p>
            <p class="mt-1 border-t border-line pt-2 font-mono text-[0.7rem] text-muted tv:text-sm">{release ? fill(strings.help.release, { tag: release }) : strings.help.noRelease}</p>
          {/if}
        </div>
      {/key}
    </div>
  {/snippet}
</HeaderPopover>

<style>
  /* The red mark under the open tab slides across: transform only, so nothing else moves. */
  .tab-mark {
    transform: translateX(calc(var(--at, 0) * 100%));
    transition: transform 200ms cubic-bezier(0.34, 1.56, 0.64, 1);
  }
  /* A tab's page rises in. The panel floats, so its new height pushes nothing on the page. */
  .pane-in {
    animation: pane-in 180ms cubic-bezier(0.22, 1, 0.36, 1) both;
  }
  @keyframes pane-in {
    from {
      opacity: 0;
      transform: translateY(4px);
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .tab-mark,
    .pane-in {
      transition: none;
      animation: none;
    }
  }
</style>
