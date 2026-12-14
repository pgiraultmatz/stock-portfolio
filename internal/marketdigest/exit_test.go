package marketdigest

import (
	"reflect"
	"strings"
	"testing"

	"stock-portfolio/internal/decisions"
	"stock-portfolio/internal/divergencealerts"
	"stock-portfolio/internal/models"
	"stock-portfolio/internal/technicalalerts"
)

func TestHeldTickersOnlyAppearInPositionReview(t *testing.T) {
	watch, held := false, true
	fundamental := 2.0
	o := RankingOptions{
		Limit: 3,
		Stocks: []models.Stock{
			{Ticker: "APLD", InPortfolio: &watch}, {Ticker: "APLD", InPortfolio: &held},
			{Ticker: "COHR"}, {Ticker: "RECOVERY"}, {Ticker: "UNAVAILABLE"},
			{Ticker: "W1", InPortfolio: &watch}, {Ticker: "W2", InPortfolio: &watch}, {Ticker: "W3", InPortfolio: &watch},
		},
		Evaluations: map[string]models.Evaluation{},
		ExitTimings: map[string]decisions.ExitTiming{
			"APLD": {Action: decisions.Exit}, "COHR": {Action: decisions.ExitHold}, "RECOVERY": {Action: decisions.Monitor},
		},
		Changes: map[string]ChangeSummary{"APLD": {WeeklyChange: 40, HasWeeklyChange: true}},
	}
	for _, s := range o.Stocks {
		e := models.Evaluation{Version: models.EvaluationVersion, Eligible: true, QuoteType: "EQUITY", Signal: "SELL", Score: -6}
		switch s.Ticker {
		case "APLD":
			e.Score, e.Fundamental = -9, &fundamental
			e.Pullback = &models.PullbackEvaluation{Eligible: true, Drawdown20: 20}
		case "COHR":
			e.Signal, e.Score = "BUY", 6
		case "RECOVERY":
			e.Signal, e.Daily, e.Weekly = "HOLD", 2, -2
		case "UNAVAILABLE":
			e.Eligible = false
		}
		o.Evaluations[s.Ticker] = e
	}
	own := models.Stock{Ticker: "APLD", Category: "Owned only"}
	other := models.Stock{Ticker: "W1", Category: "Other alerts"}
	divs := []divergencealerts.Alert{{Stock: own}, {Stock: other}}
	tech := []technicalalerts.Alert{{Stock: own}, {Stock: other}}
	for _, tf := range []string{"daily", "weekly", "both"} {
		t.Run(tf, func(t *testing.T) {
			var h string
			if tf == "both" {
				h = GenerateMultiTimeframeReportWithChanges(divs, tech, divs, tech, 1.5, 3, nil, nil, o)
			} else {
				h = GenerateReportWithCategoryOrder(divs, tech, tf, 1.5, nil, o)
			}
			review, rest, found := strings.Cut(h, "</section>")
			if !found || !strings.Contains(review, "Suivi des positions") || !strings.Contains(review, "· 4") {
				t.Fatal("missing holdings")
			}
			for _, ticker := range []string{"COHR", "APLD", "RECOVERY", "UNAVAILABLE"} {
				if strings.Count(review, "<strong>"+ticker+"</strong>") != 1 || strings.Contains(rest, ticker) {
					t.Errorf("%s missing or repeated", ticker)
				}
			}
			if strings.Contains(rest, "Owned only") || strings.Contains(rest, "Fortes hausses") || strings.Contains(rest, "Retournements à surveiller") ||
				!strings.Contains(rest, "Other alerts") || !strings.Contains(rest, "W3 — SELL") || !strings.Contains(h, "1 catégorie · 1 titre") {
				t.Fatal("incorrect watchlist, alert counts or ranking cutoff")
			}
		})
	}
	history := SnapshotSections(o, "scope")
	for name, list := range history.Sections {
		if name == sectionSells {
			if !reflect.DeepEqual(list, []string{"W1", "W2", "W3"}) {
				t.Fatalf("unexpected watchlist ranking %v", list)
			}
		} else if len(list) > 0 {
			t.Errorf("position leaked into %s history: %v", name, list)
		}
	}
	if divs[0].Stock != own || tech[0].Stock != own || o.Stocks[0].Ticker != "APLD" {
		t.Fatal("filter modified the original input")
	}
}

