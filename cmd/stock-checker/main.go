// Stock Checker - A production-grade stock market analysis tool.
//
// This application fetches real-time stock data from Yahoo Finance,
// calculates RSI indicators, and generates HTML reports.
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"math/rand"
	"os"
	"strings"
	"time"

	"stock-portfolio/internal/ai"
	"stock-portfolio/internal/alerts"
	"stock-portfolio/internal/config"
	"stock-portfolio/internal/decisions"
	"stock-portfolio/internal/divergencealerts"
	"stock-portfolio/internal/emaalerts"
	"stock-portfolio/internal/macro"
	"stock-portfolio/internal/marketdigest"
	"stock-portfolio/internal/models"
	"stock-portfolio/internal/news"
	"stock-portfolio/internal/report"
	"stock-portfolio/internal/technicalalerts"
	"stock-portfolio/internal/twitter"
	"stock-portfolio/internal/yahoo"
)

// loadDotEnv reads a .env file and sets variables that are not already set in the environment.
func loadDotEnv(path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return // .env is optional
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if len(value) >= 2 && ((value[0] == '"' && value[len(value)-1] == '"') || (value[0] == '\'' && value[len(value)-1] == '\'')) {
			value = value[1 : len(value)-1]
		}
		if os.Getenv(key) == "" {
			os.Setenv(key, value)
		}
	}
}

func main() {
	loadDotEnv(".env")

	// Parse command line flags
	configPath := flag.String("config", "config.json", "Path to configuration file")
	twitterPromptPath := flag.String("twitter-prompt", "twitter_prompt.txt", "Path to Twitter-only prompt template file")
	outputPath := flag.String("output", "", "Path to output HTML file (defaults to stdout)")
	promptOutput := flag.String("prompt-output", "", "Path to write the generated prompt as plain text (optional)")
	promptHTMLOutput := flag.String("prompt-html-output", "", "Path to write the generated prompt as a standalone HTML email (optional)")
	check := flag.Bool("check", false, "Check a single stock (use -ticker to specify, random otherwise)")
	ticker := flag.String("ticker", "", "Ticker symbol to check (implies -check)")
	verbose := flag.Bool("verbose", false, "Enable verbose logging")
	timeout := flag.Duration("timeout", 5*time.Minute, "Timeout for the entire operation")
	mock := flag.Bool("mock", false, "Use mock data instead of fetching from APIs (for testing report generation)")
	noTwitter := flag.Bool("no-twitter", false, "Skip Twitter fetching")
	noSaveGist := flag.Bool("no-save-gist", false, "Generate reports without updating the Gist cache or evaluations")
	newsOnly := flag.Bool("news-only", false, "Generate a news-only HTML report without stock quotes, AI calls or Gist writes")
	twitterOnly := flag.Bool("twitter-only", false, "Fetch tweets and output a standalone analysis prompt (no Yahoo Finance)")
	checkAlerts := flag.Bool("check-alerts", false, "Check intraday price alerts and write report if any are triggered")
	alertsOutput := flag.String("alerts-output", "alerts.html", "Path to write the alerts HTML report")
	cryptoOnly := flag.Bool("crypto-only", false, "Restrict alert checks to crypto assets only (for off-market-hours runs)")
	checkDivergences := flag.Bool("check-divergences", false, "Check RSI divergence alerts and write report if any are triggered")
	divergencesOutput := flag.String("divergences-output", "divergences.html", "Path to write the RSI divergences HTML report")
	divergencesState := flag.String("divergences-state", "", "Path to RSI divergence alert state")
	divergencesTimeframe := flag.String("divergences-timeframe", "daily", "RSI divergence timeframe: daily or weekly")
	checkEMA := flag.Bool("check-ema-alerts", false, "Check EMA proximity alerts and write report if any are triggered")
	emaOutput := flag.String("ema-output", "ema-alerts.html", "Path to write the EMA proximity HTML report")
	emaState := flag.String("ema-state", "", "Path to EMA proximity alert state")
	emaTimeframe := flag.String("ema-timeframe", "daily", "EMA proximity timeframe: daily or weekly")
	emaThreshold := flag.Float64("ema-threshold", 2.0, "Maximum close distance from EMA, in percent")
	checkFinancialDigest := flag.Bool("check-financial-digest", false, "Write a standalone financial review for equities")
	financialDigestOutput := flag.String("financial-digest-output", "financial-review.html", "Path to the financial review HTML report")
	financialDigestTop := flag.Int("financial-digest-top", 50, "Number of financial candidates: 3, 5, 10, 20, 30 or 50")
	checkMarketDigest := flag.Bool("check-market-digest", false, "Check technical market signals and write a digest when signals are present")
	marketDigestOutput := flag.String("market-digest-output", "market-signals.html", "Path to write the market signal digest HTML report")
	marketDigestState := flag.String("market-digest-state", "", "Previous digest section membership (default: output path + .state.json)")
	marketDigestTop := flag.Int("market-digest-top", 10, "Number of top buy/reduce candidates: 3, 5 or 10")
	marketDigestTimeframe := flag.String("market-digest-timeframe", "both", "Market signal digest timeframe: daily, weekly, or both")
	marketDigestEMAThreshold := flag.Float64("market-digest-ema-threshold", 1.5, "Maximum close distance from EMA for the market digest, in percent")
	marketDigestWeeklyEMAThreshold := flag.Float64("market-digest-weekly-ema-threshold", 3.0, "Maximum close distance from weekly EMA for the market digest, in percent")
	flag.Parse()
	if *checkFinancialDigest && *checkMarketDigest {
		fmt.Fprintln(os.Stderr, "select either check-financial-digest or check-market-digest")
		os.Exit(1)
	}

	// Setup logging
	logLevel := slog.LevelInfo
	if *verbose {
		logLevel = slog.LevelDebug
	}
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: logLevel}))
	slog.SetDefault(logger)

	// Load configuration (from Gist if GIST_ID is set, otherwise local file)
	cfg, err := config.LoadAuto(*configPath)
	if err != nil {
		logger.Error("failed to load configuration", "error", err)
		os.Exit(1)
	}
	logger.Info("configuration loaded", "stocks", len(cfg.Stocks), "concurrency", cfg.Concurrency)
	cfg.AI.Enabled = cfg.AI.Enabled && cfg.Report.EnablePrompts

	// Create context with timeout
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()
	if *newsOnly {
		if err := runNewsReport(ctx, cfg, *outputPath, logger); err != nil {
			logger.Error("news report failed", "error", err)
			os.Exit(1)
		}
		return
	}

	// Price alert mode: check intraday variations, write report only if new alerts triggered
	if *checkAlerts {
		if err := runAlerts(ctx, cfg, *alertsOutput, *cryptoOnly, logger); err != nil {
			logger.Error("alert check failed", "error", err)
			os.Exit(1)
		}
		return
	}

	if *checkDivergences {
		timeframe, err := divergencealerts.ParseTimeframe(*divergencesTimeframe)
		if err != nil {
			logger.Error("invalid divergence timeframe", "error", err)
			os.Exit(1)
		}
		if err := runDivergenceAlerts(ctx, cfg, *divergencesOutput, *divergencesState, timeframe, logger); err != nil {
			logger.Error("divergence check failed", "error", err)
			os.Exit(1)
		}
		return
	}

	if *checkEMA {
		timeframe, err := emaalerts.ParseTimeframe(*emaTimeframe)
		if err != nil {
			logger.Error("invalid EMA timeframe", "error", err)
			os.Exit(1)
		}
		if err := runEMAAlerts(ctx, cfg, *emaOutput, *emaState, timeframe, *emaThreshold, logger); err != nil {
			logger.Error("EMA alert check failed", "error", err)
			os.Exit(1)
		}
		return
	}

	if *checkFinancialDigest {
		if err := runFinancialDigest(ctx, cfg, *financialDigestOutput, *financialDigestTop, logger); err != nil {
			logger.Error("financial review failed", "error", err)
			os.Exit(1)
		}
		return
	}

	if *checkMarketDigest {
		if err := runMarketDigest(ctx, cfg, *marketDigestOutput, *marketDigestTimeframe, *marketDigestEMAThreshold, *marketDigestWeeklyEMAThreshold, *marketDigestTop, logger, !*noSaveGist, *marketDigestState); err != nil {
			logger.Error("market digest check failed", "error", err)
			os.Exit(1)
		}
		return
	}

	// Twitter-only mode: fetch tweets and output a standalone prompt, skip Yahoo Finance entirely
	if *twitterOnly {
		if err := runTwitterPrompt(ctx, cfg, *twitterPromptPath, *promptOutput, logger); err != nil {
			logger.Error("twitter prompt failed", "error", err)
			os.Exit(1)
		}
		return
	}

	// Mock report mode: skip all API calls
	if *mock {
		if err := runMockReport(*outputPath, *promptHTMLOutput, cfg.Report, logger); err != nil {
			logger.Error("mock report failed", "error", err)
			os.Exit(1)
		}
		return
	}

	// Single stock check mode (triggered by -check or -ticker)
	if *check || *ticker != "" {
		if err := runSingleCheck(ctx, cfg, *ticker, logger); err != nil {
			logger.Error("check failed", "error", err)
			os.Exit(1)
		}
		return
	}

	// Full report mode
	if err := runFullReport(ctx, cfg, *outputPath, *promptOutput, *promptHTMLOutput, !*noTwitter, logger, !*noSaveGist); err != nil {
		logger.Error("analysis failed", "error", err)
		os.Exit(1)
	}
}

