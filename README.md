# Stock Portfolio Editor

A lightweight web app to manage a stock/ETF watchlist, organized by categories. Built with Go (single binary, no dependencies) and a vanilla JS frontend.

## Features

- Browse stocks grouped by category (Metals, Cryptos, Energy, USA, Defense, France, Others, ...)
- Add stocks with ticker search powered by Yahoo Finance autocomplete
- Delete stocks and manage categories (add, remove, reorder)
- Save the portfolio config directly to a GitHub Gist from the UI
- All state is held in memory and persisted to a GitHub Gist on save

## Requirements

- Go 1.22+
- A GitHub personal access token with **Gist** scope
- A GitHub Gist containing a file named **`stock-config.json`**

## Getting started

### 1. Create the GitHub Gist

1. Go to [gist.github.com](https://gist.github.com) and create a new Gist
2. Name the file **`stock-config.json`** (required — the app looks for this exact name)
3. Paste the content of [`config-example.json`](./config-example.json) as the initial content
4. Copy the Gist ID from the URL: `https://gist.github.com/<user>/<GIST_ID>`

### 2. Create a `.env` file

Create a `.env` file at the root of the project:

```
GIST_ID=<your-gist-id>
GH_TOKEN=<your-github-token>
```

- **`GIST_ID`** — the ID copied from your Gist URL in step 1
- **`GH_TOKEN`** — a [GitHub personal access token](https://github.com/settings/tokens) with the `gist` scope (classic token) or `Gists: read/write` permission (fine-grained token)

> `.env` is listed in `.gitignore` and will never be committed.

### 3. Build and run

```bash
# Build and run (default: http://localhost:8080)
make

# Or run directly from source
go run main.go
```

Then open http://localhost:8080 in your browser.

Environment variables set in the shell always take precedence over the `.env` file:

```bash
GH_TOKEN=ghp_xxx go run main.go
```

## Options

### Market signal digest priorities

The digest ranks watchlist candidates outside the portfolio by swing signal, then score.
The default is ten candidates on each side. Use the following command to show
five. The separate **Suivi des positions** section covers all held equities
and ETFs regardless of rank. See [position reviews](#position-reviews-in-the-market-signal-digest).

The GitHub Actions workflow uses the complete HTML digest as the email body
and uploads that same file as the report artifact. Each holding has one row
with its swing score, entry verdict, position decision, reason and support
level when available. Open a decision in a browser to see the financial and
technical indicators.

```bash
go run ./cmd/stock-checker -check-market-digest -market-digest-timeframe both -market-digest-top 5
```

### Standalone financial review

**Financial Review** is a separate report intended for a weekly review, triggered
manually through `.github/workflows/financial-review.yml` (no scheduled runs).
In GitHub Actions, select **Financial Review**, then **Run workflow**; the default
is up to 50 candidates (3, 5, 10, 20 and 30 are also available). Optionally enable email
delivery. Fewer candidates are shown if fewer qualify. The HTML is always
uploaded as an artifact. It uses the existing Gist secrets; email additionally
uses the existing email secrets.

To generate only this report locally, without technical chart checks or email:

```bash
go run ./cmd/stock-checker -check-financial-digest -financial-digest-top 50 -financial-digest-output financial-review.html
```

The financial review scans the entire portfolio and watchlist, not the technical
candidates. Only Yahoo-confirmed equities are eligible: cryptocurrencies, ETFs
and other instruments never appear in its rankings. The Market Signal Digest
remains technical-only and does not fetch or display this financial review.

The financial screen requires a positive PEG, net margin, revenue growth,
operating cash flow and free cash flow, plus known nonnegative debt and cash.
It compares eligible stocks by relative rank: PEG (lower, 40%), net margin
(higher, 20%), revenue growth (higher, 20%), and net debt divided by operating cash
flow (lower, 20%; net cash is treated as zero leverage). Ties receive equal rank;
final ties use PEG then ticker. This is an explicit, uncalibrated screening
heuristic, not fair value, a probability, or a sector-adjusted comparison.
It does not rank turnarounds with negative earnings or cash flow as opportunities.
Coverage and excluded incomplete/old data counts are displayed; empty slots
are never filled with ineligible stocks.

The section reuses cached PEG, PSG and EV/gross-profit ratios from
`stock-data.json`. The existing Yahoo valuation request also collects trailing
and forward P/E, net and operating margins, revenue growth, operating and free
cash flow, debt, cash and financial currency. Daily report runs persist these new
fields under `financial_quality`; older Gists remain compatible.

The financial review reuses snapshots collected within 24 hours, refreshing older or missing
data throughout the configured universe through the same Yahoo client. This
enrichment has a 120-second budget within the overall command timeout, uses the
configured concurrency capped at four, and never writes to the Gist. Failed
refreshes retain cached values but missing, undated, future or older-than-24-hour
required data cannot enter the financial ranking. Missing values are N/D, not zero.
Collection dates are retrieval times, not statement dates: the Yahoo fields have
different reporting/forecast periods and must not be treated as synchronized
financial statements. Monetary values use millions or billions of the financial currency,
which may differ from the stock's trading currency. Existing market workflows
remain unchanged; only the new financial workflow produces this report.

### Portfolio news in daily reports

Daily reports display **ETFs — Rotation sectorielle** immediately before portfolio
news. The table includes every instrument in the configured `ETFs` category,
including watchlist entries, even when `report.show_positions` is false. It reuses
the decision histories without additional Yahoo requests. No EMA alerts appear.
The sector rows XLV, XLE, XLP, XLB, XLF, XLU, XLI and XLK include three representative
company tickers beneath the sector label. Clicking the tickers opens the
official State Street fund page. These static educational examples were verified
on 2026-11-04; they are not a live ranking of holdings or additions to the watchlist.

The daily and rolling seven-day returns both end at the latest available daily
price, including a session in progress. The seven-day reference is the close on
the same exchange-local weekday one week earlier. If that close is missing,
the table uses the most recent earlier close within the preceding six calendar
days and displays both actual dates. Missing or stale history shows `Indisponible`.

Rows sort by weekly RSI(14) descending, with missing RSI last. Weekly RSI uses
the last completed week. The current week qualifies from Saturday in the exchange
timezone, or on Friday after the reported regular-session close when available.
Daily and weekly RSI each require at least 15 closes. Incomplete
ETF coverage is logged without dropping the affected instrument from the table.

States, in precedence order: **Surchauffe** (both RSI > 70), **Tendu** (daily > 70),
**Rebond potentiel** (daily RSI rising, positive daily return, and an RSI < 40
within the previous five daily candles), **Délaissé** (both RSI < 40), **Neutre**
(both RSI in [40, 70]), otherwise **Mixte**. Missing either RSI gives
**Indisponible**. These labels describe technical conditions rather than valuation.

A separate **Veille cryptos** section is enabled by default via `crypto_news`.
It uses Yahoo RSS for BTC-USD, ETH-USD and SOL-USD plus assets in categories
starting with `Crypto` (case-insensitive). Configured holding flags are preserved;
the three default assets are otherwise treated as watched, not owned.
Each section has its own limits: crypto defaults to 6 articles, 2 per asset,
and 72 hours. `crypto_news` accepts the same aliases, themes and extra RSS feeds
as `news`. Matching crypto articles are not repeated in the company section.
Set `crypto_news.enabled` to `false` to pause only crypto coverage. No API key
or workflow change is needed. This does not re-enable prompts, tweets or positions.

Daily reports currently show news, a US equity market barometer (including VIX) and the
earnings/macro calendars. The barometer is enabled automatically; no workflow
change, API key or additional Gist setting is required.

The barometer uses Yahoo chart quotes for `ES=F`, `NQ=F`, `^VIX`, `BZ=F` and
`^TNX`, with source timestamps and changes against `chartPreviousClose` (never
against the opening price). Each request has an eight-second timeout; failures
do not stop the report. Its fixed heuristic is **not backtested or a probability
of a green close**, and applies to broad US equities, not individual holdings or
crypto:

- Each equity future contributes +/-1 at a +/-0.10% move, +/-2 at +/-0.25%.
- VIX changes contribute inversely: +/-1 at 3%, +/-2 at 10%. A level of 25 adds
  a -1 penalty, 30 adds -2; the combined VIX contribution is capped at +/-2.
  A low VIX level alone is not a bullish signal.
- Brent rising at least 2% adds -1. A fall of at least 2% adds +1 only when both
  equity futures rise at least 0.10%; otherwise it is neutral.
- The US 10-year yield rising at least 5 basis points adds -1; falling at least
  5 adds +1 only with the same positive futures confirmation. Yahoo TNX values
  are percentage yields: 4.00 to 4.05 means +5 basis points, not +5%.
- Totals >=4 are `Favorable`, >=2 `Assez favorable`, <=-4 `Défavorable`, <=-2
  `Assez défavorable`, otherwise `Mitigé`. Positive labels require both futures
  up at least 0.10%. `Favorable` additionally requires all five inputs, VIX below
  25 and a VIX increase below 10%; otherwise positive totals are capped at
  `Assez favorable`. Conflicting directions can therefore remain `Mitigé`.

Both equity futures and VIX are required; otherwise the label is `Indisponible`.
Missing optional inputs are explicitly marked and not assigned neutral points.
Futures and Brent older than 90 minutes are excluded. During the US cash
session VIX/TNX must be dated today and no older than 90 minutes. Before opening,
the preceding weekday's close is accepted and timestamped; after closing,
today's observations from 15:00 New York onward are accepted (14:45 for TNX,
whose last Yahoo tick can be just before 15:00). Weekend readings
are unavailable. There is no exchange holiday calendar: stale holiday quotes
can make the barometer unavailable rather than implying a live signal. The
report distinguishes premarket and after-hours context and shows every input's
timestamp. VIX measures expected volatility, not a directional forecast
([Cboe](https://www.cboe.com/tradable_products/vix/faqs)); oil and rate effects
remain context-dependent, which is why they carry smaller weights.

The daily HTML report starts with nearby macro alerts, then a short deterministic synthesis containing
the main barometer and supplemental **AI / Semis**, weekday and monthly context,
followed by the earnings/macro calendars and the main barometer's factors. Supplemental context appears only in
the synthesis and never adds points to the main barometer or changes its labels:

- AI / Semis reuses the barometer's `NQ=F` quote and fetches SOXX once. It is
  `Favorable` when both rise at least 0.10%, `Défavorable` when both fall at
  least 0.10%, and `Neutre` otherwise. Missing/stale quotes give `Indisponible`.
  SOXX follows the existing cash-market freshness rules, including a timestamped
  prior weekday close before opening; the futures retain their 90-minute rule.
- History uses the Nasdaq 100 index (`^NDX`, not a futures roll series) and the
  SOXX ETF. One daily OHLC request per instrument covers the preceding 16 years,
  independently of the configured technical-analysis range/interval. Returns
  use Yahoo's split-adjusted prices, without reinvested dividends. Requests have
  eight-second deadlines and failures do not stop report generation. No new API
  key, Gist fields, configuration or workflow changes are needed.
- The weekday backtest uses the eight latest valid occurrences of the current
  New York weekday, strictly before today's date even when run after closing.
  Close-to-Close uses the immediately preceding actual trading session, not
  the preceding occurrence of the same weekday. It calculates green/red/unchanged
  counts, percentage positive (unchanged sessions remain in the denominator),
  mean and median Close-to-Close, and mean Open-to-Close. Missing opens reduce
  only the intraday sample count. Missing closes are never bridged.
  Fewer than eight valid observations leave the bias unavailable. Weekends show
  `Non applicable — hors séance`, without substituting the next Monday.
- Seasonality uses only the Nasdaq 100 index, taking the 15 latest completed occurrences of the current month,
  accepting 10–14 when fewer are available. Fewer than ten leave the bias
  unavailable. Each return compares the month's final close with the preceding
  month's final close. The current month and incomplete months are excluded;
  observations before and after each month establish its coverage. It calculates
  positive/negative/unchanged counts, percentage positive, mean, median,
  and best/worst return with its year. Historical holidays are represented by
  the absence of a trading session, without fabricating bars.
- Each statistical bias is `Favorable` at >=60% positive with a strictly
  positive mean and median; `Défavorable` at <=40% positive with a strictly
  negative mean and median; otherwise `Neutre`. The intraday mean is descriptive.
  The global weekday directional bias requires the two instruments to agree; missing
  coverage leaves it unavailable rather than neutral.

The synthesis displays **Baromètre actions US** with its exact original label,
including `Assez favorable`, `Assez défavorable` or `Mitigé`. There is no separate
setup indicator. The factors appear below under **Facteurs de marché**, without
repeating the verdict. The synthesis lists all four readings separately. Qualitative
conviction is reinforced only by unanimous directional readings, moderate with
mixed or neutral readings, and limited when supplemental data is insufficient.
An unavailable main barometer leaves conviction unevaluable. These historical
statistics are context, not a session prediction or a calibrated probability.
The report shows the historical biases per instrument and their summary,
with each instrument's green/red session counts inline on the weekday row in
the synthesis. AI / Semis variations also appear inline before the sector bias.
There are no separate sector, weekday or seasonality sections. It omits the
other detailed statistics and methodology paragraphs. SOXX
remains in the weekday backtest and AI / Semis confirmation, but does not
contribute to seasonality. Detailed calculations remain internal.

The macro calendar queries Yahoo's internal JSON visualization endpoint for US
events from today through the next 21 days, following pagination instead of
scraping the default HTML calendar page. Both the report and app calendar use
the same short selection: headline PPI MoM, headline CPI MoM, monthly PCE,
GDP, employment/NFP and the FOMC rate decision. Variants are grouped by
release/time. Annual/core CPI/PPI rows, weekly jobless claims, energy inventories,
housing, retail and activity surveys are omitted. An annual/core PPI alone is
never relabelled as headline MoM. The official
Federal Reserve calendar remains the FOMC source. Dates use New York time with
daylight-saving adjustment; the heading is "upcoming", not "this week".
The Gist retains the provider events and country codes for fallback. Old cached
events without a country are excluded from US highlights, except official FOMC
events. API errors or malformed pages produce a visible partial-coverage warning.
Yahoo's endpoint and coverage are not guaranteed; this is not an exhaustive
calendar of every potentially market-moving release. `/api/stock-data` retains
raw `macro_events` and adds `macro_highlights` for display. The app uses only
these highlights with a new browser cache key, so old cached raw lists are not
reused. The app server must be redeployed/restarted to pick up this filtering;
the raw Gist need not be rewritten.

CPI/PPI alerts appear before the synthesis on the release day and the preceding calendar
day; FOMC alerts start three calendar days ahead. These windows and displayed
times use New York/Toronto time, including daylight saving. Alerts remain visible
without VIX data and do not change any directional score. Once the scheduled time
has passed, the alert explicitly says the publication and result are unverified;
it disappears on the following calendar day. No new API call is required.

For a local full-report preview without updating the Gist cache, run
`go run ./cmd/stock-checker -output /tmp/daily-report-preview.html -no-twitter -no-save-gist`.

The position recap and AI/manual prompts are paused by default. The optional
`report.show_positions` and `report.enable_prompts` settings can re-enable them;
prompts also require `ai.enabled`. The prompt email remains paused.

Tweets are fetched by default for accounts in `xGroups` and displayed directly in
the daily HTML report, independently of AI/manual prompts. `twitter.enabled` is
the only configuration switch (default: `true`); set it to `false` or pass
`-no-twitter` to skip collection. The dedicated `daily-report-no-twitter.yml`
workflow continues to skip tweets.

The report displays an explicit message for each account whose tweets could not
be fetched, and a separate message when collection succeeds but no recent tweets
remain after filtering. Recent means today or yesterday in UTC. Successful tweets
still appear if other accounts fail. Nitter instances remain best-effort;
configured instances are tried first, followed by environment and default fallbacks.

The stock-checker report includes recent Yahoo Finance RSS articles without an
API key. Article selection prioritizes portfolio companies, then watchlist
companies and configured themes. Selected articles are displayed newest first
in both the company and crypto sections. Defaults: 72 hours, 12 articles, at most 2 per
company. Set `news.enabled` to `false` to disable collection in full reports.

The `news` section in `config-example.json` supports company `aliases`, theme
`keywords`, and additional RSS `feeds`. Themes filter the collected feeds; they
do not initiate a separate web search. Company matching uses names, aliases and
explicit tickers, so ambiguous names can still require adjustment.

Articles retain the source excerpt and original language, publication time in
UTC, and link. Deduplication uses canonical URLs and identical normalized titles;
different articles about the same event are not yet grouped semantically. Feed
failures are shown as partial coverage. Collected excerpts also feed the existing
manual/AI analysis prompt; news display itself does not require an AI call.

To collect news only (no stock quote requests, AI calls, or Gist writes):

```bash
go run ./cmd/stock-checker -news-only -output news.html
```

Like the daily report, this reads the configured Gist when `GIST_ID` is set,
otherwise the local `-config` file. RSS availability and coverage vary by company.

| Flag | Default | Description |
|------|---------|-------------|
| `--addr` | `:8080` | Listen address |

```bash
make run ADDR=:9000
```

## API endpoints

| Method | Path | Description |
|--------|------|-------------|
| `GET` | `/api/portfolio` | Get all stocks and categories |
| `POST` | `/api/stocks` | Add a stock |
| `DELETE` | `/api/stocks/{ticker}` | Remove a stock |
| `PATCH` | `/api/stocks/{ticker}` | Update a stock's category |
| `PUT` | `/api/stocks` | Replace the full stock list |
| `POST` | `/api/categories` | Add a category |
| `DELETE` | `/api/categories/{name}` | Remove a category |
| `PUT` | `/api/categories` | Replace the full category list |
| `GET` | `/api/search?q={query}` | Search tickers via Yahoo Finance |
| `POST` | `/api/save` | Save the current state to the GitHub Gist |

### Shared swing evaluations and Top 10

The market digest defaults to `-market-digest-timeframe both` and
`-market-digest-top 10`; explicit limits 3 and 5 remain supported. It scans all
configured equities and ETFs, including watchlist entries, even without a new
technical alert. Held tickers appear once in **Suivi des positions**. The rotation
shortlist, rankings, heating-up list, pullbacks, reversals and technical tables
cover the remaining watchlist. Filtering happens before ranking limits and alert
counts are applied. Lists are never padded with HOLD.

The daily report and market digest use the same versioned `swing-v1` evaluation.
The portfolio displays that saved snapshot, its Toronto timestamp, components,
reasons and warnings; live quote changes and personal conviction do not change it.
Old unversioned badges display “À recalculer” until the next generation. Restart
or redeploy the app to expose the new metrics fields and invalidate its old browser
metrics cache. `signal` and `signal_note` remain available for existing consumers.

The score is a prioritization heuristic for weeks to months, not a probability:
weekly structure/momentum contributes −4…+4, daily −2…+2, and equity fundamentals
−4…+4. ETF scores are `10 × (weekly + daily) / 6`, with no company valuation input.
Weekly structure uses price/EMA20/EMA50 alignment and the four-bar EMA20 slope;
daily uses price/EMA20 and its one-bar slope. RSI ≥55/≤45 determines momentum;
daily also requires MACD above/below its signal. No oversold-only buy bonus remains.

Yahoo sometimes appends today's quote as an extra row in `1wk` responses.
The shared decision-history client merges rows belonging to the same ISO week
in the exchange timezone before computing weekly returns, RSI, EMA or signals.
It preserves the week's opening timestamp/open, combines highs/lows/volume,
and uses the latest close. This also handles ISO year boundaries and Monday
holidays without merging the next calendar week. Invalid OHLC or unordered
timestamps remain errors. In digest cards, D means the latest session and W
the current (or last available) week versus the preceding week's close. The
daily report's ETF rotation table intentionally uses the last completed week.

Equity valuation averages at least two available PEG, PSG and EV/GP contributions
using the existing buckets. Quality averages net margin, revenue growth and free
cash flow (+2 positive, −2 negative, 0 real zero); all three must be available.
Analyst targets and net debt/operating cash flow are shown as context, outside the
score. Missing data never count as zero. Daily histories older than 7 days, weekly
older than 14 days, fundamentals older than 7 days, invalid OHLC data, or fewer than
54 candles exclude a candidate with a visible coverage reason.

Score thresholds are ≥7 STRONG BUY, ≥4 BUY, ≥1 ACCUMULATE, >−1 HOLD, >−3 LIGHT TRIM,
>−5 TRIM, >−7 SELL, otherwise STRONG SELL. BUY additionally requires positive weekly
and nonnegative daily; STRONG BUY requires positive daily and positive equity
fundamentals. Otherwise positive badges are capped at ACCUMULATE or BUY.
An equity with fundamentals ≥2, weekly >−3 and daily >−2 may receive ACCUMULATE
with “Accumulation contre-tendance” even if its total is below 1.

Current daily candles remain provisional until the exchange session ends; the
current exchange-local ISO week is provisional until the next week begins.
Unknown closing metadata is treated conservatively. Provisional inputs cap the
extreme badges at BUY/SELL. Earnings within the next seven days add WAIT EARNINGS
and cap STRONG BUY at BUY without removing the candidate. Past earnings do not
trigger this warning. Ranking uses the final badge strength, then score, then ticker.

#### Sector rotation in the Market Signal Digest

The daily, weekly and combined reports open with the same assessment of
completed US sessions. The digest reuses daily histories and requests each
missing benchmark once, outside the watchlist and ranking. For each of 5 and
20 SPY sessions, the report compares equal-weighted defensive (XLP, XLV, XLU)
and offensive (XLK, XLY, XLI) baskets. Leadership requires two of three funds
to beat SPY and the basket to beat its counterpart. A tie has no leader.
SOXX is shown separately when available. Missing VIX, SPY or any required
sector comparison gives only **Indisponible** in this section.

- Below VIX 19, defensive leadership over 5 sessions prompts a rotation watch.
  Leadership over both periods confirms the relative rotation. Otherwise the
  market is calm.
- Between 19 and 25 inclusive, the summary names the 5-session leader, if any.
- Above 25, a stable or rising VIX over 5 sessions calls for caution. A falling
  VIX prompts a rebound watch until both horizons show offensive leadership.

The table shows up to three outperformers from the leading basket by 5-session
excess return, or the strongest individual sectors if leadership is mixed.
The watchlist section requires a clear 5-session leader. It includes up to
three eligible BUY or STRONG BUY equities outside the portfolio with a
matching sector and profile, positive 20-session excess return and an entry
verdict. Calm markets produce no picks, caution allows defensive picks only,
and a rebound watch allows offensive picks only. Immediate entries come
first, then higher scores and ticker order. Earnings retain priority.
These descriptive rules leave individual verdicts and swing ranks unchanged.

#### Position reviews in the Market Signal Digest

The daily, weekly and combined reports show **Suivi des positions** above the
rankings. Each holding appears once. The digest lists
positions from most to least favorable (REINFORCE, HOLD, MONITOR, TRIM,
REDUCE, EXIT). Unavailable decisions appear last. Within a decision, higher
swing scores come first, missing scores come last and tied scores are sorted
by ticker.
Each row gives the entry assessment and the decision for someone already
holding the instrument. BUY candidates use the entry timing rules below.
Other eligible tickers show **Attendre** or **Pas d’achat** according to
the swing direction, with the earnings warning taking precedence.
An omitted `inPortfolio` means held. Explicit `false` excludes a ticker from
the review. The position decision never changes the score, buy timing,
saved evaluation or daily report. Reviews require the same closed daily data
as entry timing, even when fundamentals are missing. Invalid or unfinished
daily series give **Indisponible**.

The first step uses the last completed daily close. A distribution day
requires a fall of at least 0.5 ATR14 on volume at least 1.5 times the
previous 20-session average. Support is the low of the preceding 20 sessions.
Both measures exclude the signal bar.

1. The technical **EXIT** alert requires two consecutive closes below the
   respective EMA50, the last close below EMA20, RSI14 ≤45, MACD below its
   signal and either broken support or EMA20 below EMA50.
2. **REDUCE** requires those closes plus weak MACD, broken support, distribution
   or underperformance versus SPY over both 5 and 20 sessions. Closing below
   both EMA20 and support on a distribution day also qualifies immediately.
3. **TRIM** requires distribution while still extended
   (more than 2 ATR above EMA20, or at least 1 ATR above EMA20 and 3 above
   EMA50 with RSI ≥65).
4. **MONITOR** flags extension, a bearish RSI divergence, distribution,
   broken support, a close below both EMAs or confirmed weakness. Falling
   volume during a rise and rising volatility can add evidence when momentum
   weakens. **HOLD** covers other valid closes.

The second step combines this alert with equity fundamentals. Each decision
shows the supporting technical evidence. ETFs retain their technical indication. These experimental rules never place orders.

- Financial evidence must match the evaluated close and use company data
  collected within 24 hours. This is the retrieval time, not the reporting
  period. The valuation score comes from the existing PEG, PSG and EV/gross
  profit buckets, with at least two usable ratios. Operating quality tracks
  the signs of operating margin, revenue growth and free cash flow.
- **HOLD under review** replaces technical REDUCE or EXIT when all three
  quality measures, net margin and operating cash flow are positive, valuation
  is at least neutral, support holds and there is no distribution. A support
  broken yesterday and still unrecovered also prevents this override. These
  positions stay in the detailed table with a level to reassess.
- **EXIT** on an equity requires the technical EXIT alert, a lost support
  and negative operating quality together with a net loss, nonpositive
  operating cash flow or unfavorable valuation. Other unresolved technical
  EXIT alerts become **REDUCE**. Missing financial evidence preserves
  technical warnings and restricts EXIT to REDUCE.
- **REINFORCE** requires healthy fundamentals, a technical HOLD, a swing
  BUY or STRONG BUY, daily score +2, positive weekly score and confirmed BUY
  entry. The price must be above both EMAs after closing at or below EMA20
  in the prior five sessions. A missing earnings date or earnings within seven
  days blocks reinforcement. A fresh weekly candle may still be provisional.
- A technical TRIM or MONITOR keeps its original
  meaning. The published technical-only backtest does not validate this
  combined rule. Historical replays require financial snapshots available
  on each observation date.

Personal weights and limits remain optional tracking fields in the editor.
Neither affects the Digest, including reinforcement eligibility, ordering
or displayed details. Entry and position labels are independent of the
investor's cost basis and unrealized return.

#### Entry timing in the Market Signal Digest

In daily, weekly and combined digests, Top BUY and STRONG BUY cards show a
single entry verdict in place of the repeated swing label. This leaves the swing score, ranking, section
history, daily report and saved evaluations unchanged. Prices use the listing's
quote units. The following rules are initial heuristics, pending validation.

1. **WAIT EARNINGS** takes priority whenever the shared seven-day warning is
   present. An unknown earnings date does not trigger this warning.
2. **Indisponible** appears when the latest daily session is unfinished, its
   closing status is unclear, the history is invalid, ATR is zero or any of the
   last 21 sessions lacks positive volume. A provisional weekly candle alone
   does not suppress the daily entry assessment.
3. **WAIT PULLBACK** applies above EMA20 by more than 2 ATR, on an active
   weekly bearish RSI divergence, or on a recent daily bearish divergence with
   RSI ≥65 or at least 1 ATR above EMA20. At least 1 ATR above EMA20 also
   triggers a wait if RSI >75, or if RSI ≥65 and price is at least 3 ATR above
   EMA50. The zone uses EMA20, then EMA50, then the prior 20-session low,
   taking the first level below price. Its half-width is capped at 0.5 ATR,
   half the gap to the close and half the level.
4. **WATCH BREAKOUT** applies below either moving average, within 1 ATR below
   the previous 20-session high, or above that high with volume below 1.5×
   the previous 20-session average. Both baselines exclude the signal bar.
5. **BUY** shows the breakout level after a confirmed close or the nearest
   support among the two EMAs and the prior 20-session low.

ATR14 uses Wilder smoothing with the first 14 true ranges that have a prior
close. The digest reuses the same daily and weekly RSI divergence alerts in
all three modes. The digest reuses daily SPY and ^VIX histories or requests
each missing benchmark once. The VIX change uses five completed SPY sessions,
matching exchange-local dates even when the index has extra holiday rows.

The digest looks up sector and industry by exact Yahoo equity symbol, with a
30-day company_profile cache separate from financial freshness. User categories
are untouched. Known ETFs use the rotation table labels. Broad funds use their
index label and observed beta. For US listings, beta uses up to 126 matching
daily returns versus SPY (minimum 60, both dates must match). Relative strength
is the difference in price returns over 20 SPY sessions, in percentage points.
Sector or industry and beta (≤0.8 defensive, ≥1.2 offensive) each contribute
one vote to a five-level profile. Opposing votes cancel.

When VIX is above 25 and rising over five sessions, an offensive candidate
lagging SPY must confirm a breakout before an otherwise eligible BUY. Existing
confirmed breakouts and technical waits are preserved. Falling elevated VIX
can reinforce an offensive leader's explanation, as can low VIX (<19) for
a defensive leader. Missing comparisons leave technical timing unchanged.
These are experimental rules, with no per-ticker VIX backtest.

The digest saves evaluations, signal fields and company profiles in `stock-data.json`, preserving other
stocks, financial data, unknown fields, the macro calendar and the financial refresh
timestamp. Each evaluation carries its own timestamp. Use `-no-save-gist` for a
local preview without updating stored evaluations or sending email, for example:

```sh
go run ./cmd/stock-checker -check-market-digest -no-save-gist -timeout 12m \
  -market-digest-output /tmp/market-digest-preview.html
```

The digest also shows up to five **Retournements à surveiller** (three with
`-market-digest-top=3`): eligible HOLD evaluations with weekly score below zero
and daily score +2. They remain HOLD; this watch section does not upgrade the
shared signal. Candidates are sorted by total score, then ticker, without
repeating the buy/sell lists. Digest cards show compact price/change and
weekly/daily summaries without repeated action labels. Imminent earnings retain
a highlighted `WAIT EARNINGS` badge with the date. Full evaluation data remains stored for the
portfolio details.

**Opportunités en repli** is a separate screen for equities with valid, fresh
histories and fundamentals. It requires a decline of at least 10% from the
highest closing price in the last 20 daily candles, strictly positive operating
margin, revenue growth and free cash flow, a nonnegative valuation component
(using at least two of PEG/PSG/EV-to-gross-profit), and a negative daily or weekly
technical score. These are screening thresholds, not calibrated return forecasts.
The screen is not restricted to AI categories and does not guarantee any ticker
will qualify. It never changes the swing score, badge, or top-buy/sell ordering.
Up to 15 candidates, independently of the main buy/sell ranking limit, are ranked by drawdown,
then valuation score, then ticker. Cards show the drawdown and any earnings
warning. The fundamental score uses the company's net margin. The pullback
screen uses operating margin. A negative net margin is flagged as
**Perte nette de l’entreprise**. Missing
pullback data in older snapshots is not inferred or treated as a qualifying dip;
it is populated by the next report generation.

### New entries and rank changes in the market digest

Newly displayed tickers are highlighted independently in each of the four
priority sections: pale green for buys, pale red for sells, and pale amber for
pullbacks and reversals. Each highlight has a light border sized to its text,
without an additional label or a full-width colored background.
Price, score, badge and rank changes do not trigger a highlight while the ticker
remains in the same section. Moving sections or returning after an absence does.
The comparison uses the displayed lists, including their limits, rather than
all eligible stocks. The technical category tables retain their existing display.

Existing entries display a small triangle next to their signal, matching its color, when their
rank changes in the same section: `▲ 3` means three places higher, `▼ 2` means
two places lower. The tooltip shows the previous and current ranks. New entries,
unchanged ranks and runs without a comparable baseline have no arrow. Movement
describes ranking position, not price performance or a change in recommendation.
The version 1 cache stores rank order. The watchlist-only rankings use a
separate scope so the first run starts a fresh comparison baseline.

The first run establishes a baseline without highlighting everything. Local
generations save section membership beside the HTML as `<output>.state.json`;
use `-market-digest-state <path>` to choose a different history file. Preview
runs with `-no-save-gist` still update this local history. State is saved only
after report generation and any enabled Gist save succeed. Missing, incompatible
or corrupt history starts a new baseline. Logs explicitly report whether a
baseline was loaded or a new one is being established; corrupt history is a warning.

GitHub Actions restores the preceding section history using
[`actions/cache/restore`](https://github.com/actions/cache), then saves a new
immutable cache entry only after a successful email send. Cache keys include
branch, timeframe, thresholds, run ID and run attempt, with a restore prefix for
the matching configuration. Runs on the same branch are serialized. Cache misses
or eviction simply establish a new baseline; old emails cannot be compared until
this feature has recorded its first successful run.

### Required market summary and retry logs

The full daily report collects its market summary before tweets and portfolio
analysis. It requires all five usable barometer factors (ES, NQ, VIX, Brent and
US 10-year yield), the AI/Semis context, the weekday backtest and the monthly
seasonality. Missing, stale or insufficient data trigger up to four collection
attempts, separated by 30 seconds, 1 minute and 2 minutes. Each Yahoo request
remains bounded to eight seconds, and cancellation interrupts retry waits.

If the summary is still incomplete, the command exits unsuccessfully before
producing the report, so no daily email is sent. The final error identifies the
missing components; preceding warnings include the instrument, API error,
attempt number and next delay. A global deadline expiring later in the analysis
also prevents report generation. The economic-calendar warning remains separate
from these required market-summary checks.

Both daily GitHub Actions workflows allow 12 minutes for the command and 20
minutes for the job. Locally, use `-timeout 12m` to give the same allowance.
Output is captured in `stock-report.log` without masking the command's exit
status (`pipefail`). On failure, the Actions summary explains that the report
was not sent. Logs are uploaded with the report artifact, even on failure, and
retained for 30 days.
