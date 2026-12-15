package marketdigest

import (
	"strings"
	"testing"
	"time"

	"stock-portfolio/internal/decisions"
	"stock-portfolio/internal/models"
	"stock-portfolio/internal/technicalalerts"
)

func TestDigestUsesFullWidthEmailLayout(t *testing.T) {
	watch := false
	stock := models.Stock{Ticker: "WATCH", InPortfolio: &watch, Name: "Fund ETF", Category: "ETFs"}
	o := RankingOptions{
		Now:         time.Date(2026, time.December, 11, 19, 0, 0, 0, time.UTC),
		Stocks:      []models.Stock{{Ticker: "FIRST"}, {Ticker: "NEXT"}, stock},
		Evaluations: map[string]models.Evaluation{"WATCH": {Version: models.EvaluationVersion, Eligible: true, QuoteType: "ETF", Signal: "SELL"}},
		ExitTimings: map[string]decisions.ExitTiming{"FIRST": {Action: decisions.ExitHold}, "NEXT": {Action: decisions.ExitHold}},
	}
	technical := []technicalalerts.Alert{{Stock: stock, Label: "EMA50 reclaim"}}
	h := GenerateMultiTimeframeReportWithChanges(nil, technical, nil, nil, 1.5, 3, nil, nil, o)
	for _, want := range []string{"Market Signal Digest - 11/12/2026</h1>", "1 catégorie · 1 titre", "Jour · 0 divergence", "Semaine · 0 divergence", ">HOLD<", "Fund ETF</small>", "@media", "EMA50 reprise"} {
		if !strings.Contains(h, want) {
			t.Errorf("missing %q", want)
		}
	}
	for _, want := range []string{`class="holdings" width="100%"`, `class="rankings" width="100%"`, `class="picks-buy" width="50%"`, `class="picks-sell" width="50%"`, `align="right" class="score"`} {
		if !strings.Contains(h, want) {
			t.Errorf("missing email layout attribute %s", want)
		}
	}
	for _, unwanted := range []string{`class="mast"`, `class="jump"`, `class="summary"`, `<details`, "max-width:1020px", "position:sticky", ":nth-child", ":first-child", "float:right"} {
		if strings.Contains(h, unwanted) {
			t.Errorf("unexpected layout dependency %s", unwanted)
		}
	}
	o.Stocks = o.Stocks[:2]
	onlyHeld := GenerateReportWithCategoryOrder(nil, nil, "daily", 1.5, nil, o)
	for _, id := range []string{"priorites", "replis", "technique"} {
		if strings.Contains(onlyHeld, `id="`+id+`"`) {
			t.Errorf("redundant section %s", id)
		}
	}
}

func TestTechnicalTablesEscapeContent(t *testing.T) {
	stock := models.Stock{Ticker: "A&B", Name: "<test>", Category: "<group>"}
	alerts := []technicalalerts.Alert{{Stock: stock, Label: "<value>", Bias: `bad" value="test`}}
	for _, report := range []string{GenerateReport(nil, alerts, "daily", 1.5), GenerateMultiTimeframeReport(nil, alerts, nil, nil, 1.5, 3, nil)} {
		for _, want := range []string{"A&amp;B", "&lt;test&gt;", "&lt;group&gt;", "&lt;value&gt;", "bad&#34;"} {
			if !strings.Contains(report, want) {
				t.Errorf("missing escaped content %q", want)
			}
		}
	}
}