func runNewsReport(ctx context.Context, cfg *config.Config, outputPath string, logger *slog.Logger) error {
	digest, cryptoDigest := collectReportNews(ctx, cfg, logger)
	generator, err := report.NewGenerator(nil, nil, nil, nil)
	if err != nil {
		return err
	}
	content, err := generator.GenerateWithAI(nil, nil, "", nil, nil, digest, cryptoDigest)
	if err != nil {
		return err
	}
	if outputPath != "" {
		return os.WriteFile(outputPath, []byte(content), 0644)
	}
	fmt.Println(content)
	return nil
}

func collectReportNews(ctx context.Context, cfg *config.Config, logger *slog.Logger) (*news.Digest, *news.Digest) {
	portfolio, crypto := news.NewClient().CollectSections(ctx, cfg.Stocks, cfg.News, cfg.CryptoNews, time.Now())
	for _, section := range []struct {
		name   string
		digest *news.Digest
	}{{"portfolio", portfolio}, {"crypto", crypto}} {
		if d := section.digest; d != nil {
			logger.Info("news collected", "section", section.name, "articles", len(d.Articles), "failed_feeds", d.FailedFeeds, "total_feeds", d.TotalFeeds)
		}
	}
	return portfolio, crypto
}

func runMockReport(outputPath, promptHTMLOutput string, preferences config.ReportConfig, logger *slog.Logger) error {
	logger.Info("generating mock report")

	results := mockStockResults()

	var promptTemplate string
	if preferences.EnablePrompts {
		var err error
		promptTemplate, err = config.LoadPrompt()
		if err != nil {
			logger.Warn("failed to load prompt template", "error", err)
		}
	}

	const mockSep = "────────────────────────────────────────────────────────────"
	mockXGroups := []ai.XGroupSection{
		{
			Name: "Cryptos Traders",
			Content: mockSep + `
Tweets récents de l'utilisateur @CryptoBull
` + mockSep + `

1. [07 May 2026 22:14]
BTC holding 68k strong. Next resistance at 72k, support at 65k. ETF inflows still very positive — accumulating on any dip under 67k.

2. [07 May 2026 18:45]
ETH/BTC ratio bouncing off lows. Ethereum rotation incoming? Layer 2 activity at ATH this week.

3. [07 May 2026 11:02]
Altseason not dead — just waiting for BTC dominance to peak around 57-58%. Watch MATIC and SOL closely.

` + mockSep + `
Tweets récents de l'utilisateur @MacroCryptoFR
` + mockSep + `

1. [08 May 2026 07:30]
Fed meeting demain — si Powell reste dovish, BTC pourrait tester les 70k rapidement. Risk-on mode activé sur les marchés asiatiques ce matin.

2. [07 May 2026 20:15]
Liquidations massives de shorts hier soir. $85M en 4h. Le marché a nettoyé les positions faibles, bonne base pour la suite.
`,
		},
		{
			Name: "Tech & Semi Analysts",
			Content: mockSep + `
Tweets récents de l'utilisateur @SemiWatcher
` + mockSep + `

1. [08 May 2026 08:55]
NVDA supply chain checks positive for Q3. TSMC N3 allocations mostly going to NVDA and Apple. AMD losing share at hyperscalers — their MI300X ramp slower than expected.

2. [07 May 2026 17:30]
Intel foundry customers still thin. TSMC moat widening. Watch for any Broadcom/AVGO custom silicon announcements at Google Next next week.

3. [07 May 2026 14:00]
Photonic interconnects becoming the real bottleneck for 2027 AI clusters. Ayar Labs, Celestial AI and Marvell all moving fast. $MRVL undervalued here.

` + mockSep + `
Tweets récents de l'utilisateur @AICapitalParis
` + mockSep + `

1. [08 May 2026 09:10]
Kalray obtient un LOI d'un opérateur télécom européen pour déployer son processeur MPPA dans des applications edge 5G. Taille du deal pas divulguée mais pourrait être transformateur.

2. [07 May 2026 21:45]
Microsoft capex guidance Q3 > +40% YoY. Toute la chaîne data center en profite — $VRT, $ETN, $EATON en surveillance. Aussi regarder les équipementiers refroidissement liquide.
`,
		},
	}

	var manualPrompt string
	if preferences.EnablePrompts {
		var err error
		manualPrompt, err = ai.BuildPromptFromContent(results, promptTemplate, ai.PromptContext{XGroups: mockXGroups})
		if err != nil {
			logger.Warn("failed to build manual prompt, continuing without it", "error", err)
		}
	}

	generator, err := report.NewGenerator(
		map[string]string{"Tech": "zap", "Finance": "shield", "Energy": "us", "Crypto": "bitcoin"},
		map[string]int{"Tech": 1, "Finance": 2, "Energy": 3, "Crypto": 4},
		map[string]string{
			"Tech":    "AI infrastructure buildout driving exceptional growth in data centers, semiconductors and cloud.",
			"Finance": "Rate environment stabilizing; big banks well-capitalized but NIM pressure persists.",
		},
		map[string]int{"Tech": 8, "Finance": 6},
	)
	if err != nil {
		return fmt.Errorf("creating report generator: %w", err)
	}

	generator.ShowPositions = preferences.ShowPositions
	htmlReport, err := generator.GenerateWithAI(results, nil, manualPrompt, nil, nil)
	if err != nil {
		return fmt.Errorf("generating mock report: %w", err)
	}

	if outputPath != "" {
		if err := os.WriteFile(outputPath, []byte(htmlReport), 0644); err != nil {
			return fmt.Errorf("writing mock report to file: %w", err)
		}
		logger.Info("mock report written", "path", outputPath)
	} else {
		fmt.Println(htmlReport)
	}

	if promptHTMLOutput != "" && manualPrompt != "" {
		if err := os.WriteFile(promptHTMLOutput, []byte(buildPromptHTML(manualPrompt)), 0644); err != nil {
			return fmt.Errorf("writing prompt HTML to file: %w", err)
		}
		logger.Info("prompt HTML written", "path", promptHTMLOutput)
	}

	return nil
}