func TestPositionReviewAllModes(t *testing.T) {
	watch := false
	o := RankingOptions{Limit: 3, Stocks: []models.Stock{{Ticker: "OWN"}, {Ticker: "BAD"}, {Ticker: "WAIT"}, {Ticker: "QUIET"}, {Ticker: "WATCH", InPortfolio: &watch}, {Ticker: "A&B", WeightPct: 12.5, MaxWeightPct: 10}, {Ticker: "OWN"}}, Evaluations: map[string]models.Evaluation{}, EntryTimings: map[string]decisions.EntryTiming{"OWN": {Action: decisions.WaitPullback}}}
	for _, s := range o.Stocks {
		e := models.Evaluation{Version: models.EvaluationVersion, Eligible: true, Signal: "HOLD"}
		switch s.Ticker {
		case "OWN":
			e.Signal = "BUY"
			e.Score = 6.5
		case "WATCH":
			e.Signal = "SELL"
			e.Score = -6
		case "BAD":
			e.Eligible = false
		}
		o.Evaluations[s.Ticker] = e
	}
	o.ExitTimings = map[string]decisions.ExitTiming{
		"OWN":  {Action: decisions.Monitor, Reason: "price <unsafe>", Price: 117.58, EMA20: 106.95, EMA50: 105.72, Support: 90},
		"WAIT": {Action: decisions.Exit, Price: 50, EMA20: 65, EMA50: 72, Support: 56},
		"BAD":  {}, "QUIET": {Action: decisions.ExitHold}, "A&B": {Action: decisions.ExitHold, Price: 10, EMA20: 9, EMA50: 8, Support: 7},
		"WATCH": {Action: decisions.Reduce},
	}
	before := SnapshotSections(o, "scope")
	for _, tf := range []string{"daily", "weekly", "both"} {
		t.Run(tf, func(t *testing.T) {
			var h string
			if tf == "both" {
				h = GenerateMultiTimeframeReportWithChanges(nil, nil, nil, nil, 1.5, 3, nil, nil, o)
			} else {
				h = GenerateReportWithCategoryOrder(nil, nil, tf, 1.5, nil, o)
			}
			_, part, ok := strings.Cut(h, `<section class="position-review">`)
			review, rest, end := strings.Cut(part, "</section>")
			if !ok || !end || strings.Contains(review, "Poids") || strings.Contains(review, "Plafond") || strings.Contains(review, "WATCH") || strings.Contains(review, "<unsafe>") || strings.Index(review, "<strong>OWN</strong>") >= strings.Index(review, "<strong>WAIT</strong>") {
				t.Fatal("invalid ordering or membership", review)
			}
			for _, want := range []string{"Suivi des positions", "· 5", "Indisponible", ">MONITOR<", "A&amp;B", "QUIET", "price &lt;unsafe&gt;", "EMA50 105.72", "Support 20 j 90.00", ">EXIT<"} {
				if strings.Count(review, want) != 1 {
					t.Errorf("missing or duplicate %s", want)
				}
			}
			if strings.Contains(review, "Cours ") || strings.Contains(review, "117.58") || strings.Contains(review, "REINFORCE ·") {
				t.Fatal("unexpected price or count in positions")
			}
			if !strings.Contains(review, "WAIT PULLBACK") || strings.Contains(rest, "WAIT PULLBACK") || strings.Contains(rest, "MONITOR") ||
				strings.Contains(rest, ">REDUCE<") || !strings.Contains(rest, "Watchlist hors portefeuille") || !strings.Contains(rest, "WATCH — SELL") {
				t.Fatal("incorrect watchlist or position badges")
			}
			if !reflect.DeepEqual(before, SnapshotSections(o, "scope")) {
				t.Fatal("rank change")
			}
		})
	}
}

