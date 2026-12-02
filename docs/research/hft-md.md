# hft.md: what it teaches and what Money 24 took from it

Studied Dec 2, 2026. Source: https://hft.md/jane-street/ and the rest of the site: the 21-lesson course
(`/learn/`), the 50-question bank (`/questions/`), the Jane Street terminal (`/js-live/`) and the
resources page. hft.md is an independent free course adapted from MIT Sloan's *Quant Bible*. It is not
affiliated with Jane Street, and its paid ebook (`/claude-quant/`) was not read.

## What the site actually contains

- **`/jane-street/` is a directory, not a strategy page.** It lists 97 links: the Probability & Markets
  guide, Figgie, puzzles, Kaggle contests, podcasts, OCaml libraries, magic-trace, jobs. It contains no
  entry rule, threshold or formula.
- **The trading material is in the course.** Lessons 17 to 21 cover market making, market-making
  cases, a dice market game, the Kelly criterion and HFT microstructure. Lessons 1 to 16 cover
  probability, statistics, regression, regularization, PCA, causal inference and three case studies.
- **`/js-live/`** is a dashboard of Jane Street's public filings: 13F (quarterly, up to 45 days late),
  13G 5% stakes, FINRA off-exchange volume (weekly, about two weeks late), Rule 605/606, Cboe Lead
  Market Maker ETFs. The site itself labels its holdings as "usually market-making stock" and options
  as "usually a hedge, not a bet". The 13F covers only quarter-end long positions.

## The ideas, and where each landed

| Idea (lesson) | The rule | In Money 24 |
|---|---|---|
| Kelly criterion (20) | f* = p − q/b; half Kelly keeps ~75% of the growth with far smaller drawdowns; past 2× Kelly growth goes to zero | **Built.** Kalshi desk sizes every strategy that gives a chance by half Kelly under its own stake (`engine/predict/kelly.go`). Every play carries a Kelly read at the DOGS odds and the `kelly_size` warning (`engine/plays/kelly.go`). |
| Significance of a record (6, 7) | Sharpe t ≈ S·√years; profit beats noise once n ≫ (σ/e)² | **Built.** Scoreboard rows carry a t-stat and the results needed, (z·sd/mean)². |
| Count what you tried (9, 10) | Testing many rules, some pass by luck; overlapping windows fake significance | **Built.** A pass needs the lower bound at 0.05/k for the k strategies scored together (Bonferroni). One lucky strategy in thirty stays *promising*. |
| Market making (17, 18, 19) | Quote theo ± (base + k·σ); skew mid by −skew·position; move a lot early and less once bracketed; fills are information | **Card only** (Make the Market). The desks take prices; they do not quote. See next steps. |
| Per-fill economics (21) | E[PnL per fill] ≈ half-spread − adverse move after the fill − fees + rebates | Not built. The markout measure below is how Money 24 would find its own adverse selection. |
| Microprice and imbalance (21) | microprice = (b·Q_a + a·Q_b)/(Q_a + Q_b); imbalance = (Q_b − Q_a)/(Q_b + Q_a) | Not built. A seconds-scale signal; it fits an entry-timing filter, not the hold periods Money 24 trades. |
| Speed (21) | Queue position, cancelling stale quotes, cross-venue arbitrage | **Out of scope.** ARCHITECTURE.md rules out HFT; a seconds-to-minutes runner cannot win these races. |
| Bias–variance, ridge, PCA (8 to 12) | Beat a linear baseline out of sample or don't ship; ~2,500 daily points can't carry 500 parameters | Already the house rule in spirit (the scoreboard's pass gate). Walk-forward and purged CV are not on the site. |
| Selection bias, controls (13) | Regress outcome on treatment plus known factors before crediting a signal | Not built: signal attribution in the scoreboard (does a source still win after controlling for market move and volatility?). |
| Exploration vs exploitation (JS question 11) | Beta posteriors, Thompson sampling or UCB across unknown edges | Not built. The natural home is how the desks split capital across strategies with short records. |

## Next steps, in the order they pay

1. **Markout per fill.** Record each paper fill's mark at +1, +5 and +30 minutes (Kalshi bid, option
   mid, coin price). The average move against the fill is the adverse-selection term from lesson 21,
   per strategy. It is the cheapest way to learn whether a desk is the one being picked off, and it
   is the first number a quoting strategy needs.
2. **Paper quoting on Kalshi.** A strategy kind that rests a bid at theo − width (width from the
   strategy's own uncertainty, skewed by what the desk already holds) and fills only when a public
   trade prints *through* the bid, which is the conservative fill model. Kalshi charges makers less
   than takers, and the weather and daily strategies already give a theo. Needs resting orders in the
   paper book, which is append-only today.
3. **Correlation-aware Kelly.** Kelly for many bets is Σ⁻¹μ (lesson 20). The desk already allows one
   position per event; the known gap (BTC, ETH and SOL closing the same hour; New York, Newark and
   Trenton weather) is exactly where per-bet Kelly over-stakes.
4. **Thompson-sampling allocation.** Give each strategy a Beta posterior on its win rate against its
   break-even rate, and let the daily stake follow the posterior's chance of beating break-even,
   instead of equal fixed stakes.
5. **Factor-controlled attribution.** On the scoreboard, regress each strategy's returns on the day's
   SPY move and VIX change; show the intercept's t-stat. A strategy whose edge is just market
   exposure shows up at once.
6. **Large-holder filings in newsd.** An EDGAR current-filings feed for Schedule 13G/13D would add 5%
   stakes as filings. It is low value for timing: the site itself says a market maker's stakes are
   mostly hedges and inventory. Verify the EDGAR form-type filter before adding it.
7. **Microprice entry timing.** For the crypto desk, where Coinbase's level-1 book is free: delay a
   limit entry while imbalance leans hard against it. Prove it on paper first; it may be noise at
   the desk's holding periods.