func runSingleCheck(ctx context.Context, cfg *config.Config, ticker string, logger *slog.Logger) error {
	// Find the stock to check
	var stock models.Stock

	if ticker == "" {
		// Pick a random stock
		idx := rand.Intn(len(cfg.Stocks))
		stock = cfg.Stocks[idx]
	} else {
		// Find by ticker, or create a minimal stock entry if not in config
		for _, s := range cfg.Stocks {
			if s.Ticker == ticker {
				stock = s
				break
			}
		}
		if stock.Ticker == "" {
			stock = models.Stock{Ticker: ticker, Name: ticker, Category: "Unknown"}
		}
	}

	// Analyze the stock
	analyzer := yahoo.NewAnalyzer(cfg, logger)
	result := analyzer.AnalyzeStock(ctx, stock)

	if result.Error != nil {
		return fmt.Errorf("failed to analyze %s: %w", stock.Ticker, result.Error)
	}

	// Output to console
	printStockResult(result)
	return nil
}

func printStockResult(r *models.StockResult) {
	// Determine trend indicator
	var trend string
	if r.IsPositive() {
		trend = "\033[32m▲\033[0m" // Green up arrow
	} else if r.IsNegative() {
		trend = "\033[31m▼\033[0m" // Red down arrow
	} else {
		trend = "\033[33m●\033[0m" // Yellow dot
	}

	// Determine RSI status
	var rsiStatus string
	if r.IsOversold() {
		rsiStatus = " \033[31m[OVERSOLD]\033[0m"
	} else if r.IsOverbought() {
		rsiStatus = " \033[32m[OVERBOUGHT]\033[0m"
	}

	// Format change with color
	var changeStr string
	if r.ChangePercent >= 0 {
		changeStr = fmt.Sprintf("\033[32m+%.2f%%\033[0m", r.ChangePercent)
	} else {
		changeStr = fmt.Sprintf("\033[31m%.2f%%\033[0m", r.ChangePercent)
	}

	fmt.Println()
	fmt.Printf("  %s %s (%s)\n", trend, r.Stock.Name, r.Stock.Ticker)
	fmt.Printf("  %-12s %s\n", "Category:", r.Stock.Category)
	fmt.Printf("  %-12s %.2f\n", "Price:", r.CurrentPrice)
	fmt.Printf("  %-12s %s\n", "Change:", changeStr)
	fmt.Printf("  %-12s %.1f%s\n", "RSI:", r.RSI, rsiStatus)
	fmt.Println()
}

