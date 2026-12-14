package marketdigest

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"stock-portfolio/internal/decisions"
	"stock-portfolio/internal/models"
)

func TestRotationWatchlistIndependentOfRankAndEarnings(t *testing.T) {
	o := RankingOptions{Limit: 3, Evaluations: map[string]models.Evaluation{}, EntryTimings: map[string]decisions.EntryTiming{},
		Rotation: decisions.Rotation{VIX: decisions.Volatility{Date: "2026-11-03", Close: 14, Change: -2}, State: decisions.DefensiveConfirmed, Leader: decisions.Defensive,
			Leaders: []decisions.SectorMove{{Ticker: "XLP", Relative5: 1.55, Relative20: 2}}, SOXX: &decisions.SectorMove{Ticker: "SOXX", Relative5: -4, Relative20: 3}}}
	add := func(ticker, action string, score, relative float64) {
		owned := ticker == "HELD"
		o.Stocks = append(o.Stocks, models.Stock{Ticker: ticker, InPortfolio: &owned})
		o.Evaluations[ticker] = models.Evaluation{Version: models.EvaluationVersion, Eligible: true, Signal: "BUY", Score: score, QuoteType: "EQUITY"}
		o.EntryTimings[ticker] = decisions.EntryTiming{Action: action, Exposure: decisions.Exposure{Profile: "Défensif", Sector: "A & B", SectorETF: "XLP", Relative20: relative, HasRelative: true}}
	}
	add("ETF", decisions.EntryBuy, 10, 1)
	e := o.Evaluations["ETF"]
	e.QuoteType = "ETF"
	o.Evaluations["ETF"] = e
	add("WEAK", decisions.EntryBuy, 10, -1)
	add("NO-DATA", "", 8.5, 1)
	add("CAL", decisions.EntryBuy, 9, 1)
	e = o.Evaluations["CAL"]
	e.Warnings = []string{"WAIT EARNINGS"}
	at := time.Date(2026, 11, 6, 0, 0, 0, 0, time.UTC)
	e.EarningsAt = &at
	o.Evaluations["CAL"] = e
	add("HELD", decisions.EntryBuy, 10, 1)
	o.Evaluations["HELD"] = e
	o.ExitTimings = map[string]decisions.ExitTiming{"HELD": {Action: decisions.Monitor}}
	add("WAIT", decisions.WaitPullback, 8, 1)
	add("BRK", decisions.WatchBreakout, 7, 1)
	add("READY", decisions.EntryBuy, 6, 1)
	o.Stocks = append(o.Stocks, o.Stocks[len(o.Stocks)-1])
	before := SnapshotSections(o, "test")
	picks := rotationPicks(o.watchlist())
	if len(picks) != 3 || picks[0].stock.Ticker != "READY" || picks[1].stock.Ticker != "CAL" || picks[2].stock.Ticker != "WAIT" {
		t.Fatalf("unexpected candidates: %+v", picks)
	}
	for _, tf := range []string{"daily", "weekly", "both"} {
		var report string
		if tf == "both" {
			report = GenerateMultiTimeframeReportWithChanges(nil, nil, nil, nil, 1.5, 3, nil, nil, o)
		} else {
			report = GenerateReportWithCategoryOrder(nil, nil, tf, 1.5, nil, o)
		}
		header, _, found := strings.Cut(report, "Priorités à examiner")
		if !found || strings.Count(report, `class="rotation"`) != 1 {
			t.Fatal("missing or duplicate rotation", tf)
		}
		for _, s := range []string{"Rotation défensive confirmée", "03/11/2026", "XLP", "+1.55 pts", "SOXX", "hors paniers", "READY", "A &amp; B", "WAIT EARNINGS · 06/11", "WAIT PULLBACK"} {
			if !strings.Contains(header, s) {
				t.Errorf("%s missing %s", tf, s)
			}
		}
		if strings.Count(header, ">BUY</span>") != 1 || strings.Contains(header, "WEAK") {
			t.Error("conflicting verdict or invalid pick")
		}
		// CAL appears in rotation and the ranking. HELD only appears in the review.
		if strings.Count(report, "HELD") != 1 || !strings.Contains(header, "<strong>HELD</strong>") {
			t.Errorf("%s: portfolio ticker duplicated or missing", tf)
		}
		const prefix = `<span class="earnings-warning"`
		_, after, found := strings.Cut(report, prefix)
		badge, _, closed := strings.Cut(after, "</span>")
		if !found || !closed || !strings.HasSuffix(badge, ">WAIT EARNINGS · 06/11") ||
			strings.Count(report, prefix+badge+"</span>") != 3 || strings.Count(report, "WAIT EARNINGS") != 3 {
			t.Errorf("%s: inconsistent earnings badges", tf)
		}
	}
	if !reflect.DeepEqual(before, SnapshotSections(o, "test")) {
		t.Error("changed ranking")
	}
	o.Rotation.State = decisions.Calm
	var sb strings.Builder
	writeRotation(&sb, o)
	if strings.Contains(sb.String(), "watchlist") {
		t.Fatal("forced picks")
	}
	sb.Reset()
	o.Rotation = decisions.Rotation{}
	writeRotation(&sb, o)
	if sb.String() != `<div class="rotation muted">Indisponible</div>` {
		t.Fatal(sb.String())
	}
}
