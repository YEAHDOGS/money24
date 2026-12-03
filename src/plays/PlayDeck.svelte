<script>
  /**
   * The strategy a play follows, as the deck's own playing cards: the cards that cover it (the desk that
   * found it, the option's side), drawn exactly as on the Strategies page. Tapping a card opens it there.
   */
  import strings from './strings.json';
  import StratCard from '../strats/StratCard.svelte';
  import { cardsFor } from '../strats/strats-data.js';
  import { demoHref } from '../lib/demo.js';

  /** @type {{ play: any }} */
  let { play } = $props();

  const STRATS_PAGE = 'strats.html';
  const LABEL = 'text-[0.62rem] font-bold uppercase tracking-[0.18em] text-muted';

  const cards = $derived(cardsFor(play));
</script>

{#if cards.length}
  <section class="mt-3" aria-labelledby="play-deck">
    <h3 id="play-deck" class={LABEL}>{strings.strategy.title}</h3>
    <ul class="mt-2 grid grid-cols-[repeat(auto-fill,minmax(9.5rem,10.5rem))] gap-3 tv:grid-cols-[repeat(auto-fill,minmax(13rem,15rem))] tv:gap-5">
      {#each cards as card, i (card.id)}
        <li>
          <StratCard {card} live={0} chances={0} selected={false} deal={i}
            onpick={() => location.assign(`${demoHref(STRATS_PAGE)}#${encodeURIComponent(card.id)}`)} />
        </li>
      {/each}
    </ul>
  </section>
{/if}
