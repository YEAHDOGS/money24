// What each suit and rarity looks like: an icon and theme-token classes, written out in full so Tailwind
// finds them. Shared by the card face (StratCard.svelte) and the opened card (StratDetail.svelte).
import Zap from '@lucide/svelte/icons/zap';
import Tornado from '@lucide/svelte/icons/tornado';
import Coins from '@lucide/svelte/icons/coins';
import CalendarClock from '@lucide/svelte/icons/calendar-clock';
import Fish from '@lucide/svelte/icons/fish';
import Target from '@lucide/svelte/icons/target';
import Shield from '@lucide/svelte/icons/shield';
import Dices from '@lucide/svelte/icons/dices';

export const SUITS = {
  momentum: { icon: Zap, text: 'text-warn', bg: 'bg-warn', soft: 'bg-warn/12', border: 'border-warn', stroke: 'stroke-warn', fill: 'fill-warn' },
  volatility: { icon: Tornado, text: 'text-kind-insider', bg: 'bg-kind-insider', soft: 'bg-kind-insider/12', border: 'border-kind-insider', stroke: 'stroke-kind-insider', fill: 'fill-kind-insider' },
  income: { icon: Coins, text: 'text-kind-news', bg: 'bg-kind-news', soft: 'bg-kind-news/12', border: 'border-kind-news', stroke: 'stroke-kind-news', fill: 'fill-kind-news' },
  event: { icon: CalendarClock, text: 'text-kind-macro', bg: 'bg-kind-macro', soft: 'bg-kind-macro/12', border: 'border-kind-macro', stroke: 'stroke-kind-macro', fill: 'fill-kind-macro' },
  flow: { icon: Fish, text: 'text-kind-central-bank', bg: 'bg-kind-central-bank', soft: 'bg-kind-central-bank/12', border: 'border-kind-central-bank', stroke: 'stroke-kind-central-bank', fill: 'fill-kind-central-bank' },
  edge: { icon: Target, text: 'text-paper', bg: 'bg-paper', soft: 'bg-paper/12', border: 'border-paper', stroke: 'stroke-paper', fill: 'fill-paper' },
  shield: { icon: Shield, text: 'text-ok', bg: 'bg-ok', soft: 'bg-ok/12', border: 'border-ok', stroke: 'stroke-ok', fill: 'fill-ok' },
  wild: { icon: Dices, text: 'text-neon-red', bg: 'bg-neon-red', soft: 'bg-neon-red/12', border: 'border-neon-red', stroke: 'stroke-neon-red', fill: 'fill-neon-red' },
};
export const SUIT_ORDER = Object.keys(SUITS);

/** The frame a card wears by rarity; the rare and legendary ones also catch the light (foil). */
export const RARITIES = {
  common: { border: 'border-line', gem: 'text-muted', foil: false },
  uncommon: { border: 'border-ok/50', gem: 'text-ok', foil: false },
  rare: { border: 'border-paper/70', gem: 'text-paper', foil: true },
  legendary: { border: 'border-neon-red', gem: 'text-neon-red', foil: true },
};

/** A suit or rarity the page does not know falls back to the plainest one. */
export const suitOf = (/** @type {string} */ suit) => SUITS[suit] ?? SUITS.edge;
export const rarityOf = (/** @type {string} */ rarity) => RARITIES[rarity] ?? RARITIES.common;