func runFullReport(ctx context.Context, cfg *config.Config, outputPath, promptOutput, promptHTMLOutput string, fetchTweets bool, logger *slog.Logger, saveGist bool) error {
	// Resolve essential market data before tweets and portfolio requests consume
	// the operation's deadline or Yahoo request capacity.
	yahooClient := yahoo.NewClient(cfg.YahooAPI)
	marketData, marketErr := collectRequiredMarketData(ctx, yahooClient, logger, defaultMarketRetryPolicy())
	if marketErr != nil {
		return marketErr
	}
	marketBarometer, vixData, marketContext := marketData.Barometer, marketData.VIX, marketData.Context
	var tweets tweetCollection
	if fetchTweets {
		tweets = fetchAllXGroups(ctx, cfg, logger)
	}
	logger.Info("starting stock analysis",
		"stocks", len(cfg.Stocks),
		"concurrency", cfg.Concurrency,
	)

	// Create analyzer and fetch stock data
	analyzer := yahoo.NewAnalyzer(cfg, logger)

	startTime := time.Now()
	results := analyzer.AnalyzeAll(ctx, cfg.Stocks)
	elapsed := time.Since(startTime)

	logger.Info("analysis complete",
		"successful", len(results),
		"failed", len(cfg.Stocks)-len(results),
		"duration", elapsed.Round(time.Millisecond),
	)

	// Pre-populate earnings dates from existing Gist data to avoid re-fetching
	existing := config.LoadFundamentals()
	now := time.Now()
	skipped := 0
	for _, r := range results {
		r.CompanyProfile = existing[r.Stock.Ticker].CompanyProfile
		if f, ok := existing[r.Stock.Ticker]; ok && f.NextEarnings != "" {
			t, err := time.Parse(time.RFC3339, f.NextEarnings)
			if err == nil && t.After(now) {
				r.NextEarningsDate = &t
				skipped++
			}
		}
	}
	logger.Info("fetching earnings dates", "stocks", len(results)-skipped, "skipped", skipped)
	analyzer.FetchEarningsDates(ctx, results)
	logger.Info("earnings dates fetched")

	if len(results) == 0 {
		return fmt.Errorf("no stocks were successfully analyzed")
	}

	// Collect decision histories while the independent news and market context run.
	evaluationsDone := make(chan struct{})
	var decisionData decisionSnapshot
	go func() {
		defer close(evaluationsDone)
		decisionData = collectDecisions(ctx, cfg, results, logger)
	}()

	var promptTemplate string
	if cfg.AI.Enabled {
		var err error
		promptTemplate, err = config.LoadPrompt()
		if err != nil {
			logger.Warn("failed to load prompt template, continuing without it", "error", err)
		}
	}

	// Collect news independently of the optional AI analysis.
	newsDigest, cryptoDigest := collectReportNews(ctx, cfg, logger)
	var newsContext string
	if cfg.AI.Enabled {
		if newsDigest != nil {
			newsContext += newsDigest.Prompt()
		}
		if cryptoDigest != nil {
			newsContext += cryptoDigest.Prompt()
		}
	}

	var aiAnalysis *ai.Analysis
	var manualPrompt string
	var err error
	if cfg.AI.Enabled {
		if cfg.AI.Mode == "manual_prompt" {
			promptCtx := ai.PromptContext{XGroups: tweets.Groups, News: newsContext}
			if vixData != nil {
				promptCtx.VIXLine = fmt.Sprintf("- VIX: %s (%s) — %s\n", vixData.Price, vixData.Change, vixData.Level)
			}
			manualPrompt, err = ai.BuildPromptFromContent(results, promptTemplate, promptCtx)
			if err != nil {
				logger.Warn("failed to build manual prompt, continuing without it", "error", err)
			} else {
				logger.Info("manual prompt mode: prompt generated for copy-paste")
				if promptOutput != "" {
					if err := os.WriteFile(promptOutput, []byte(manualPrompt), 0644); err != nil {
						logger.Warn("failed to write prompt to file", "path", promptOutput, "error", err)
					} else {
						logger.Info("prompt written", "path", promptOutput)
					}
				}
				if promptHTMLOutput != "" {
					html := buildPromptHTML(manualPrompt)
					if err := os.WriteFile(promptHTMLOutput, []byte(html), 0644); err != nil {
						logger.Warn("failed to write prompt HTML to file", "path", promptHTMLOutput, "error", err)
					} else {
						logger.Info("prompt HTML written", "path", promptHTMLOutput)
					}
				}
			}
		} else {
			apiKey, provider := getAICredentials(cfg.AI.Provider)
			if apiKey != "" {
				logger.Info("running AI analysis", "provider", provider)

				aiClient := ai.NewClient(ai.ClientConfig{
					Provider: provider,
					APIKey:   apiKey,
					Model:    cfg.AI.Model,
				})
				aiAnalyzer := ai.NewAnalyzer(aiClient, promptTemplate)

				var err error
				aiAnalysis, err = aiAnalyzer.Analyze(ctx, results, ai.FormatXGroups(tweets.Groups)+newsContext)
				if err != nil {
					logger.Warn("AI analysis failed, continuing without it", "error", err)
				} else {
					logger.Info("AI analysis complete")
				}
			} else {
				logger.Warn("AI analysis enabled but no API key found", "provider", cfg.AI.Provider)
			}
		}
	}

	// Fetch and persist macro events. Official sources cover critical dates like FOMC;
	// Yahoo remains a best-effort supplement.
	var officialEvents []macro.Event
	if events, err := macro.UpcomingOfficialEvents(ctx, nil, time.Now(), 21); err != nil {
		logger.Warn("failed to fetch official macro events, continuing with supplements", "error", err)
	} else {
		officialEvents = events
		logger.Info("official macro events fetched", "count", len(officialEvents))
	}

	var yahooEvents []macro.Event
	events, calendarErr := yahooClient.GetEconomicEvents(ctx)
	if calendarErr != nil {
		logger.Warn("Yahoo economic calendar coverage is partial", "error", calendarErr)
	}
	for _, e := range events {
		yahooEvents = append(yahooEvents, macro.Event{
			Country:    e.Country,
			Name:       e.Name,
			Date:       e.Date,
			Category:   "Economic",
			Source:     e.Source,
			Importance: "unknown",
		})
	}
	logger.Info("yahoo economic events fetched", "count", len(yahooEvents))

	var cachedEvents []macro.Event
	if existing := config.LoadStockData(); existing != nil {
		cachedEvents = macro.Upcoming(existing.MacroEvents, time.Now(), 21)
	}
	macroEvents := macro.Merge(officialEvents, yahooEvents, cachedEvents)
	if len(macroEvents) == 0 {
		macroEvents = cachedEvents
		if len(macroEvents) > 0 {
			logger.Warn("using cached macro events because fresh fetch returned none", "count", len(macroEvents))
		}
	}
	var economicEvents []report.EconomicEventData
	for _, e := range macro.CalendarHighlights(macroEvents, time.Now(), 21) {
		economicEvents = append(economicEvents, report.EconomicEventData{
			Name: e.Name,
			Date: e.Date.Format("Mon 02 Jan, 15:04 MST"),
		})
	}
	// Wait before any renderer reads the evaluation fields on results.
	<-evaluationsDone
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("report generation deadline reached; report blocked: %w", err)
	}
	// Generate HTML report
	generator, err := report.NewGenerator(cfg.GetCategoryEmoji(), cfg.GetCategoryOrder(), cfg.GetCategoryNarrative(), cfg.GetCategoryNarrativeScore())
	if err != nil {
		return fmt.Errorf("creating report generator: %w", err)
	}

	generator.ShowPositions = cfg.Report.ShowPositions
	etfSeries := make(map[string]report.ETFSeries, len(cfg.Stocks))
	for _, stock := range cfg.Stocks {
		etfSeries[stock.Ticker] = report.ETFSeries{
			Daily:            decisionData.Daily[stock.Ticker].Candles,
			Weekly:           decisionData.Weekly[stock.Ticker].Candles,
			DailyTimezone:    decisionData.Daily[stock.Ticker].Timezone,
			WeeklyTimezone:   decisionData.Weekly[stock.Ticker].Timezone,
			WeeklySessionEnd: decisionData.Weekly[stock.Ticker].SessionEnd,
		}
	}
	generator.ETFOverview = report.BuildETFOverview(cfg.Stocks, etfSeries, time.Now())
	for _, row := range generator.ETFOverview {
		if row.Daily.RSI == "Indisponible" || row.Weekly.RSI == "Indisponible" {
			logger.Warn("ETF rotation data incomplete", "ticker", row.Ticker, "daily_rsi", row.Daily.RSI, "weekly_rsi", row.Weekly.RSI)
		}
	}
	generator.TwitterAccounts = tweets.Accounts
	generator.Barometer = marketBarometer
	generator.MarketContext = marketContext
	generator.MacroAlerts = macro.NearbyAlerts(macroEvents, time.Now())
	if calendarErr != nil {
		generator.EconomicCalendarWarning = "Calendrier partiel : actualisation Yahoo indisponible, certaines publications peuvent manquer."
	}
	htmlReport, err := generator.GenerateWithAI(results, aiAnalysis, manualPrompt, vixData, economicEvents, newsDigest, cryptoDigest)
	if err != nil {
		return fmt.Errorf("generating report: %w", err)
	}

	// Save fundamentals to Gist so stock-portfolio can read them without re-fetching
	signals := generator.ExtractSignals(results)
	if !saveGist {
		logger.Info("Gist cache update skipped for local preview")
	} else if err := config.SaveFundamentals(results, signals, macroEvents); err != nil {
		logger.Warn("failed to save stock data to gist, continuing", "error", err)
	} else {
		logger.Info("stock data saved to gist", "macro_events", len(macroEvents))
	}

	// Output report
	if outputPath != "" {
		if err := os.WriteFile(outputPath, []byte(htmlReport), 0644); err != nil {
			return fmt.Errorf("writing report to file: %w", err)
		}
		logger.Info("report written", "path", outputPath)
	} else {
		fmt.Println(htmlReport)
	}

	return nil
}

