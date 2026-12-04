# Money 24 engine

One Go module, CGO-free, standard library first. The first command is `newsd`, the news and events service.
The trading runner `m24d` from `docs/ARCHITECTURE.md` will live here too.

## newsd

Polls public news, filings, central-bank and macro feeds, tags every item against the watchlist, stores it in
SQLite, and streams new items live over Server-Sent Events. The same binary runs in two places:

| Where | How |
|---|---|
| Windows desktop | The Tauri app (`src/tauri/`) starts it as a sidecar: `npm run desktop` (dev) or `npm run desktop:build` (installer). Data: `%AppData%\red.dogs.money24\news\news.db`. |
| Linux server | `npm run engine:linux`, then install with systemd: see `deploy/newsd.service`. |
| Anywhere, by hand | `go run ./cmd/newsd --data ./data`, then open the feed with `npm run dev` → http://localhost:5173/feed.html |

### How it works

1. Each source in `news/sources.json` runs on its own goroutine. They share one **poll interval** (1s to 15m),
   set from the slider in the UI and saved in SQLite. Some sources have a slower floor (`min_every`).
2. Fetches are polite: one User-Agent, `ETag`/`Last-Modified` (unchanged feeds cost one small 304), gzip.
3. Items are parsed (RSS 2.0, RSS 1.0, Atom, GDELT JSON, Polymarket), tagged with whole-word matches from
   `news/watchlist.json`, and inserted. The URL is the dedupe key.
4. New rows go to the hub, which fans them out to every open `/api/stream`. Each SSE message carries the row id,
   so a client that drops (sleep, network blip) reconnects with `Last-Event-ID` and gets what it missed.
5. The network meter counts compressed bytes per request, raw socket bytes (TLS included) and bytes served to
   clients. It is flushed to the `net_usage` table every 10 s, one row per day per channel.

### API

