package marketdigest

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"stock-portfolio/internal/decisions"
	"stock-portfolio/internal/models"
	"stock-portfolio/internal/technicalalerts"
)

func TestDigestNavigationMatchesVisibleSections(t *testing.T) {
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
	for _, want := range []string{"11 décembre 2026", "Quotidien et hebdomadaire", ">HOLD<", "Fund ETF</small>", "@media", "EMA50 reprise"} {
		if !strings.Contains(h, want) {
			t.Errorf("missing %q", want)
		}
	}
	for _, id := range []string{"haut", "positions", "priorites", "replis", "technique"} {
		if !strings.Contains(h, `href="#`+id+`"`) {
			t.Errorf("missing link to %s", id)
		}
	}
	if strings.Contains(h, "#pos-") || strings.Contains(h, `class="summary"`) {
		t.Error("unexpected position summary or action links")
	}
	o.Stocks = o.Stocks[:2]
	onlyHeld := GenerateReportWithCategoryOrder(nil, nil, "daily", 1.5, nil, o)
	for _, id := range []string{"priorites", "replis", "technique"} {
		if strings.Contains(onlyHeld, `href="#`+id+`"`) {
			t.Errorf("redundant link to %s", id)
		}
	}
	links := regexp.MustCompile(`href="#([^"]+)"`)
	for _, report := range []string{h, onlyHeld, GenerateReport(nil, technical, "weekly", 3)} {
		for _, link := range links.FindAllStringSubmatch(report, -1) {
			if strings.Count(report, `id="`+link[1]+`"`) != 1 {
				t.Errorf("missing or ambiguous link target %s", link[1])
			}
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
