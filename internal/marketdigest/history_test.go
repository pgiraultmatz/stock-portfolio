package marketdigest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"stock-portfolio/internal/models"
)

func TestNovemberPullbackEntriesAndRankChanges(t *testing.T) {
	oldOrder := strings.Fields("INTC RDDT TTMI VIAV VICR MRVL LITE CIEN CRDO SNDK VPG NOW DELL LRCX BW")
	newOrder := strings.Fields("INTC RDDT MRVL VICR TTMI VIAV SNDK CIEN CRDO NOW DELL LRCX VPG AMAT AMD")
	wantMovement := []int{0, 0, 3, 1, -2, -2, 3, 0, 0, 2, 2, 2, -2, 0, 0}
	f := 1.0
	o := RankingOptions{Limit: 10, Evaluations: map[string]models.Evaluation{}}
	setOrder := func(order []string) {
		o.Stocks = nil
		for i, ticker := range order {
			o.Stocks = append(o.Stocks, models.Stock{Ticker: ticker, Name: ticker})
			o.Evaluations[ticker] = models.Evaluation{
				Version: models.EvaluationVersion, Eligible: true, QuoteType: "EQUITY", Signal: "HOLD", Fundamental: &f,
				Pullback: &models.PullbackEvaluation{Eligible: true, Drawdown20: float64(50 - i)},
			}
		}
	}
	setOrder(oldOrder)
	path := filepath.Join(t.TempDir(), "history.json")
	if err := SnapshotSections(o, "scope").Save(path); err != nil {
		t.Fatal(err)
	}
	var err error
	o.Previous, err = LoadHistory(path, "scope")
	if err != nil || o.Previous == nil {
		t.Fatalf("load existing version 1 baseline: %v", err)
	}
	setOrder(newOrder)
	content := renderHistory(o)
	if strings.Count(content, `class="new-entry"`) != 2 || strings.Count(content, `class="rank-change"`) != 9 {
		t.Fatalf("expected 2 new entries and 9 rank changes: %s", content)
	}
	for i, ticker := range newOrder {
		t.Run(ticker, func(t *testing.T) {
			start := strings.Index(content, ticker+" —")
			if start < 0 {
				t.Fatal("missing ticker")
			}
			entryStart := strings.LastIndex(content[:start], "<li")
			entry := content[entryStart : start+strings.Index(content[start:], "</li>")]
			if got := strings.Contains(entry, `class="new-entry"`); got != (ticker == "AMAT" || ticker == "AMD") {
				t.Fatalf("incorrect new-entry highlight: %s", entry)
			}
			movement := wantMovement[i]
			if movement == 0 {
				if strings.Contains(entry, `class="rank-change"`) {
					t.Fatal("unchanged or new entry must not have a rank arrow")
				}
				return
			}
			arrow, places := "▲", movement
			if places < 0 {
				arrow, places = "▼", -places
			}
			if !strings.Contains(entry, fmt.Sprintf(">%s %d</span>", arrow, places)) ||
				!strings.Contains(entry, fmt.Sprintf(`title="Rang %d → %d"`, i+1+movement, i+1)) {
				t.Fatalf("incorrect rank arrow: %s", entry)
			}
		})
	}
	if strings.Contains(content, "NOUVEAU") || !strings.Contains(content, `<li class="watch"><div class="new-entry">`) {
		t.Fatal("highlights must remain compact and without a new-entry label")
	}
}

func TestRankComparisonWithoutBaselineAndAcrossSections(t *testing.T) {
	for _, section := range []string{sectionBuys, sectionSells, sectionPullbacks, sectionReversals} {
		t.Run(section, func(t *testing.T) {
			for _, previous := range []*SectionHistory{nil, {Version: historyVersion + 1}, {Version: historyVersion, Sections: map[string][]string{}}} {
				picks := markNewPicks([]evaluationPick{{stock: models.Stock{Ticker: "B"}}}, previous, section)
				if picks[0].isNew || picks[0].previousRank != 0 {
					t.Fatal("missing or incompatible baseline must not show changes")
				}
			}
			previous := &SectionHistory{Version: historyVersion, Sections: map[string][]string{section: {"A", "B"}}}
			picks := markNewPicks([]evaluationPick{{stock: models.Stock{Ticker: "B"}}, {stock: models.Stock{Ticker: "C"}}}, previous, section)
			if picks[0].isNew || picks[0].previousRank != 2 || !picks[1].isNew || picks[1].previousRank != 0 {
				t.Fatal("ranks must refer to the same section only")
			}
		})
	}
}