func TestPositionOrderAndCompactRows(t *testing.T) {
	o := RankingOptions{
		Evaluations: map[string]models.Evaluation{},
		EntryTimings: map[string]decisions.EntryTiming{
			"COHR": {Action: decisions.WatchBreakout, Level: 276.75},
		},
		ExitTimings: map[string]decisions.ExitTiming{},
	}
	for _, row := range []struct {
		ticker, decision, signal string
		score                    float64
	}{
		{"APLD", decisions.Exit, "SELL", -7.2},
		{"MU", decisions.Monitor, "BUY", 6},
		{"DELL", decisions.ExitHold, "ACCUMULATE", 1},
		{"COHR", decisions.ExitHold, "BUY", 4.7},
		{"ADD", decisions.Reinforce, "BUY", 4},
		{"LIGHTEN", decisions.Trim, "TRIM", -2},
		{"BBB", decisions.Reduce, "SELL", -5},
		{"AAA", decisions.Reduce, "SELL", -5},
		{"MISSING", decisions.Reduce, "", 0},
	} {
		o.Stocks = append(o.Stocks, models.Stock{Ticker: row.ticker})
		o.Evaluations[row.ticker] = models.Evaluation{Version: models.EvaluationVersion, Eligible: row.signal != "", Signal: row.signal, Score: row.score}
		o.ExitTimings[row.ticker] = decisions.ExitTiming{Action: row.decision}
	}
	o.ExitTimings["APLD"] = decisions.ExitTiming{Action: decisions.Exit, Price: 10.66, Support: 10.78, Headline: "Fondamentaux fragiles"}
	var full strings.Builder
	writePositions(&full, o)
	report := full.String()
	for action := range exitStyles {
		if strings.Contains(report, action+" · ") {
			t.Errorf("unexpected count for %s", action)
		}
	}
	for _, ticker := range []string{"ADD", "COHR", "DELL", "MU", "LIGHTEN", "AAA", "BBB", "MISSING", "APLD"} {
		_, rest, ok := strings.Cut(report, ">"+ticker+"<")
		if !ok {
			t.Fatalf("missing or misplaced %s", ticker)
		}
		row, remaining, _ := strings.Cut(rest, "</tr>")
		report = remaining
		visible, _, _ := strings.Cut(row, "</summary>")
		if strings.Contains(visible, "10.66") || strings.Contains(visible, "276.75") || strings.Contains(visible, "<br") {
			t.Errorf("unexpected detail in %s row", ticker)
		}
		switch ticker {
		case "COHR":
			if !strings.Contains(visible, "+4.7/10") || !strings.Contains(visible, "WATCH BREAKOUT") || !strings.Contains(visible, ">HOLD<") {
				t.Error("incomplete COHR row")
			}
		case "APLD":
			for _, want := range []string{"-7.2/10", "Pas d’achat", ">EXIT<", "Fondamentaux fragiles · Support rompu à 10.78"} {
				if !strings.Contains(visible, want) {
					t.Errorf("missing %s in APLD row", want)
				}
			}
		}
	}
}

func TestPositionIndicatorsStayInDetails(t *testing.T) {
	o := RankingOptions{
		Stocks:      []models.Stock{{Ticker: "ORCL"}},
		Evaluations: map[string]models.Evaluation{},
		ExitTimings: map[string]decisions.ExitTiming{
			"ORCL": {Action: decisions.Reduce, TechnicalAction: decisions.Exit, Headline: "Deux clôtures sous l’EMA50", Reason: "Deux clôtures sous l’EMA50 · RSI 37 · MACD sous son signal", Rationale: "Tendance dégradée, sans confirmation suffisante pour une sortie.", Financials: "Fondamentaux +2.2/4 · Qualité opérationnelle +0.7/2", Price: 97.18, EMA20: 106.37, EMA50: 118.23, Support: 92.27},
		},
	}
	full := GenerateMultiTimeframeReportWithChanges(nil, nil, nil, nil, 1.5, 3, nil, nil, o)
	_, row, _ := strings.Cut(full, "<strong>ORCL</strong>")
	row, _, _ = strings.Cut(row, "</tr>")
	_, details, ok := strings.Cut(row, "<details><summary>")
	summary, evidence, closed := strings.Cut(details, "</summary>")
	if !ok || !closed || !strings.Contains(summary, ">REDUCE<") || !strings.Contains(summary, "Support 92.27") {
		t.Fatal("missing compact position summary")
	}
	for _, s := range []string{"RSI 37", "MACD", "Tendance dégradée", "Qualité opérationnelle", "EMA20 106.37"} {
		if strings.Contains(summary, s) || !strings.Contains(evidence, s) {
			t.Errorf("misplaced or lost evidence %q", s)
		}
	}
}

func TestWeightIsNeverInferred(t *testing.T) {
	watch := false
	for _, s := range []models.Stock{{WeightPct: 9}, {MaxWeightPct: 1}, {WeightPct: 12, MaxWeightPct: 12}, {WeightPct: 20, MaxWeightPct: 5, InPortfolio: &watch}, {WeightPct: 101, MaxWeightPct: 10}} {
		if s.AboveWeightLimit() {
			t.Fatalf("unexpected concentration flag %+v", s)
		}
	}
}

