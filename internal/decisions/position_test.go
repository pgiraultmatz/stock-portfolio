package decisions

import (
	"math"
	"strings"
	"testing"
	"time"

	"stock-portfolio/internal/models"
)

func positionFixture(recovery bool) PositionInput {
	in := fixture()
	in.Quality.OperatingMargin = ptr(.25)
	in.Quality.OperatingCashflow = ptr(120)
	next := testNow.AddDate(0, 0, 20)
	in.Earnings = &next
	if recovery {
		in.Daily = entrySeries()
		c := in.Daily.Candles
		c[len(c)-2].Close = 99.9
	} else {
		in.Daily = trend(testNow.AddDate(0, 0, -1), 24*time.Hour, false)
		in.Weekly = trend(testNow.AddDate(0, 0, -7), 7*24*time.Hour, false)
		c := in.Daily.Candles
		for i := range c {
			c[i].Volume = 1000
		}
		c[len(c)-6].Low = c[len(c)-1].Close - 2
	}
	return PositionInput{
		Result: &models.StockResult{Evaluation: Evaluate(in, testNow), FinancialQuality: in.Quality},
		Daily:  in.Daily,
		Entry:  AssessEntry(in.Daily, testNow, BearishDivergences{}),
	}
}

func TestPositionUsesFundamentalsWithoutChangingSwingOrTechnical(t *testing.T) {
	in := positionFixture(false)
	e := in.Result.Evaluation
	before, score := e.Signal, e.Score
	if raw := AssessExit(in.Daily, testNow, in.Bearish, in.Exposure, in.VIX); raw.Action != Exit {
		t.Fatal(raw)
	}
	got := AssessPosition(in, testNow)
	if got.Action != ExitHold || got.TechnicalAction != Exit || !strings.Contains(got.Financials, "Valorisation +2.0") ||
		!strings.Contains(got.Reason, "MACD") || !strings.Contains(got.Rationale, "support préservé") {
		t.Fatal(got)
	}
	if e.Signal != before || e.Score != score {
		t.Fatal("position review changed the swing evaluation")
	}
	in.Result.Evaluation.QuoteType = "ETF"
	if got := AssessPosition(in, testNow); got.Action != Exit || got.TechnicalAction != "" || !strings.Contains(got.Financials, "ETF") {
		t.Fatal(got)
	}
	no := false
	in.Result.Stock.InPortfolio = &no
	if got := AssessPosition(in, testNow); got != (ExitTiming{}) {
		t.Fatal(got)
	}
}

func TestPositionCorrectionAndBreakdown(t *testing.T) {
	for _, tc := range []struct {
		name      string
		change    func(*exitMetrics, *models.StockResult)
		raw, want string
	}{
		{"weak trend intact support", func(m *exitMetrics, r *models.StockResult) {}, Exit, ExitHold},
		{"relative lag intact support", func(m *exitMetrics, r *models.StockResult) { m.weakMACD = false }, Reduce, ExitHold},
		{"expensive", func(m *exitMetrics, r *models.StockResult) { r.Evaluation.Pullback.Valuation = -.5 }, Exit, Reduce},
		{"neutral valuation", func(m *exitMetrics, r *models.StockResult) { r.Evaluation.Pullback.Valuation = 0 }, Exit, ExitHold},
		{"cash generation required", func(m *exitMetrics, r *models.StockResult) { r.FinancialQuality.OperatingCashflow = ptr(-1) }, Exit, Reduce},
		{"net loss", func(m *exitMetrics, r *models.StockResult) { r.Evaluation.Pullback.NetLoss = true }, Exit, Reduce},
		{"broken despite quality", func(m *exitMetrics, r *models.StockResult) { m.support = 101 }, Exit, Reduce},
		{"distribution despite quality", func(m *exitMetrics, r *models.StockResult) { m.relativeVolume = 1.5 }, Exit, Reduce},
		{"previous support not recovered", func(m *exitMetrics, r *models.StockResult) { m.lostPreviousSupport = true }, Exit, Reduce},
		{"broken and weak", func(m *exitMetrics, r *models.StockResult) {
			m.support = 101
			r.Evaluation.Pullback.Quality = -2
			r.Evaluation.Pullback.NetLoss = true
		}, Exit, Exit},
		{"weak business without break", func(m *exitMetrics, r *models.StockResult) {
			r.Evaluation.Pullback.Quality = -2
			r.Evaluation.Pullback.Valuation = -1
		}, Exit, Reduce},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := positionFixture(false).Result
			r.Evaluation.Price = 100
			m := exitMetrics{entryMetrics: entryMetrics{price: 100, ema20: 102, ema50: 105, previousEMA50: 105, atr: 2, support: 98, rsi: 37, relativeVolume: 1}, previousClose: 103, weakMACD: true}
			tc.change(&m, r)
			raw := classifyExit(m, Exposure{HasRelative: true, Relative20: -4, HasRelative5: true, Relative5: -1}, Volatility{})
			got := reviewEquity(raw, m, r, EntryTiming{}, r.Evaluation.PriceAt, testNow)
			if raw.Action != tc.raw || got.Action != tc.want {
				t.Fatalf("technical %s, review %+v", raw.Action, got)
			}
		})
	}
}