func historyFixture() RankingOptions {
	f := 3.0
	o := RankingOptions{Limit: 3, Evaluations: map[string]models.Evaluation{}}
	for _, item := range []struct{ ticker, signal string }{
		{"KEEP", "BUY"}, {"MOVE", "SELL"}, {"DIP", "HOLD"}, {"REBOUND", "HOLD"},
	} {
		o.Stocks = append(o.Stocks, models.Stock{Ticker: item.ticker, Name: item.ticker})
		o.Evaluations[item.ticker] = models.Evaluation{Version: models.EvaluationVersion, Eligible: true, QuoteType: "EQUITY", Signal: item.signal, Fundamental: &f}
	}
	e := o.Evaluations["DIP"]
	e.Pullback = &models.PullbackEvaluation{Eligible: true, Drawdown20: 20}
	o.Evaluations["DIP"] = e
	e = o.Evaluations["REBOUND"]
	e.Daily, e.Weekly = 2, -3
	o.Evaluations["REBOUND"] = e
	return o
}

func renderHistory(o RankingOptions) string {
	var sb strings.Builder
	writeEvaluationTopSection(&sb, o)
	return sb.String()
}

func TestHistoryFirstRunUnchangedAndSectionMove(t *testing.T) {
	o := historyFixture()
	if strings.Contains(renderHistory(o), `class="new-entry"`) {
		t.Fatal("first run should only establish a baseline")
	}
	o.Previous = SnapshotSections(o, "scope")
	e := o.Evaluations["KEEP"]
	e.Signal, e.Score, e.Price = "STRONG BUY", 9, 123
	o.Evaluations["KEEP"] = e
	if strings.Contains(renderHistory(o), `class="new-entry"`) {
		t.Fatal("price/score/badge change marked as a new section entry")
	}
	e = o.Evaluations["MOVE"]
	e.Signal = "BUY"
	o.Evaluations["MOVE"] = e
	content := renderHistory(o)
	if strings.Count(content, `class="new-entry"`) != 1 || !strings.Contains(content, `<li class="bullish"><div class="new-entry">`) {
		t.Fatal("moving from sells to buys must highlight only its new section")
	}
	// A ticker present in one section can be new in another simultaneously.
	e = o.Evaluations["DIP"]
	e.Signal = "SELL"
	o.Evaluations["DIP"] = e
	content = renderHistory(o)
	if strings.Count(content, `class="new-entry"`) != 2 || !strings.Contains(content, `<li class="bearish"><div class="new-entry">`) {
		t.Fatal("section membership was conflated across buy/sell/pullback lists")
	}
}

func TestHistoryEmptySectionsReentryAndRankingCutoff(t *testing.T) {
	o := historyFixture()
	baseline := SnapshotSections(o, "scope")
	// A successful report with empty sections must clear the previous membership.
	empty := RankingOptions{Evaluations: map[string]models.Evaluation{}}
	o.Previous = SnapshotSections(empty, "scope")
	content := renderHistory(o)
	if strings.Count(content, `class="new-entry"`) != 4 || strings.Count(content, `<li class="watch"><div class="new-entry">`) != 2 {
		t.Fatal("reappearing entries or amber section highlights missing")
	}
	if !baseline.isNew(sectionBuys, "NEW") || baseline.isNew(sectionBuys, "KEEP") {
		t.Fatal("incorrect membership comparison")
	}
	for _, ticker := range []string{"A", "B", "C", "Z"} {
		o.Stocks = append(o.Stocks, models.Stock{Ticker: ticker})
		o.Evaluations[ticker] = models.Evaluation{Version: models.EvaluationVersion, Eligible: true, Signal: "BUY", Score: 6}
	}
	o.Previous = SnapshotSections(o, "scope")
	if !o.Previous.isNew(sectionBuys, "Z") {
		t.Fatal("off-screen candidate incorrectly recorded as displayed")
	}
	e := o.Evaluations["Z"]
	e.Score = 6.5
	o.Evaluations["Z"] = e
	if strings.Count(renderHistory(o), `class="new-entry"`) != 1 {
		t.Fatal("candidate newly entering the limited ranking not highlighted")
	}
}

