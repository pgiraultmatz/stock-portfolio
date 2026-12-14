package marketdigest

import (
	"reflect"
	"strings"
	"testing"

	"stock-portfolio/internal/decisions"
	"stock-portfolio/internal/models"
)

func TestEntryTimingDoesNotReorderOrChangeSwingEvaluations(t *testing.T) {
	o := RankingOptions{Evaluations: map[string]models.Evaluation{}, Limit: 10}
	o.Rotation = decisions.Rotation{State: decisions.ReboundWatch, VIX: decisions.Volatility{Date: "2026-11-20", Close: 27, Change: -8}}
	add := func(symbol, signal string, score float64, warnings ...string) {
		o.Stocks = append(o.Stocks, models.Stock{Ticker: symbol})
		o.Evaluations[symbol] = models.Evaluation{Version: models.EvaluationVersion, Eligible: true, Signal: signal, Score: score, Price: 105.25, Warnings: warnings}
	}
	add("EXT", "STRONG BUY", 9)
	add("BRK", "BUY", 8)
	add("CAL", "BUY", 7, "WAIT EARNINGS")
	add("GO", "BUY", 6)
	add("MISS", "BUY", 5)
	add("ACC", "ACCUMULATE", 2)
	add("EXIT", "SELL", -6)
	before := SnapshotSections(o, "test")
	pullback := decisions.EntryTiming{Action: decisions.WaitPullback, Reason: "Test <unsafe>", Level: 100, LevelName: "EMA20", ZoneLow: 99, ZoneHigh: 101}
	o.EntryTimings = map[string]decisions.EntryTiming{
		"EXT": pullback,
		"BRK": {Action: decisions.WatchBreakout, Level: 106, Reason: "Résistance proche", MinRelativeVolume: 1.5},
		"GO":  {Action: decisions.EntryBuy, Level: 104.5, LevelName: "EMA20", Reason: "Proche du support", Exposure: decisions.Exposure{Sector: "A & B", Profile: "Offensif", Beta: 1.34, HasBeta: true}},
		"CAL": pullback, "ACC": pullback, "EXIT": pullback,
	}
	for _, tf := range []string{"daily", "weekly", "both"} {
		t.Run(tf, func(t *testing.T) {
			var content string
			if tf == "both" {
				content = GenerateMultiTimeframeReportWithChanges(nil, nil, nil, nil, 1.5, 3, nil, nil, o)
			} else {
				content = GenerateReportWithCategoryOrder(nil, nil, tf, 1.5, nil, o)
			}
			for _, s := range []string{
				"VIX 27.00</b> · Volatilité élevée en baisse", "-8.00 points sur 5 séances", "A &amp; B · Offensif · β 1.34",
				"EXT</strong>", "WAIT PULLBACK", "Repli 99.00–101.00 · EMA20 100.00", "Test &lt;unsafe&gt;",
				"WATCH BREAKOUT", "Clôture &gt; 106.00 · Volume ≥ 1.5× la moyenne sur 20 séances",
				"WAIT EARNINGS", ">BUY</span> Proche du support", "Cours 105.25 · EMA20 104.50",
				"Indisponible", "ACC — ACCUMULATE", "EXIT — SELL",
			} {
				if count := strings.Count(content, s); count != 1 {
					t.Errorf("expected %q once, got %d", s, count)
				}
			}
			if strings.Count(content, `class="entry-timing"`) != 4 || strings.Contains(content, "<unsafe>") || strings.Contains(content, " — BUY") || strings.Contains(content, " — STRONG BUY") {
				t.Error("unexpected duplicate, non-buy or unescaped timing")
			}
			if !reflect.DeepEqual(before, SnapshotSections(o, "test")) {
				t.Error("ranking or membership changed")
			}
		})
	}
}