// runAlerts checks intraday price variations against configured thresholds.
// It writes an HTML report to outputPath only when new (not yet sent today) alerts are triggered.
func runAlerts(ctx context.Context, cfg *config.Config, outputPath string, cryptoOnly bool, logger *slog.Logger) error {
	if !cfg.Alerts.Enabled {
		logger.Info("alerts disabled in config, skipping")
		return nil
	}

	statePath := cfg.Alerts.StatePath
	if statePath == "" {
		statePath = ".alert-state.json"
	}

	// Build lookup map and ticker list (override or all stocks)
	stockMap := make(map[string]models.Stock, len(cfg.Stocks))
	for _, s := range cfg.Stocks {
		stockMap[s.Ticker] = s
	}
	tickers := cfg.Alerts.Tickers
	if len(tickers) == 0 {
		tickers = make([]string, len(cfg.Stocks))
		for i, s := range cfg.Stocks {
			tickers[i] = s.Ticker
		}
	}

	// Filter to crypto-only when explicitly requested or on weekends
	isWeekend := time.Now().Weekday() == time.Saturday || time.Now().Weekday() == time.Sunday
	if cryptoOnly || isWeekend {
		filtered := tickers[:0]
		for _, t := range tickers {
			if s, ok := stockMap[t]; ok && s.Category == "Cryptos" {
				filtered = append(filtered, t)
			}
		}
		tickers = filtered
		if cryptoOnly {
			logger.Info("crypto-only mode: checking crypto assets only", "tickers", tickers)
		} else {
			logger.Info("weekend: checking crypto only", "tickers", tickers)
		}
	}

	// Fetch intraday prices concurrently
	client := yahoo.NewClient(cfg.YahooAPI)
	type result struct {
		price *yahoo.IntradayPrice
		err   error
	}
	ch := make(chan result, len(tickers))
	for _, ticker := range tickers {
		go func(t string) {
			p, err := client.GetIntradayPrice(ctx, t)
			ch <- result{p, err}
		}(ticker)
	}

	prices := make([]alerts.IntradayPrice, 0, len(tickers))
	for range tickers {
		r := <-ch
		if r.err != nil {
			logger.Warn("failed to fetch intraday price", "error", r.err)
			continue
		}
		if r.price.Stale {
			logger.Debug("skipping stale data (market not yet open)", "ticker", r.price.Ticker)
			continue
		}
		stock := stockMap[r.price.Ticker]
		prices = append(prices, alerts.IntradayPrice{
			Stock:         stock,
			OpenPrice:     r.price.OpenPrice,
			CurrentPrice:  r.price.CurrentPrice,
			ChangePercent: r.price.ChangePercent,
		})
	}

	// Load state and check for new alerts
	state, err := alerts.LoadState(statePath)
	if err != nil {
		return fmt.Errorf("loading alert state: %w", err)
	}

	triggered := alerts.Check(prices, cfg.Alerts.Thresholds, state)

	// Always save state (even if no new alerts, to persist MarkSent calls)
	if err := state.Save(statePath); err != nil {
		logger.Warn("failed to save alert state", "error", err)
	}

	if len(triggered) == 0 {
		logger.Info("no new price alerts triggered")
		return nil
	}

	logger.Info("price alerts triggered", "count", len(triggered))
	for _, a := range triggered {
		logger.Info("alert", "ticker", a.Stock.Ticker, "change", fmt.Sprintf("%.2f%%", a.ChangePercent), "threshold", a.Threshold)
	}

	// Write HTML report
	html := alerts.GenerateReport(triggered)
	if err := os.WriteFile(outputPath, []byte(html), 0644); err != nil {
		return fmt.Errorf("writing alerts report: %w", err)
	}
	logger.Info("alerts report written", "path", outputPath)
	return nil
}

// runDivergenceAlerts checks recent RSI bullish/bearish divergences using the
// shared stock-portfolio chart engine. It writes a separate HTML report only
// when a new divergence is detected for the current timeframe scope.
func runDivergenceAlerts(ctx context.Context, cfg *config.Config, outputPath string, statePath string, timeframe divergencealerts.Timeframe, logger *slog.Logger) error {
	triggered, err := collectDivergenceAlerts(ctx, cfg, statePath, timeframe, logger)
	if err != nil {
		return err
	}

	if len(triggered) == 0 {
		logger.Info("no new RSI divergences triggered", "timeframe", timeframe.String())
		return nil
	}

	logger.Info("RSI divergences triggered", "count", len(triggered), "timeframe", timeframe.String())
	for _, alert := range triggered {
		logger.Info("divergence", "ticker", alert.Stock.Ticker, "timeframe", timeframe.String(), "kind", alert.Divergence.Kind, "from", alert.Divergence.FromTime, "to", alert.Divergence.ToTime)
	}

	html := divergencealerts.GenerateReportForTimeframe(triggered, timeframe)
	if err := os.WriteFile(outputPath, []byte(html), 0644); err != nil {
		return fmt.Errorf("writing divergence report: %w", err)
	}
	logger.Info("divergence report written", "path", outputPath)
	return nil
}

