<script>
  /**
   * The six stock markets in one strip above the stories: each market's name, how many stories it has
   * open, and the headline it leads with. Whatever is loudest this hour, every market keeps its tile.
   */
  import strings from './stories.json';

  /** @type {{ leads: { id: string, name: string, stories: number, story: import('./stories-client.svelte.js').Story | undefined }[], openId: number, onPick: (story: import('./stories-client.svelte.js').Story) => void }} */
  let { leads, openId, onPick } = $props();

  const ANGLE_TONE = { bullish: 'bg-ok', bearish: 'bg-bad', mixed: 'bg-warn' };
  const ANGLE_QUIET = 'bg-line';
</script>

<ul class="grid grid-cols-2 gap-px border-b border-line bg-line md:grid-cols-3 landscape-phone:grid-cols-6! ultrawide:grid-cols-6 tv:grid-cols-6" aria-label={strings.sagas.markets}>
  {#each leads as lead, i (lead.id)}
    <li class="cal-rise min-w-0 bg-app" style:--i={i}>
      <button type="button" disabled={!lead.story} aria-pressed={!!lead.story && openId === lead.story.id} onclick={() => lead.story && onPick(lead.story)}
        class="spring relative grid w-full gap-0.5 px-3 py-1.5 text-left hover:bg-white/5 focus-visible:bg-white/5 focus-visible:outline-none disabled:hover:bg-transparent short:py-1 lg:px-4 tv:px-5 tv:py-3 {lead.story && openId === lead.story.id ? 'bg-white/5' : ''}">
        <span class="absolute inset-y-0 left-0 w-0.5 {ANGLE_TONE[lead.story?.angle.label ?? ''] ?? ANGLE_QUIET}" aria-hidden="true"></span>
        <span class="flex items-baseline justify-between gap-2">
          <span class="truncate text-[0.6rem] font-bold tracking-[0.16em] text-white/80 uppercase tv:text-xs">{strings.sagas.short[lead.id] ?? lead.name}</span>
          <span class="font-mono text-[0.62rem] tabular-nums text-muted tv:text-xs">{lead.stories}</span>
        </span>
        <span class="truncate text-xs leading-snug md:line-clamp-2 md:whitespace-normal landscape-phone:line-clamp-1! tv:text-sm {lead.story ? 'text-white' : 'text-muted'}" title={lead.story?.title}>
          {lead.story?.title ?? strings.sagas.quiet}
        </span>
      </button>
    </li>
  {/each}
</ul>
