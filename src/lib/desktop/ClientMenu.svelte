<script>
  /**
   * The desktop client's settings, in the account panel: where the window goes when it is minimized (the
   * taskbar or the system tray) and the address of the server it opens. Shown only inside the desktop app
   * (src/tauri/src/client.rs); in a browser or on the phone there is no such choice, so nothing renders.
   */
  import strings from './strings.json';
  import Minimize2 from '@lucide/svelte/icons/minimize-2';
  import PanelBottom from '@lucide/svelte/icons/panel-bottom';

  const COMMAND_GET = 'client_settings';
  const COMMAND_SET = 'set_minimize_to_tray';
  const COMMAND_SERVER = 'set_server_url';
  const SERVER_IDLE = 'hint';
  const SERVER_SAVED = 'saved';
  const SERVER_CLEARED = 'cleared';
  const SERVER_FAILED = 'failed';
  const CHOICES = [
    { key: 'taskbar', tray: false, icon: PanelBottom },
    { key: 'tray', tray: true, icon: Minimize2 },
  ];

  /** @type {{ invoke: (command: string, args?: object) => Promise<any> } | null} */
  const native = /** @type {any} */ (globalThis).__TAURI__?.core ?? null;

  /** @type {boolean | null} null until the app answers, and for good outside the desktop app */
  let toTray = $state(null);
  let failed = $state(false);
  let server = $state('');
  let serverNote = $state(SERVER_IDLE);

  $effect(() => {
    native
      ?.invoke(COMMAND_GET)
      .then((/** @type {{ minimize_to_tray: boolean, server_url?: string }} */ s) => {
        toTray = s.minimize_to_tray;
        server = s.server_url ?? '';
      })
      .catch(() => (toTray = null));
  });

  async function choose(/** @type {boolean} */ tray) {
    const before = toTray;
    toTray = tray;
    try {
      await native?.invoke(COMMAND_SET, { on: tray });
      failed = false;
    } catch {
      toTray = before;
      failed = true;
    }
  }

  /** Saves the server address and goes there, unless the window is already on that server. */
  async function connect(/** @type {SubmitEvent} */ event) {
    event.preventDefault();
    try {
      const saved = await native?.invoke(COMMAND_SERVER, { url: server });
      server = saved.server_url;
      serverNote = server ? SERVER_SAVED : SERVER_CLEARED;
      if (server && new URL(server).origin !== location.origin) location.href = server;
    } catch {
      serverNote = SERVER_FAILED;
    }
  }
</script>

{#if toTray !== null}
  <section class="mt-3 border-t border-line pt-3 tv:mt-5 tv:pt-5" aria-label={strings.title}>
    <h2 class="text-[0.62rem] font-bold tracking-[0.2em] text-muted uppercase tv:text-sm">{strings.title}</h2>
    <p class="mt-2 text-xs text-white/80 tv:text-base" id="client-minimize">{strings.minimize}</p>
    <div role="radiogroup" aria-labelledby="client-minimize" class="mt-1.5 grid grid-cols-2 gap-1">
      {#each CHOICES as c (c.key)}
        {@const Icon = c.icon}
        <button type="button" role="radio" aria-checked={toTray === c.tray} title={strings.options[c.key].hint} onclick={() => choose(c.tray)}
          class="spring flex items-center justify-center gap-1.5 rounded-sm border px-2 py-2 text-xs font-bold tracking-wide uppercase focus-visible:outline focus-visible:outline-offset-2 focus-visible:outline-neon-red tv:py-3 tv:text-base {toTray === c.tray ? 'border-neon-red bg-neon-red/10 text-white' : 'border-line text-white/70 hover:bg-white/5 hover:text-white'}">
          <Icon class="size-4 tv:size-6 {toTray === c.tray ? 'text-neon-red' : ''}" aria-hidden="true" />
          {strings.options[c.key].label}
        </button>
      {/each}
    </div>
    <p class="mt-2 text-xs leading-snug text-muted tv:text-sm" aria-live="polite">{failed ? strings.failed : strings.note}</p>
    <form class="mt-3 grid grid-cols-[minmax(0,1fr)_auto] gap-1" onsubmit={connect}>
      <label for="client-server" class="col-span-2 text-xs text-white/80 tv:text-base">{strings.server.label}</label>
      <input id="client-server" type="url" inputmode="url" autocomplete="off" spellcheck="false" placeholder={strings.server.placeholder} bind:value={server} aria-describedby="client-server-note"
        class="min-w-0 rounded-sm border border-line bg-transparent px-2 py-2 font-mono text-xs text-white placeholder:text-muted focus-visible:border-neon-red focus-visible:outline-none tv:py-3 tv:text-base" />
      <button type="submit"
        class="spring rounded-sm border border-line px-3 py-2 text-xs font-bold tracking-wide text-white/70 uppercase hover:bg-white/5 hover:text-white focus-visible:outline focus-visible:outline-offset-2 focus-visible:outline-neon-red tv:py-3 tv:text-base">{strings.server.save}</button>
      <p id="client-server-note" class="col-span-2 text-xs leading-snug tv:text-sm {serverNote === SERVER_FAILED ? 'text-bad' : 'text-muted'}" aria-live="polite">{strings.server[serverNote]}</p>
    </form>
  </section>
{/if}