func TestPositionReviewKeepsChangedHoldsVisible(t *testing.T) {
	o := RankingOptions{
		Stocks: []models.Stock{{Ticker: "A"}, {Ticker: "B"}, {Ticker: "C"}, {Ticker: "B"}},
		Evaluations: map[string]models.Evaluation{
			"A": {Version: models.EvaluationVersion, QuoteType: "EQUITY", Eligible: true, Score: 1, Signal: "ACCUMULATE"},
			"B": {Version: models.EvaluationVersion, QuoteType: "EQUITY", Eligible: true, Score: 7, Signal: "BUY"},
		},
		ExitTimings: map[string]decisions.ExitTiming{
			"A": {Action: decisions.ExitHold, TechnicalAction: decisions.Reduce, Price: 300.8, EMA20: 343.11, EMA50: 386.24, Support: 265, Reason: "Sous les moyennes", Financials: "Qualité <test>", Rationale: "Support & marges"},
			"B": {Action: decisions.Reinforce, TechnicalAction: decisions.ExitHold, Price: 40, EMA20: 39, EMA50: 37, Support: 32, Reason: "Reprise"},
			"C": {Action: decisions.ExitHold},
		},
	}
	for _, tf := range []string{"daily", "weekly", "both"} {
		t.Run(tf, func(t *testing.T) {
			var h string
			if tf == "both" {
				h = GenerateMultiTimeframeReportWithChanges(nil, nil, nil, nil, 1.5, 3, nil, nil, o)
			} else {
				h = GenerateReportWithCategoryOrder(nil, nil, tf, 1.5, nil, o)
			}
			review, rest, found := strings.Cut(h, "</section>")
			if !found {
				t.Fatal("missing position review")
			}
			for _, v := range []string{">Attendre</span>", "+1.0/10", "Qualité &lt;test&gt;", "Support &amp; marges", "clôture sous 265.00", ">REINFORCE<", "<strong>C</strong>", "<strong>A</strong>"} {
				if strings.Count(review, v) != 1 {
					t.Errorf("expected one occurrence of %q", v)
				}
			}
			if strings.Contains(h, "<test>") || strings.Contains(rest, ">REINFORCE<") || strings.Contains(rest, "Support &amp; marges") || strings.Contains(rest, "Priorités à examiner") {
				t.Fatal("unsafe content or redundant ranking with an empty watchlist")
			}
		})
	}
}

func TestHoldingReviewIgnoresWeightsAndSeparatesEntryFromPosition(t *testing.T) {
	o := RankingOptions{
		Stocks: []models.Stock{{Ticker: "A"}, {Ticker: "B"}, {Ticker: "C"}},
		Evaluations: map[string]models.Evaluation{
			"A": {Version: models.EvaluationVersion, Eligible: true, Signal: "BUY", Warnings: []string{"WAIT EARNINGS"}},
			"B": {Version: models.EvaluationVersion, Eligible: true, Signal: "BUY"},
			"C": {Version: models.EvaluationVersion, Eligible: true, Signal: "TRIM"},
		},
		EntryTimings: map[string]decisions.EntryTiming{
			"A": {Action: decisions.EntryBuy, Reason: "hidden by earnings"},
			"B": {Action: decisions.WatchBreakout, Level: 276.75, MinRelativeVolume: 1.5},
		},
		ExitTimings: map[string]decisions.ExitTiming{
			"A": {Action: decisions.Monitor}, "B": {Action: decisions.ExitHold}, "C": {Action: decisions.Trim},
		},
	}
	render := func() string { var b strings.Builder; writePositions(&b, o); return b.String() }
	h := render()
	for _, want := range []string{"WAIT EARNINGS", ">MONITOR<", "WATCH BREAKOUT", "276.75", ">HOLD<", ">Pas d’achat</span>", ">TRIM<"} {
		if !strings.Contains(h, want) {
			t.Errorf("missing %s", want)
		}
	}
	for _, forbidden := range []string{"hidden by earnings", "prix de revient", "Poids", "Plafond", "en gain", "Perte nette", "PROTECT GAINS", "TAKE PARTIAL PROFITS"} {
		if strings.Contains(h, forbidden) {
			t.Errorf("unexpected %s", forbidden)
		}
	}
	for i := range o.Stocks {
		o.Stocks[i].WeightPct = 100
		o.Stocks[i].MaxWeightPct = 1
		if render() != h {
			t.Fatal("personal allocation changed the review")
		}
	}
}