func collectDivergenceAlerts(ctx context.Context, cfg *config.Config, statePath string, timeframe divergencealerts.Timeframe, logger *slog.Logger) ([]divergencealerts.Alert, error) {
	if statePath == "" {
		statePath = timeframe.DefaultStatePath()
	}
	state, err := divergencealerts.LoadStateForTimeframe(statePath, timeframe)
	if err != nil {
		return nil, fmt.Errorf("loading divergence state: %w", err)
	}

	client := divergencealerts.NewClient(cfg.YahooAPI)
	var triggered []divergencealerts.Alert
	for _, stock := range cfg.Stocks {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}

		alertsForStock, err := client.Check(ctx, stock, timeframe)
		if err != nil {
			logger.Warn("failed to check divergences", "ticker", stock.Ticker, "timeframe", timeframe.String(), "error", err)
			continue
		}
		for _, alert := range alertsForStock {
			key := divergencealerts.Key(alert.Stock.Ticker, timeframe, alert.Divergence)
			if state.Has(key) {
				continue
			}
			state.Mark(key)
			triggered = append(triggered, alert)
		}
	}

	if err := state.Save(statePath); err != nil {
		logger.Warn("failed to save divergence state", "error", err)
	}

	return triggered, nil
}

func collectAllDivergenceAlerts(ctx context.Context, cfg *config.Config, timeframe divergencealerts.Timeframe, logger *slog.Logger) ([]divergencealerts.Alert, error) {
	client := divergencealerts.NewClient(cfg.YahooAPI)
	var triggered []divergencealerts.Alert
	for _, stock := range cfg.Stocks {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}

		alertsForStock, err := client.Check(ctx, stock, timeframe)
		if err != nil {
			logger.Warn("failed to check divergences", "ticker", stock.Ticker, "timeframe", timeframe.String(), "error", err)
			continue
		}
		triggered = append(triggered, alertsForStock...)
	}
	return triggered, nil
}

// runEMAAlerts checks whether the latest daily or weekly candle is touching or
// closing near EMA50, EMA100, or EMA200.
func runEMAAlerts(ctx context.Context, cfg *config.Config, outputPath string, statePath string, timeframe emaalerts.Timeframe, thresholdPercent float64, logger *slog.Logger) error {
	triggered, err := collectEMAAlerts(ctx, cfg, statePath, timeframe, thresholdPercent, logger)
	if err != nil {
		return err
	}

	if len(triggered) == 0 {
		logger.Info("no new EMA proximity alerts triggered", "timeframe", timeframe.String(), "threshold", thresholdPercent)
		return nil
	}

	logger.Info("EMA proximity alerts triggered", "count", len(triggered), "timeframe", timeframe.String(), "threshold", thresholdPercent)
	for _, alert := range triggered {
		logger.Info("EMA proximity", "ticker", alert.Stock.Ticker, "timeframe", timeframe.String(), "period", alert.Period, "distance", fmt.Sprintf("%.2f%%", alert.DistancePercent), "touched", alert.Touched)
	}

	html := emaalerts.GenerateReport(triggered, timeframe, thresholdPercent)
	if err := os.WriteFile(outputPath, []byte(html), 0644); err != nil {
		return fmt.Errorf("writing EMA alert report: %w", err)
	}
	logger.Info("EMA alert report written", "path", outputPath)
	return nil
}

func collectEMAAlerts(ctx context.Context, cfg *config.Config, statePath string, timeframe emaalerts.Timeframe, thresholdPercent float64, logger *slog.Logger) ([]emaalerts.Alert, error) {
	if thresholdPercent < 0 {
		return nil, fmt.Errorf("EMA threshold must be positive")
	}
	if statePath == "" {
		statePath = timeframe.DefaultStatePath()
	}
	state, err := emaalerts.LoadStateForTimeframe(statePath, timeframe)
	if err != nil {
		return nil, fmt.Errorf("loading EMA alert state: %w", err)
	}

	client := emaalerts.NewClient(cfg.YahooAPI)
	var triggered []emaalerts.Alert
	for _, stock := range cfg.Stocks {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}

		alertsForStock, err := client.Check(ctx, stock, timeframe, thresholdPercent)
		if err != nil {
			logger.Warn("failed to check EMA proximity", "ticker", stock.Ticker, "timeframe", timeframe.String(), "error", err)
			continue
		}
		for _, alert := range alertsForStock {
			key := emaalerts.Key(alert)
			if state.Has(key) {
				continue
			}
			state.Mark(key)
			triggered = append(triggered, alert)
		}
	}

	if err := state.Save(statePath); err != nil {
		logger.Warn("failed to save EMA alert state", "error", err)
	}

	return triggered, nil
}