func TestPositionReinforcementRequiresAllConfirmations(t *testing.T) {
	if got := AssessPosition(positionFixture(true), testNow); got.Action != Reinforce || got.TechnicalAction != ExitHold {
		t.Fatal(got)
	}
	for name, change := range map[string]func(*PositionInput){
		"pullback":               func(p *PositionInput) { p.Entry.Action = WaitPullback },
		"breakout pending":       func(p *PositionInput) { p.Entry.Action = WatchBreakout },
		"unknown entry":          func(p *PositionInput) { p.Entry = EntryTiming{} },
		"earnings warning":       func(p *PositionInput) { p.Result.Evaluation.Warnings = []string{"WAIT EARNINGS"} },
		"earnings boundary":      func(p *PositionInput) { date := testNow.AddDate(0, 0, 7); p.Result.Evaluation.EarningsAt = &date },
		"unknown earnings":       func(p *PositionInput) { p.Result.Evaluation.EarningsAt = nil },
		"weak momentum":          func(p *PositionInput) { p.Result.Evaluation.Daily = 1 },
		"weekly":                 func(p *PositionInput) { p.Result.Evaluation.Weekly = 0 },
		"no swing buy":           func(p *PositionInput) { p.Result.Evaluation.Signal = "ACCUMULATE" },
		"expensive":              func(p *PositionInput) { p.Result.Evaluation.Pullback.Valuation = -1 },
		"weak operating quality": func(p *PositionInput) { p.Result.Evaluation.Pullback.Quality = 0 },
		"divergence":             func(p *PositionInput) { p.Bearish.Weekly = true },
		"no recent recovery": func(p *PositionInput) {
			c := p.Daily.Candles
			for i := len(c) - 6; i < len(c)-1; i++ {
				c[i].Close = 100.1
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			p := positionFixture(true)
			change(&p)
			if got := AssessPosition(p, testNow); got.Action == Reinforce {
				t.Fatal(got)
			}
		})
	}
}

func TestPositionRejectsUnusableFundamentals(t *testing.T) {
	for name, change := range map[string]func(*models.StockResult){
		"no financials":          func(r *models.StockResult) { r.FinancialQuality = nil },
		"future":                 func(r *models.StockResult) { r.FinancialQuality.CollectedAt = testNow.Add(time.Minute) },
		"stale":                  func(r *models.StockResult) { r.FinancialQuality.CollectedAt = testNow.Add(-25 * time.Hour) },
		"wrong close":            func(r *models.StockResult) { r.Evaluation.PriceAt = r.Evaluation.PriceAt.Add(-24 * time.Hour) },
		"invalid":                func(r *models.StockResult) { r.FinancialQuality.FreeCashflow = ptr(math.NaN()) },
		"missing ratio analysis": func(r *models.StockResult) { r.Evaluation.Pullback = nil },
		"ineligible":             func(r *models.StockResult) { r.Evaluation.Eligible = false },
		"old version":            func(r *models.StockResult) { r.Evaluation.Version = "legacy" },
	} {
		t.Run(name, func(t *testing.T) {
			in := positionFixture(false)
			change(in.Result)
			if got := AssessPosition(in, testNow); got.Action != Reduce || !strings.Contains(got.Financials, "Indisponible") {
				t.Fatal(got)
			}
			in = positionFixture(true)
			change(in.Result)
			if got := AssessPosition(in, testNow); got.Action != ExitHold {
				t.Fatal(got)
			}
		})
	}
}

func TestPositionIgnoresPersonalAllocation(t *testing.T) {
	for _, recovery := range []bool{true, false} {
		p := positionFixture(recovery)
		want := AssessPosition(p, testNow)
		if recovery && want.Action != Reinforce {
			t.Fatal(want)
		}
		for _, pct := range []float64{0, 0.01, 5, 50, 100} {
			p.Result.Stock.WeightPct = pct
			p.Result.Stock.MaxWeightPct = 5
			if got := AssessPosition(p, testNow); got != want {
				t.Errorf("weight %v changed position: %+v", pct, got)
			}
		}
	}
}

func TestPositionAttributesNetLossToTheCompany(t *testing.T) {
	p := positionFixture(false)
	if got := AssessPosition(p, testNow); strings.Contains(got.Financials, "Perte nette") {
		t.Fatal(got)
	}
	p.Result.Evaluation.Pullback.NetLoss = true
	p.Result.FinancialQuality.ProfitMargin = ptr(-.25)
	got := AssessPosition(p, testNow)
	if got.Action != Reduce || strings.Count(got.Financials, "Perte nette de l’entreprise") != 1 {
		t.Fatal(got)
	}
}
