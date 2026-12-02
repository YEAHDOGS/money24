<script>
  /**
   * A card's steps played as a short comic strip: one big panel at a time, with numbered dots to jump to
   * any step. With "Keep moving" it also pages itself every few seconds. Panels slide in; the strip keeps
   * one height, so nothing under it moves.
   */
  import strings from './strings.json';
  import { suitOf } from './suits.js';
  import { REDUCED_MOTION, motion } from './motion.svelte.js';

  /** @type {{ card: any }} */
  let { card } = $props();

  const STEP_MS = 3200;
  const suit = $derived(suitOf(card.suit));
  const Icon = $derived(suit.icon);
  let at = $state(0);
  let held = $state(false);

  $effect(() => {
    if (!motion.loop || REDUCED_MOTION) return;
    const timer = setInterval(() => {
      if (!held) at = (at + 1) % card.steps.length;
    }, STEP_MS);
    return () => clearInterval(timer);
  });
</script>

{#if card.steps.length}
  <div class="min-w-0" onpointerenter={() => (held = true)} onpointerleave={() => (held = false)} role="group" aria-label={strings.detail.story}>
    <div class="relative grid h-36 overflow-hidden rounded-sm border border-line {suit.soft} tv:h-56">
      {#key at}
        <div class="panel-in col-start-1 row-start-1 flex items-center gap-4 px-4 tv:gap-8 tv:px-8">
          <span class="grid size-14 shrink-0 place-items-center rounded-full border-2 font-mono text-2xl font-extrabold {suit.border} {suit.text} tv:size-24 tv:text-5xl">{at + 1}</span>
          <p class="text-base leading-snug font-semibold text-white tv:text-2xl">{card.steps[at]}</p>
          <Icon class="absolute right-3 bottom-3 size-10 opacity-15 {suit.text} tv:size-16" aria-hidden="true" />
        </div>
      {/key}
      {#key at}<span class="stripe absolute top-0 right-0 h-full w-1 tv:w-1.5 {suit.bg}" class:stripe-paging={motion.loop} style:animation-play-state={held ? 'paused' : 'running'} aria-hidden="true"></span>{/key}
    </div>
    <div class="mt-2 flex items-center gap-2">
      {#each card.steps as _, i (i)}
        <button type="button" aria-label={strings.story.go.replace('{n}', String(i + 1))} aria-current={i === at ? 'step' : undefined} onclick={() => { at = i; held = true; }}
          class="spring grid size-7 place-items-center rounded-full border font-mono text-xs font-bold focus-visible:outline focus-visible:outline-offset-2 focus-visible:outline-neon-red tv:size-10 tv:text-base {i === at ? `${suit.border} ${suit.text}` : 'border-line text-muted hover:text-white'}">{i + 1}</button>
      {/each}
      <span class="ml-auto text-[0.7rem] text-muted tv:text-sm">{strings.story.step.replace('{n}', String(at + 1)).replace('{of}', String(card.steps.length))}</span>
    </div>
  </div>
{/if}

<style>
  /* Each step flips down from its top edge, like turning a notecard on a ring. */
  .panel-in {
    transform-origin: top center;
    backface-visibility: hidden;
    animation: panel-in 520ms cubic-bezier(0.34, 1.3, 0.64, 1) both;
  }
  @keyframes panel-in {
    from {
      opacity: 0;
      transform: perspective(700px) rotateX(-95deg);
    }
    40% {
      opacity: 1;
    }
  }
  /* The stripe down the card's right edge fills top to bottom once as a step opens, then stays. With "Keep
     moving" it fills over each step's time, so it is clear when the next one comes. */
  .stripe {
    transform-origin: top center;
    animation: stripe-fill 2000ms cubic-bezier(0.45, 0, 0.55, 1) both;
  }
  .stripe-paging {
    animation: stripe-fill 3200ms linear both;
  }
  @keyframes stripe-fill {
    from {
      transform: scaleY(0);
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .panel-in,
    .stripe {
      animation: none;
    }
  }
</style>