func runMarketDigest(ctx context.Context, cfg *config.Config, outputPath string, timeframeValue string, emaThreshold float64, weeklyEMAThreshold float64, topCount int, logger *slog.Logger, saveGist bool, statePath string) error {
	if topCount != 3 && topCount != 5 && topCount != 10 {
		return fmt.Errorf("market-digest-top must be 3, 5 or 10")
	}
	if timeframeValue != "daily" && timeframeValue != "weekly" && timeframeValue != "both" {
		return fmt.Errorf("unsupported market digest timeframe %q", timeframeValue)
	}
	if emaThreshold < 0 || weeklyEMAThreshold < 0 {
		return fmt.Errorf("EMA thresholds must be positive")
	}
	if statePath == "" {
		statePath = outputPath + ".state.json"
	}
	scope := marketdigest.HistoryScope(timeframeValue, emaThreshold, weeklyEMAThreshold, topCount)
	previous, err := marketdigest.LoadHistory(statePath, scope)
	if err != nil {
		logger.Warn("digest history unavailable; starting a new baseline", "path", statePath, "error", err)
	} else if previous == nil {
		logger.Info("no compatible digest history; establishing baseline without highlights or rank arrows", "path", statePath, "scope", scope)
	} else {
		logger.Info("digest history loaded for section entries and rank comparison", "path", statePath, "scope", scope)
	}
	snapshot, err := collectDigestWithRetry(ctx, func(ctx context.Context) decisionSnapshot {
		return collectDecisions(ctx, cfg, nil, logger)
	}, logger, digestRetryPolicy{Delays: []time.Duration{30 * time.Second, time.Minute}, Wait: waitForMarketRetry})
	if err != nil {
		return err
	}
	profiles := digestProfiles(ctx, snapshot.Results, cfg.Concurrency, time.Now(), yahoo.NewClient(cfg.YahooAPI).GetCompanyProfile, logger)
	asOf := time.Now()
	market, rotation := digestMarket(ctx, snapshot, technicalalerts.NewClient(cfg.YahooAPI), asOf, logger)
	if err := ctx.Err(); err != nil {
		return err
	}
	var dd, wd []divergencealerts.Alert
	var dt, wt []technicalalerts.Alert
	changes := map[string]marketdigest.ChangeSummary{}
	options := marketdigest.RankingOptions{
		Rotation: rotation,
		Limit:    topCount, Now: asOf, Stocks: cfg.Stocks, Previous: previous, Changes: changes,
		Evaluations: map[string]models.Evaluation{}, EntryTimings: map[string]decisions.EntryTiming{},
		ExitTimings: map[string]decisions.ExitTiming{},
	}
	for _, r := range snapshot.Results {
		ticker := r.Stock.Ticker
		daily := snapshot.Daily[ticker]
		d, w := daily.Candles, snapshot.Weekly[ticker].Candles
		dailyDivs := divergencealerts.RecentDailyCandles(r.Stock, d, options.Now)
		weeklyDivs := divergencealerts.CheckCandles(r.Stock, w)
		dd = append(dd, dailyDivs...)
		wd = append(wd, weeklyDivs...)
		dt = append(dt, technicalalerts.CheckCandles(r.Stock, technicalalerts.Daily, d, emaThreshold)...)
		wt = append(wt, technicalalerts.CheckCandles(r.Stock, technicalalerts.Weekly, w, weeklyEMAThreshold)...)
		e := r.Evaluation
		options.Evaluations[ticker] = *e
		changes[ticker] = marketdigest.RollingChanges(d, daily.Timezone, options.Now)
		buy := e.Eligible && (e.Signal == "BUY" || e.Signal == "STRONG BUY")
		held := r.Stock.IsInPortfolio() && (e.QuoteType == "EQUITY" || e.QuoteType == "ETF")
		if buy || held {
			series := decisionSeries(daily)
			exposure := market.Exposure(ticker, e.QuoteType, profiles[ticker], series, options.Now)
			bearish := decisions.BearishDivergences{
				Daily: hasBearishDivergence(dailyDivs), Weekly: hasBearishDivergence(weeklyDivs),
			}
			if buy {
				options.EntryTimings[ticker] = decisions.AssessMarketEntry(series, options.Now, bearish, exposure, market.VIX)
			}
			if held {
				options.ExitTimings[ticker] = decisions.AssessPosition(decisions.PositionInput{
					Result: r, Daily: series, Bearish: bearish, Exposure: exposure,
					VIX: market.VIX, Entry: options.EntryTimings[ticker],
				}, options.Now)
			}
		}
	}
	var html string
	if timeframeValue == "both" {
		html = marketdigest.GenerateMultiTimeframeReportWithChanges(dd, dt, wd, wt, emaThreshold, weeklyEMAThreshold, cfg.GetCategoryOrder(), changes, options)
	} else if timeframeValue == "weekly" {
		html = marketdigest.GenerateReportWithCategoryOrder(wd, wt, "weekly", weeklyEMAThreshold, cfg.GetCategoryOrder(), options)
	} else {
		html = marketdigest.GenerateReportWithCategoryOrder(dd, dt, "daily", emaThreshold, cfg.GetCategoryOrder(), options)
	}
	if err := os.WriteFile(outputPath, []byte(html), 0644); err != nil {
		return fmt.Errorf("writing market signal digest: %w", err)
	}
	if saveGist {
		if err := config.SaveDigest(ctx, options.Evaluations, profiles); err != nil {
			return fmt.Errorf("saving shared evaluations (report written): %w", err)
		}
	}
	if err := marketdigest.SnapshotSections(options, scope).Save(statePath); err != nil {
		return fmt.Errorf("saving digest history (report written): %w", err)
	}
	logger.Info("market signal digest written", "path", outputPath)
	return nil
}

func hasBearishDivergence(alerts []divergencealerts.Alert) bool {
	for _, alert := range alerts {
		if alert.Divergence.Kind == "bearish" {
			return true
		}
	}
	return false
}

func collectTechnicalAlerts(ctx context.Context, cfg *config.Config, statePath string, timeframe technicalalerts.Timeframe, emaThresholdPercent float64, logger *slog.Logger) ([]technicalalerts.Alert, error) {
	if emaThresholdPercent < 0 {
		return nil, fmt.Errorf("EMA threshold must be positive")
	}
	if statePath == "" {
		statePath = timeframe.DefaultStatePath()
	}
	state, err := technicalalerts.LoadStateForTimeframe(statePath, timeframe)
	if err != nil {
		return nil, fmt.Errorf("loading technical alert state: %w", err)
	}

	client := technicalalerts.NewClient(cfg.YahooAPI)
	var triggered []technicalalerts.Alert
	for _, stock := range cfg.Stocks {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}

		alertsForStock, err := client.Check(ctx, stock, timeframe, emaThresholdPercent)
		if err != nil {
			logger.Warn("failed to check technical signals", "ticker", stock.Ticker, "timeframe", timeframe.String(), "error", err)
			continue
		}
		for _, alert := range alertsForStock {
			key := technicalalerts.Key(alert)
			if state.Has(key) {
				continue
			}
			state.Mark(key)
			triggered = append(triggered, alert)
		}
	}

	if err := state.Save(statePath); err != nil {
		logger.Warn("failed to save technical alert state", "error", err)
	}

	return triggered, nil
}

func collectAllTechnicalAlerts(ctx context.Context, cfg *config.Config, timeframe technicalalerts.Timeframe, emaThresholdPercent float64, logger *slog.Logger) ([]technicalalerts.Alert, error) {
	if emaThresholdPercent < 0 {
		return nil, fmt.Errorf("EMA threshold must be positive")
	}
	client := technicalalerts.NewClient(cfg.YahooAPI)
	var triggered []technicalalerts.Alert
	for _, stock := range cfg.Stocks {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}

		alertsForStock, err := client.Check(ctx, stock, timeframe, emaThresholdPercent)
		if err != nil {
			logger.Warn("failed to check technical signals", "ticker", stock.Ticker, "timeframe", timeframe.String(), "error", err)
			continue
		}
		triggered = append(triggered, alertsForStock...)
	}
	return triggered, nil
}

// runTwitterPrompt fetches tweets from all xGroups and writes a standalone prompt to promptOutput (or stdout).
func runTwitterPrompt(ctx context.Context, cfg *config.Config, templatePath string, promptOutput string, logger *slog.Logger) error {
	groups := fetchAllXGroups(ctx, cfg, logger).Groups
	if len(groups) == 0 {
		return fmt.Errorf("no tweets fetched — check xGroups in twitter config")
	}

	tmpl, err := os.ReadFile(templatePath)
	if err != nil {
		return fmt.Errorf("reading twitter prompt template %q: %w", templatePath, err)
	}

	var sb strings.Builder
	sb.Write(tmpl)
	for _, g := range groups {
		sb.WriteString(fmt.Sprintf("\n\n## %s\n\n", g.Name))
		sb.WriteString(g.Content)
	}
	prompt := sb.String()

	if promptOutput != "" {
		if err := os.WriteFile(promptOutput, []byte(prompt), 0644); err != nil {
			return fmt.Errorf("writing twitter prompt to file: %w", err)
		}
		logger.Info("twitter prompt written", "path", promptOutput)
	} else {
		fmt.Println(prompt)
	}
	return nil
}

