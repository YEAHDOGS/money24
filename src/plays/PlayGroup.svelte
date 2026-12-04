<script>
  /**
   * One group of the plays list: a header that stays at the top while its plays scroll, naming the
   * news story or the strategy they belong to, and the plays folding away under it.
   */
  import strings from './strings.json';
  import { KIND_NEWS, KIND_STRATEGY } from './play-groups.js';
  import ChevronDown from '@lucide/svelte/icons/chevron-down';
  import Newspaper from '@lucide/svelte/icons/newspaper';
  import Layers from '@lucide/svelte/icons/layers';
  import Hand from '@lucide/svelte/icons/hand';

  /**
   * @type {{ group: import('./play-groups.js').Group, id: string, folded: boolean, i?: number, onToggle: () => void, children: import('svelte').Snippet }}
   * id: unique in the page, for the header and the body it controls; i: its place in the reveal stagger
   */
  let { group, id, folded, i = 0, onToggle, children } = $props();

  const TONE = { [KIND_NEWS]: 'text-kind-news', [KIND_STRATEGY]: 'text-neon-red' };
  const TONE_OWN = 'text-white/75';

  const Icon = $derived(group.kind === KIND_NEWS ? Newspaper : group.kind === KIND_STRATEGY ? Layers : Hand);
</script>

<li class="reveal" style="--i:{i}">
  <h3 {id} class="sticky top-0 z-10 border-b border-line bg-card">
    <button type="button" aria-expanded={!folded} aria-controls="{id}-body" title={folded ? strings.groups.unfold : strings.groups.fold} onclick={onToggle}
      class="spring grid w-full grid-cols-[minmax(0,1fr)_auto_auto] items-center gap-x-2 gap-y-0.5 px-3 py-2 text-left hover:bg-card-hover focus-visible:bg-card-hover focus-visible:outline-none lg:px-4 tv:py-3">
      <span class="flex items-center gap-1 text-[0.6rem] font-bold tracking-[0.16em] uppercase tv:text-xs {TONE[group.kind] ?? TONE_OWN}">
        <Icon class="size-3 tv:size-4" aria-hidden="true" />{strings.groups.kinds[group.kind]}
      </span>
      <span class="font-mono text-[0.68rem] whitespace-nowrap tabular-nums text-muted tv:text-sm">
        {group.count}{#if group.active}<span class="mx-1" aria-hidden="true">·</span><span class="text-paper">{group.active}</span>{/if}
      </span>
      <ChevronDown class="size-4 shrink-0 text-muted transition-transform duration-200 {folded ? '' : 'rotate-180 text-neon-red'}" aria-hidden="true" />
      <span class="col-span-3 line-clamp-2 text-xs/snug font-bold text-white tv:text-base" title={group.title}>{group.title}</span>
      {#if group.note}<span class="col-span-3 text-[0.68rem]/snug text-muted tv:text-sm {folded ? 'truncate' : 'line-clamp-2'}" title={group.note}>{group.note}</span>{/if}
    </button>
  </h3>
  <div id="{id}-body" class="fold" class:is-open={!folded}>
    <div class="fold-inner"><ul class="divide-y divide-line border-b border-line">{@render children()}</ul></div>
  </div>
</li>