| Route | Returns |
|---|---|
| `GET /api/events?limit=&before=&kind=&tag=&primary=1` | newest events (max 500). `primary=1` keeps the notices: what a primary-source feed published itself, and every filing, central bank and macro event |
| `GET /api/stream?after=` | SSE: `settings`, `stats` (meter changes), and one message per new event |
| `GET /api/calendar?from=&to=` | scheduled events between two Unix-ms times (default: last week to four weeks ahead) |
| `GET /api/stories?limit=&category=&tag=&country=&q=&tradable=1&lang=` | the stories board: loudest first, with category counts, the six stock markets and unexplained movers. Each story carries its `saga` and `market`; each market keeps its three loudest stories on the board past `limit`. English stories only unless `lang` names another language or `all` |
| `GET /api/stories/map?lang=` | coverage per country, counted two ways: where it is broadcast from, and what it is about. English stories unless `lang` says otherwise |
| `GET /api/stories/{id}` | one story with its articles (English first, each with its `lang`) and its recorded numbers |
| `GET /api/moves` | the move board: every watchlist tag whose instruments are past their bar right now, each with its lead, its legs and the story that explains it |
| `GET /api/network?since=` | network meter snapshot (live counters plus this month's ledger) |
| `GET /api/settings` · `PUT /api/settings` `{"poll_every_ms": n}` | the global poll interval |
| `GET /healthz` | `ok` |

### Flags (or environment variables)

| Flag | Env | Default |
|---|---|---|
| `--addr` | `NEWSD_ADDR` | `127.0.0.1:8024` |
| `--data` | `NEWSD_DATA` | user config dir `/Money24/news` |
| `--user-agent` | `USER_AGENT` | `Money24-News/0.1 (DOGS)`. **SEC and BLS reject requests until this includes a contact email.** |
| `--origins` | `NEWSD_ORIGINS` | Tauri WebView origins and the Vite dev server |
| `--hosts` | `NEWSD_HOSTS` | localhost only when bound to loopback; set your domain behind a reverse proxy |
| `--admin-token` | `NEWSD_ADMIN_TOKEN` | none. Set it on a server: it guards `PUT /api/settings` |
| `--sources`, `--watchlist`, `--calendars` | `SOURCES_FILE`, `WATCHLIST_FILE`, `CALENDARS_FILE` | the embedded files |

### Calendar

Scheduled events (economic releases, earnings, Treasury auctions, holidays) live beside the headlines.
Each entry in `news/calendars.json` is polled on its own slow clock (`min_every`, one hour by default,
never under five minutes); the poll slider does not touch it. A fresh snapshot replaces what is stored
for the days it covers, so rescheduled and cancelled events disappear. When anything changes, open
windows get a `calendar` message on `/api/stream` and reload.

Adding a calendar:

- **Any iCalendar feed** is one line: `{ "id": "my-cal", "label": "My calendar", "type": "ics", "category": "other", "url": "https://example.com/feed.ics" }`.
  Repeat rules are not expanded.
- **A new format** is one function in `CAL_PARSERS` (`news/calendar.go`) that turns a response body into events.
- A URL may hold `{today}` or `{date}` (`YYYY-MM-DD`). With `"days": n`, the source is fetched once per day ahead.

| Type | Source | Notes |
|---|---|---|
| `ff_week` | Forex Factory weekly export | impact, forecast and previous per release; this week only |
| `treasury_auctions` | TreasuryDirect upcoming auctions | time is when competitive bidding closes |
| `nasdaq_earnings` | Nasdaq earnings calendar | `min_market_cap` skips small companies; impact follows company size |
| `ics` | any `.ics` URL | start, summary, description, URL |

### Stories

Every 30 seconds newsd groups new articles into stories, reads each story and scores it. No model is
involved: every number on the Stories page can be traced to the rule file or the count it came from.

| Step | How | Where |
|---|---|---|
| **Group** | A headline joins the open story it shares enough words with (stop words dropped, plurals folded). A shared watchlist tag lowers the bar. A story closes after 36 hours without a new article. | `news/story.go`, `story_book.go` |
| **Category** | Each headline votes with the phrases it carries; the file's order settles ties. | `news/story_rules.json` |
| **Angle** | Headlines using a bullish word against those using a bearish one. No angle unless at least two headlines and a tenth of them take a side. | `news/story_rules.json` |
| **Links** | A fixed, hand-written map from watchlist tag to instruments, each with a relation and a sign (`-1` moves against the story). | `news/links.json` |
| **Places** | Where the outlet publishes from (the source's `country`, or the name GDELT sends) and the countries the headline names. | `news/countries.json`, built by `scripts/build-world.js` |
| **Attention** | 0 to 100 from the outlets that covered it in the last six hours and the articles in the last hour. Rising, steady or fading compares this hour with the one before. | `news/story_read.go` |
| **Validity** | 0 to 100: independent outlets (the same wire copy counts once), a primary source in the story (a filing, a central bank or macro release, or a source marked `"primary": true`: an agency's own feed), an outlet from our own list. | `news/story_read.go` |
| **Volume** | One batch of quotes every five minutes for every linked instrument (Yahoo, through `engine/market`): the day's move and volume against the three-month average pace. | `news/story_service.go` |
| **Reading** | Coverage against volume for the first direct instrument, or the busiest linked one when the story names none: `early` (coverage rising, volume not yet; or a primary source in its first eight hours), `confirmed` (both up), `exhausted` (moved and fading), `quiet`. | `news/story_read.go` |
| **Moves** | Price leading the news: every linked instrument against its bar (stock and future 5%, coin and fund 4%, currency 1.5%) from the last regular close, at every hour. A tag with a leg past its bar is a move; m24d turns chains into alerts. | `news/moves.go` |
| **Prediction markets** | Polymarket questions that share words with the story. The loudest tradable stories are also looked up by name, twice a pass at most. | `news/story_bets.go` |
| **Saga** | Every story on one subject shares a `saga`, so the page shows one row with the rest folded under it and one company's week cannot fill the screen. A story tagged with a single instrument (a stock, a coin) is in that instrument's saga; any other story follows a louder one it shares a tag and three grouping words with. | `news/story_groups.go` |
| **Market** | Which of the six stock markets in `news/markets.json` a story belongs to: the one its company is listed on, else the one its headlines name most, else the one its outlets publish from. | `news/story_groups.go` |
| **Record** | Every ten minutes each story's numbers are written to `story_metrics` and kept 30 days, so whether coverage led volume can be measured later. | `migrations/20261118_001_stories.sql` |

A direct instrument trading at twice its pace with no story on the board is listed as a mover:
volume without a story.

- Angles are word counts. "Stock about to drop" (a release) counts as bearish; sarcasm and negation are not understood.
- Volume pace is a straight line through the session. Trading is heavier at the open, so it reads high in the first hour.
- Google News editions (`"bundle": true` sources) carry many outlets per feed. Their country is the edition that showed
  the article, not the outlet's home, and their links pass through news.google.com.
- Pictures are links to the outlets' own images, read from the feed (`media:content`, `media:thumbnail` or an
  image enclosure). newsd stores the link, never the image. The page never loads an outlet's full-size
  original: it asks a free resizing service (wsrv.nl, see `src/lib/picture.js`) for the photo at the width it
  is shown, which takes a thumbnail from hundreds of kilobytes to about five. A story shows the first picture any of its articles came with; Google News items carry none, so
  about a quarter of tradable stories have a photo and the rest wear generated art.
- Headlines only group with headlines in the same language.
- Each headline's language is guessed from its own words, letters and script (`languages.json`, `lang.go`), with
  the outlet's language (a source's `lang`, or a Google News edition's `hl`) as the tiebreak. A story is titled
  by its first English headline when it has one, and the board, the map and the app show English stories unless
  asked for another language. The public demo keeps English headlines only.
- Filings are not grouped: the SEC feeds would add thousands of one-article stories.
- Articles are never deleted. With the Google News editions on, expect a few megabytes of new rows a day.

### Known limits

- The four GDELT searches have stored nothing since they were added: GDELT answers "Timespan is too short" or
  HTTP 429. They now ask for one hour every ten minutes; that is untested, because GDELT was still refusing
  this address when it was changed.
- Calendar sources are unofficial public endpoints (except TreasuryDirect) and can change or rate-limit without notice.
- Earnings are stored as all-day events; "before open" or "after close" is in the detail line.
- Tags are keyword matches ("pound" also matches weight). Headlines stay in their original language.
- GDELT throttles harder than its documented 5 s limit; its four queries are spaced 20 s apart with a 5 m floor.
- Hosting prices in `src/feed/pricing.json` are approximate list prices, not verified for this build.
- With `--admin-token` set, the UI slider cannot change settings yet (the UI does not send the token).

## m24d live quotes (Webull)

`m24d` prices trades from Webull's OpenAPI when a key is set; without one it plans at the called
price and notes that chase and liquidity went unchecked. The client (`engine/webull/`) only reads market
data. It places no orders.

| Env | Meaning |
|---|---|
| `WEBULL_APP_KEY`, `WEBULL_APP_SECRET` | from the Webull Developer Console |
| `WEBULL_ENV` | `sandbox` (default) or `production` |
| `WEBULL_ACCESS_TOKEN` | only for apps with 2FA on (the production default) |

Check a key with `m24d --quote AAPL` or `m24d --quote AAPL260522C00300000`.

- Stocks and ETFs use the stock snapshot (pre-market and after-hours included); option callouts use the
  option snapshot for the exact contract, which also brings volume and open interest for the liquidity gate.
- The sandbox serves 15-minute delayed or synthetic data. Real-time needs an OpenAPI market-data
  subscription bought for OpenAPI itself (app subscriptions do not carry over): Nasdaq Basic for stocks,
  OPRA Real-Time Non-display for options.
- Limits: 300 requests per minute in production, 30 in the sandbox. One lookup per callout stays far under.
- After entry the exit watcher (`signals/watch.go`) follows each trade and closes it on its stop,
  a target, its time exit or the source's own exit.

## m24d crypto quotes (Coinbase)

Coins are priced from Coinbase Exchange's public ticker (`engine/coinbase/`): no key, no account, open
all day. Check one with `m24d --coin BTC`.

- A signal is a coin when its ticker is in `crypto_symbols` in the sources file, or when its source's
  only market is `crypto`. The journal marks it `"market": "crypto"`. Option callouts are never coins.
- Tickers that are both a coin and a stock (ETH, SOL, LINK) go to whichever the list says. Take a ticker
  out of `crypto_symbols` to have it priced as a stock again.
- Coins of a dollar or more are sized in fractions to eight decimals; cheaper ones in whole coins. Prices
  keep six significant digits.
- Only coins with a USD market on Coinbase have a quote. New on-chain tokens are not covered yet.
- The default stop, ladder and four-hour hold were set for options. Give crypto sources their own
  `settings` in the sources file.

## m24d on-chain token quotes (pump.fun and Solana pools)

A post that carries a Solana token address is priced from DEX Screener's public API
(`engine/dexscreener/`): pump.fun, PumpSwap, Raydium and the rest, with no key. Check one with
`m24d --coin <address>`.

- A bare address or a `pump.fun/coin/<address>` link is read as an entry, because that is how these
  coins are called. A chart link carries the pool's address; that is looked up too.
- A pool has no bid and ask. Fills are modelled instead: the price moves against a trade by its size
  over half the pool, plus an assumed 1% venue fee each way. Buying and selling at once costs about
  9% on a $500 trade in a $42,000 pool.
- `min_liquidity_usd` (default 10000) refuses thin pools. A pump.fun coin still on its bonding curve
  reports no pool size, so it is refused until it graduates. Set the rule to 0 to trade those on the desk
  too; their fills then carry the fee only and will look better than real ones.
- Prices lag the chain by a few seconds and the API allows about 300 requests a minute.
- Nothing here checks whether a token can be sold, who holds it or whether liquidity is locked.

## m24d market data (the Markets page)

`m24d` also serves the quotes and candles behind `markets.html` (`engine/market/`). It only reads.

| Route | Returns |
|---|---|
| `GET /api/market/chart?symbol=&range=&interval=` | candles. Ranges: `1d 5d 1mo 6mo ytd 1y 5y max`; each has its own candle sizes |
| `GET /api/market/summary?symbol=` | quote, statistics, company profile, last four quarters |
| `GET /api/market/search?q=` | matching tickers and news stories |
| `GET /api/market/quotes?symbols=A,B` | short quotes for a list (30 at most) |
| `GET /api/market/related?symbol=` | short quotes for related tickers |

- The source is Yahoo Finance's web API. It is unofficial: no key, but it can change, throttle or
  block without notice. US stock quotes are delayed by up to 15 minutes.
- Answers are cached (10 seconds for quotes and candles, longer for search and related), so any
  number of open windows costs the provider the same.
- Symbols follow Yahoo: `NVDA`, `BTC-USD`, `^GSPC`, `ES=F`, `EURUSD=X`.
- This feed is for looking. Trades are still priced by Coinbase, DEX Screener and Webull.

## m24d source records (who to trust)

Every post that reaches `m24d` is kept in `posts.jsonl`. The tracker (`signals/trust.go`) re-reads
those posts and scores each source on the entries it called. The trading desk shows the result when
a source is picked in the rail; `trading.html?source=x:Handle` links straight to one.

| Route | Returns |
|---|---|
| `GET /api/trust` | every source with posts on record, most trusted first |
| `GET /api/trust/source?id=x:Handle` | one source's record and each entry with its outcome |
| `POST /api/trust/load?id=` | records a history sample for an X, Telegram, Discord or Reddit source ID |

Add entries to the `sources` array in the catalog passed to `m24d --sources FILE`.

```json
[
  {"type":"telegram","handle":"channelname","markets":["crypto"]},
  {"type":"discord","handle":"123456789012345678","label":"Alert desk","token_env":"DISCORD_ALERTS_BOT_TOKEN","markets":["crypto"]}
]
```

Use `telegram:channelname` or `discord:123456789012345678` to load history. For Reddit, use type
`reddit` with handle `u/name` for a user's submissions and comments or `r/sub` for a subreddit's
new posts (history IDs `reddit:u/name` and `reddit:r/sub`).

Telegram, Discord and Reddit history loads record up to 200 posts from the last 30 days and at most
12 pages per listing. History loads never queue trades. Live readers record the initial snapshot
and queue only previously unrecorded posts published after startup and within `max_signal_age_sec`
(two minutes by default). Set `M24D_PUBLIC_FOLLOW=off` to disable the live public-page readers.
Each live pass is bounded. A sufficiently busy channel can outpace the reader. Queue overflow
leaves posts in the record for replay.

### Telegram user API

Use the channel's username. The signed-in account must be able to read it. The reader resolves the
username once per process, polls about once a minute, and waits on Telegram's FLOOD_WAIT responses.
It reads text and media captions by username. Without the API ID, API hash or saved session it
uses the public web preview, which only exposes the posts Telegram includes on that page.

Create app credentials at [my.telegram.org](https://my.telegram.org) under **API development tools**.
Set `TELEGRAM_API_ID`, `TELEGRAM_API_HASH` and `TELEGRAM_PHONE` (international format) in the root
`.env`. The phone is needed for login. The runner uses the API ID, hash and session after login.
This reader adds `github.com/gotd/td v0.166.1` (22.2 MiB module download). It provides the pure Go
MTProto client because Go's standard library has no MTProto implementation. It adds about 9.4 MiB
to the stripped Windows amd64 runner with CGO disabled.

From the repository root in PowerShell, build a separate binary and create a private folder for the
one-time input files. Node 20.6 or newer can supply the environment from `.env`.

```powershell
$env:CGO_ENABLED = '0'
New-Item -ItemType Directory -Force -Path .\engine\dist | Out-Null
go -C engine build -buildvcs=false -o dist/m24d.exe ./cmd/m24d
$loginDir = Join-Path $env:LOCALAPPDATA ('m24-telegram-' + [guid]::NewGuid())
New-Item -ItemType Directory -Path $loginDir | Out-Null
$codeFile = Join-Path $loginDir 'code.txt'
$passwordFile = Join-Path $loginDir 'password.txt'
$codeFile
$passwordFile
node --env-file=.env -e "const r = require('node:child_process').spawnSync(process.argv[1], process.argv.slice(2), {stdio:'inherit'}); if (r.error) throw r.error; process.exitCode = r.status ?? 1" -- .\engine\dist\m24d.exe --telegram-login --telegram-code-file $codeFile --telegram-password-file $passwordFile
```

If the runner uses a custom location, append `--data "PATH"` with that same data directory.
When prompted, use a second terminal and `notepad "<printed code path>"` to save just the code
as UTF-8 text. Do the same for the password path if prompted for two-step verification. The login
command waits up to ten minutes and saves `telegram.session` in the runner's data directory with
owner-only access. Remove the input files after the login command exits.

```powershell
Remove-Item -LiteralPath $codeFile,$passwordFile -ErrorAction SilentlyContinue
Remove-Item -LiteralPath $loginDir
```

### Discord bot API

Create a bot in the [Discord Developer Portal](https://discord.com/developers/applications), switch
on **Message Content Intent**, and invite the bot to the server. Give it **View Channel** and
**Read Message History** in the target channel. In Discord, enable Developer Mode and copy the
channel ID. `label` is optional. `token_env` defaults to `DISCORD_BOT_TOKEN` and can name a
different variable for each bot. Put all bot tokens in `.env`.

The reader uses Discord's REST API for text and embed text, and records the author, time and
message jump link. Requests are at least 15 seconds apart per channel and pause for longer
when rate-limit headers or a 429 require it. If Discord strips message content, check the bot's
Message Content Intent and any required approval. For an eligible announcement channel on a
server you do not run, use **Follow** into a server channel your bot can read. This delivers only
future announcements published by the source server.

Authenticated live tests require `M24D_LIVE=1`. Telegram also needs the saved session directory in
`M24D_LIVE_TELEGRAM_DATA`, a username in `M24D_LIVE_TELEGRAM_CHANNEL` and the API credentials.
Discord needs `M24D_LIVE_DISCORD_CHANNEL` and `DISCORD_BOT_TOKEN`.

### Reddit listings

The public reader checks the newest page at least a minute apart and only reads posts returned
by Reddit's listings.

Reddit's unauthenticated JSON routes may return HTTP 403. On HTTP 429, the readers pause Reddit
requests for at least a minute and honor a longer `Retry-After`. Reddit's Data API requires approval
and OAuth and has deletion requirements for stored posts. Telegram's content licensing terms
restrict automated collection. Review each platform's terms before enabling a source.

How a call is judged:

1. The entry price is the market price when the post was made (the first candle at or after it),
   not the price the caller claimed.
2. If the source later posted an exit for the same symbol (within 30 days), the call is judged on
   the price at that exit: above the entry is a win.
3. Otherwise it is judged on the next five trading days (five calendar days for coins). It is a
   win when the price ran at least 2% in the called direction at any point. This is generous, so
   the record also carries the worst moment and where the window ended.
4. Trust is the win rate's lower 95% confidence bound (Wilson), so a short record cannot outrank a
   long one on luck. Calls whose window is still open, or that have no price history, are not counted.

Limits:

- Loading history uses X's embedded-timeline page. Without a login it returns about a hundred of
  the account's best-known posts from any year, not its latest ones. It is a first look, not a fair
  record; that needs the paid X API or posts recorded live. Loaded posts never reach the runner.
- Option calls are followed on the underlying stock (puts as shorts). Old option prices have no
  free source.
- On-chain tokens have no price history source yet, so calls that carry a token address are not scored.
- Candles come from Yahoo: five-minute for the last 55 days, hourly to 700 days, daily before that,
  so the entry price of an old call is the next day's open.
- A source's score is only as good as the parser: a post misread as an entry is scored as one.

## m24d exit watcher

Every 30 seconds `m24d` prices each open position and journals what the plan's exits would have
done. These lines carry `plan_id`, the journal id of the plan they act on.

| Action | Meaning |
|---|---|
| `fill` | a take-profit rung sold at its limit price; the rest is still open |
| `close` | the trade is over. `result.pnl_usd` is the whole trade, earlier fills included |
| `void` | no quote ever arrived by the exit time, so the trade is dropped and not scored |

- A close has a `reason`: `stop`, `target`, `time`, `time stop` or `source exit`. Every sell except a
  target is scored at the bid.
- Only `close` lines count as trades on the scoreboard. Without a quote source nothing can be closed.
- Open positions are rebuilt from the journal on start. The time stop is judged once, in the five
  minutes after its check point; a runner that was down for that window skips it.
- One quote request per open position per tick: the Webull sandbox allows 30 a minute.