type tweetCollection struct {
	Groups   []ai.XGroupSection
	Accounts []report.TwitterAccountData
}

// fetchAllXGroups retains each account's outcome, independently of AI prompts.
func fetchAllXGroups(ctx context.Context, cfg *config.Config, logger *slog.Logger) tweetCollection {
	var result tweetCollection
	if !cfg.Twitter.Enabled {
		logger.Info("twitter disabled, skipping")
		return result
	}
	if len(cfg.XGroups) == 0 {
		logger.Warn("twitter enabled but no xGroups configured")
		return result
	}
	logger.Info("fetching tweets", "groups", len(cfg.XGroups))

	maxTweets := cfg.Twitter.MaxTweets
	if maxTweets <= 0 {
		maxTweets = 4
	}

	fetcher, initErr := twitter.NewFetcher(cfg.Twitter.Provider, os.Getenv("TWITTER_BEARER_TOKEN"), cfg.Twitter.NitterInstances)
	if initErr != nil {
		logger.Warn("twitter fetcher init failed", "error", initErr)
	}

	delay := time.Duration(cfg.Twitter.RequestDelaySeconds) * time.Second
	if delay <= 0 {
		delay = 1 * time.Second
	}

	first := true
	for _, group := range cfg.XGroups {
		for _, account := range group.Accounts {
			account = strings.TrimPrefix(strings.TrimSpace(account), "@")
			if account == "" {
				continue
			}
			if !first && initErr == nil && ctx.Err() == nil {
				select {
				case <-time.After(delay):
				case <-ctx.Done():
				}
			}
			first = false

			outcome := report.TwitterAccountData{Group: group.Name, Username: account}
			var tweets []twitter.Tweet
			err := initErr
			if err == nil {
				err = ctx.Err()
			}
			if err == nil {
				tweets, err = fetcher.GetRecentTweets(ctx, account, maxTweets)
			}
			if err != nil {
				logger.Warn("failed to fetch tweets", "user", account, "error", err)
				outcome.FetchFailed = true
				result.Accounts = append(result.Accounts, outcome)
				continue
			}
			logger.Info("tweets fetched", "group", group.Name, "user", account, "total", len(tweets))
			tweets = twitter.FilterRecent(tweets)
			outcome.Tweets = tweets
			result.Accounts = append(result.Accounts, outcome)
			logger.Info("tweets after filter", "group", group.Name, "user", account, "recent", len(tweets))
			if content := twitter.FormatTweets(account, tweets); content != "" {
				result.Groups = append(result.Groups, ai.XGroupSection{Name: group.Name, Accounts: []string{account}, Content: content})
			}
		}
	}
	return result
}

// getAICredentials returns the API key and provider based on config and environment.
// It checks environment variables in order: configured provider first, then fallbacks.
func getAICredentials(configuredProvider string) (string, ai.Provider) {
	// Map of providers to their environment variable names
	providerEnvVars := map[ai.Provider]string{
		ai.ProviderGemini:    "GEMINI_API_KEY",
		ai.ProviderAnthropic: "ANTHROPIC_API_KEY",
	}

	// Try configured provider first
	provider := ai.Provider(configuredProvider)
	if envVar, ok := providerEnvVars[provider]; ok {
		if apiKey := os.Getenv(envVar); apiKey != "" {
			return apiKey, provider
		}
	}

	// Fallback: try all providers in order
	fallbackOrder := []ai.Provider{ai.ProviderGemini, ai.ProviderAnthropic}
	for _, p := range fallbackOrder {
		if apiKey := os.Getenv(providerEnvVars[p]); apiKey != "" {
			return apiKey, p
		}
	}

	return "", ai.Provider(configuredProvider)
}

type promptSection struct {
	title   string
	content string
}

func splitPromptSections(prompt string) []promptSection {
	lines := strings.Split(prompt, "\n")
	var sections []promptSection
	currentTitle := "Section 1 — Données & Instructions"
	var currentLines []string

	i := 0
	for i < len(lines) {
		line := lines[i]
		if strings.HasPrefix(line, "════") {
			content := strings.TrimSpace(strings.Join(currentLines, "\n"))
			if content != "" {
				sections = append(sections, promptSection{title: currentTitle, content: content})
			}
			i++
			if i < len(lines) {
				currentTitle = strings.TrimSpace(lines[i])
			}
			i++ // skip closing ════ line
			currentLines = nil
		} else {
			currentLines = append(currentLines, line)
		}
		i++
	}
	if content := strings.TrimSpace(strings.Join(currentLines, "\n")); content != "" {
		sections = append(sections, promptSection{title: currentTitle, content: content})
	}
	return sections
}

func buildPromptHTML(prompt string) string {
	escaper := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
	sections := splitPromptSections(prompt)

	var sb strings.Builder
	for i, s := range sections {
		id := fmt.Sprintf("sec%d", i)
		sb.WriteString(fmt.Sprintf(`<div class="section">
<div class="sec-hdr">
<span class="sec-title">%s</span>
</div>
<pre id="%s">%s</pre>
</div>
`, escaper.Replace(s.title), id, escaper.Replace(s.content)))
	}

	return `<!DOCTYPE html>
<html lang="fr">
<head>
<meta charset="UTF-8">
<style>
body{font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,Arial,sans-serif;background:#f6f8fa;padding:20px;margin:0}
.wrap{max-width:960px;margin:0 auto}
.hdr{background:linear-gradient(135deg,#6e40c9 0%,#9a6dd7 100%);color:#fff;padding:24px;text-align:center;border-radius:12px;margin-bottom:20px}
.hdr h2{font-size:20px;font-weight:700;margin:0 0 8px}
.hdr p{font-size:13px;opacity:.9;margin:0}
.section{background:#fff;border:1px solid #d0d7de;border-radius:12px;overflow:hidden;margin-bottom:16px}
.sec-hdr{padding:12px 16px;background:#f0eafa;border-bottom:1px solid #d0d7de}
.sec-title{font-size:13px;font-weight:700;color:#6e40c9;letter-spacing:.03em}
pre{background:#1e1e2e;color:#cdd6f4;font-family:'SF Mono',Monaco,'Inconsolata',monospace;font-size:12px;line-height:1.6;padding:20px;white-space:pre-wrap;word-break:break-word;margin:0}
</style>
</head>
<body>
<div class="wrap">
<div class="hdr">
<h2>Prompt pour analyse IA</h2>
<p>Copiez chaque section et collez-la dans un modèle IA.</p>
</div>
` + sb.String() + `</div>
</body>
</html>`
}
