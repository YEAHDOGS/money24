# Tuning events

A **tuning event** is a move Money 24 should have caught and did not. Each one is filed with the
evidence, and replayed against the engine on every test run, so a miss that was fixed stays fixed.

The record is `engine/tuning/events.json`. The replay is `engine/plays/tuning_test.go`:

```sh
cd engine
go test ./plays -run Tuning -v
```

## What is on file

| Event | The tell | What moved | Caught now? |
|---|---|---|---|
| FAA ground stop, Nov 13 | The ground stop itself, on every outlet in minutes | AAL -9.6%, UAL -7.6%, DAL -7.2% over the next week | Yes, when two AI apps agree: the headlines alone take no side |
| Nvidia reinstates Jensen Huang, Nov 23 | Nine days of public pressure on the board, from Nov 14 | NVDA +31.5% over a weekend | No. An open question is not something the desk can play yet |
| NSA post-quantum notice, Dec 2 | The NSA's own page at 9:34 AM New York | CRWD, PANW, ZS +13 to 15% at the next open | Yes, on the day of the notice, when two AI apps agree |
| Bitcoin sinks overnight, Dec 3 | Bitcoin's own price from midnight New York | BTC -11.5%, MSTR -15.5%, IBIT -12.6% by 3:45 PM | Yes: an alert at 3 AM, and MSTR puts at the open. The open was too late to pay |

## What the four taught

1. **The tell is a primary source, and it is quiet.** The NSA notice had three headlines at noon and
   the stocks had six hours left. The finder used to wait for a crowd. A story holding an agency's
   own notice now reads `early` for eight hours and clears a lower attention bar
   (`primary_attention`, 20).
2. **A notice names no company.** Agency news reaches stocks only through the link map
   (`engine/news/links.json`). The finder now plays a story through its linked stocks
   (`through_links`), choosing the one moving furthest among those trading above their pace.
3. **Headlines often take no side.** "NSA advises" is neither bullish nor bearish by word count.
   The finder now asks the AI apps signed in on the server which way the story's stocks move
   (`ai_read`). Two must agree, they can only choose among stocks the link map already holds, and a
   stock moving the other way is never played. At most 40 stories a day are asked.
4. **Price leads the news overnight.** Bitcoin was 4.8% down an hour before MSTR's first pre-market
   print, and the server's own news desk had grouped the story by 12:48 AM. newsd's move board (`GET /api/moves`) reads every linked instrument at every hour, and
   m24d raises an alert for each chain past its bar (`GET /api/alerts`, the bell on every page, and
   Telegram when a bot is set: docs/RUNNING.md).
5. **One cause can have two legs.** The Dec 2 notice lifted security stocks and sank bitcoin. The
   `QUANTUM` tag now carries both, with bitcoin and MSTR against the story.
6. **By the open it can be over.** MSTR was at 71 fifteen minutes after the open and at 71 near the
   close. The record says so: a tuning event states what would have paid and what would not.

## The idea desk against the four

The idea desk (docs/PLAYS.md, item 9) was put in front of the same four hours with real AI apps on
Dec 3: each event's headlines and quotes as they stood, among a day's unrelated stories, with every
story that touches an event removed so nothing tells the apps how it ended.

```sh
cd engine
M24_IDEAS_LIVE=1 M24_IDEAS_BOARD=stories.json go test ./plays -run TestIdeasLive -v
```

`stories.json` is a saved `GET /api/stories` answer. The run spends the plans of the apps signed in on
the machine, so it never runs on its own.

| Event, and the minute asked | What the apps did | What happened |
|---|---|---|
| FAA ground stop, Nov 13, 3:30 PM | Both proposed UAL puts, then both voted skip: "ground stops usually clear quickly" | Airlines fell 7 to 10% over the next week. Missed |
| Nvidia, Nov 17, 11:00 AM | One proposed NVDA calls; both voted skip: no board decision yet | NVDA +31.5% six days later. Missed, as the finder misses it |
| NSA notice, Dec 2, 12:15 PM | Claude and ChatGPT proposed LAES, ARQQ, QBTS, NET, PANW, FTNT up and MSTR down. Suggested: **LAES** (both would take it). Watching: ARQQ, NET | From noon to the next open: LAES 2.42 to 3.96 (+64%), ARQQ 14.85 to 27.31 (+84%), NET +11.6%. CRWD, the stock the ticket named, +12% |
| The same notice, six free models on the server | Suggested: **NET** (4 of 6), **FTNT** (3), **PANW** (2), **LAES** (2) | NET +11.6%, FTNT +9.3% and LAES +64% to the next open |
| Bitcoin, Dec 3, 3:05 AM | Both proposed MSTR puts from the chain, then both voted skip: "MSTR will gap to match at the open before the desk can trade" | MSTR opened at 73.14 and was at 71 near the close: the open was too late. The skip was right |

What it shows, and what it does not:

- The apps found the stocks with the theme in their own story (two small post-quantum names) that
  no headline and no row of the link map held, and on Dec 2 those moved five times as far as the
  security leaders. One app tied the notice to bitcoin's signatures and proposed MSTR puts twelve
  hours before bitcoin fell; the vote turned it down.
- They are cautious. An event whose size depends on a fact not yet known (how long a ground stop
  lasts, whether a board acts) is voted down. That is the "decent chance" bar working, and it is also
  two misses.
- Answers differ from run to run: an earlier run suggested both ARQQ and LAES. One replay an event
  is not a record. The record is the one the desk keeps on itself: every suggestion is followed to
  its horizon and marked paid or not (`GET /api/plays/ideas`).

## Still open

- **Open questions** (Nvidia): a named decision that has not been made. The desk has no way to find
  one or to plan the contract that pays if it lands.
- **The Penny Penguin play**: the contract that paid on Dec 2 was two days from expiry, a few cents,
  14% out of the money. The `lotto_guard` and `time_left` rules block it. It needs its own desk,
  sized as a ticket that can go to zero.
- **X as a source**: the RSA rumor ran there four days before the notice.
- **Overnight plays**: an alert at 3 AM cannot be traded in options until 9:30.

## Filing one

Add an event to `engine/tuning/events.json`:

1. `what`, `tell` (the earliest public sign, with its time), `window` (how long there was), `moved`
   (closing prices on both sides) and `paid` (the contract or position that made money, and what did
   not).
2. `blind`: why the desk saw nothing. One reason per line, each one something that can be fixed.
3. `headlines`: the real headlines with their times, as a news search returns them. Mark a headline
   `approx` when the feed gave only its day. Give `feed` the source id from `news/sources.json` when
   it came from one of ours.
4. `checks`: one or more moments, each with the quotes of that hour and what the engine must
   conclude: the story's `tags`, its `reading`, a `move` on the move board, the finder's `pick`.
   `ai_answer` is what two agreeing AI apps are taken to say; the replay checks what the finder does
   with it, not the apps.
5. Run the replay. It fails until the engine reaches the stock. Fix the engine, not the expectation,
   then move the reason from `blind` to `fixed`. What cannot be fixed yet goes under `open`, with
   `still_open` on the check.

Numbers come from the market, never from memory: closing prices and volumes from the Markets page or
`GET /api/market/chart`.