func TestHistorySaveLoadAndInvalidBaselines(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "digest.json")
	scope := HistoryScope("both", 1.5, 3, 10)
	if h, err := LoadHistory(path, scope); h != nil || err != nil {
		t.Fatalf("missing cache: %v %v", h, err)
	}
	h := SnapshotSections(historyFixture(), scope)
	if err := h.Save(path); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadHistory(path, scope)
	if err != nil || loaded == nil || loaded.isNew(sectionPullbacks, "DIP") || !loaded.isNew(sectionPullbacks, "OTHER") {
		t.Fatalf("round trip: %v %v", loaded, err)
	}
	for _, otherScope := range []string{HistoryScope("daily", 1.5, 3, 10), HistoryScope("both", 2, 3, 10), HistoryScope("both", 1.5, 3, 5)} {
		if loaded, err := LoadHistory(path, otherScope); err != nil || loaded != nil {
			t.Fatalf("incompatible configuration reused: %v %v", loaded, err)
		}
	}
	h.Version++
	if err := h.Save(path); err != nil {
		t.Fatal(err)
	}
	if loaded, err := LoadHistory(path, scope); err != nil || loaded != nil {
		t.Fatalf("incompatible version reused: %v %v", loaded, err)
	}
	for _, bad := range []string{`{`, `{"version":1,"scope":"` + scope + `","sections":{}}`} {
		if err := os.WriteFile(path, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		if loaded, err := LoadHistory(path, scope); err == nil || loaded != nil {
			t.Fatalf("corrupt history reused: %v %v", loaded, err)
		}
	}
}

func TestHeatingUpUniverseAndHistory(t *testing.T) {
	watch := false
	o := RankingOptions{Evaluations: map[string]models.Evaluation{}, Changes: map[string]ChangeSummary{}}
	for _, row := range []struct {
		ticker string
		weekly float64
	}{{"WULF", 27.37}, {"QBTS", 30.56}, {"BE", 45.3}, {"RGTI", 30.70}, {"BE", 45.3}, {"LIMIT", 30}, {"ALSO", 30}, {"BELOW", 29.99}} {
		stock := models.Stock{Ticker: row.ticker, Name: "Watch <test>", InPortfolio: &watch}
		if stock.Ticker == "BE" {
			stock.InPortfolio = nil // Portfolio default
		}
		o.Stocks = append(o.Stocks, stock)
		o.Changes[row.ticker] = ChangeSummary{HasWeeklyChange: true, WeeklyChange: row.weekly, HasDailyChange: true, DailyChange: -1}
	}
	o.Stocks = append(o.Stocks, models.Stock{Ticker: "NO_WEEK"})
	o.Changes["NO_WEEK"] = ChangeSummary{WeeklyChange: 90}
	render := func() string {
		return GenerateMultiTimeframeReportWithChanges(nil, nil, nil, nil, 1.5, 3, nil, o.Changes, o)
	}
	result := render()
	head, section, found := strings.Cut(result, "<h2>Fortes hausses</h2>")
	section, _, ends := strings.Cut(section, `<h2 id="replis">Opportunités en repli</h2>`)
	if !found || !ends || !strings.Contains(head, "Priorités à examiner") {
		t.Fatal("missing or misplaced heating-up section")
	}
	next := section
	for _, ticker := range strings.Fields("BE RGTI QBTS ALSO LIMIT") {
		_, nextAfter, ok := strings.Cut(next, "<strong>"+ticker+" · Semaine ")
		if !ok {
			t.Fatalf("missing or out of order: %s", ticker)
		}
		next = nextAfter
	}
	if strings.Count(section, "<li>") != 5 || strings.Contains(section, "Prise partielle") || strings.Contains(section, "Nouveau") || !strings.Contains(section, "Watch &lt;test&gt;") || !strings.Contains(section, "-1.00%") {
		t.Fatal(section)
	}
	o.Previous = SnapshotSections(o, "test")
	if strings.Contains(render(), "Nouveau") {
		t.Fatal("persistent entry marked new")
	}
	for ticker := range o.Changes {
		delete(o.Changes, ticker)
	}
	if strings.Contains(render(), "Fortes hausses") {
		t.Fatal("empty section rendered")
	}
	o.Previous = SnapshotSections(o, "test")
	o.Changes["BE"] = ChangeSummary{HasWeeklyChange: true, WeeklyChange: 31}
	if strings.Count(render(), "Nouveau") != 1 {
		t.Fatal("returning entry not marked new")
	}
	delete(o.Previous.Sections, sectionHeatingUp)
	if strings.Contains(render(), "Nouveau") {
		t.Fatal("legacy baseline should not mark entries new")
	}
}
