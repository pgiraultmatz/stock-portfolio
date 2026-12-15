package marketdigest

import (
	"fmt"
	"html"
	"slices"
	"sort"
	"strings"
	"time"

	"stock-portfolio/internal/divergencealerts"
	"stock-portfolio/internal/technicalalerts"
)

type tickerGroup struct {
	InPortfolio *bool
	Ticker      string
	Name        string
	Category    string
	LastClose   float64
	Divergences []divergencealerts.Alert
	Technical   []technicalalerts.Alert
}

type timeframeSignals struct {
	Divergences []divergencealerts.Alert
	Technical   []technicalalerts.Alert
}

type multiTickerGroup struct {
	InPortfolio     *bool
	Ticker          string
	Name            string
	Category        string
	LastClose       float64
	Daily           timeframeSignals
	Weekly          timeframeSignals
	DailyChange     float64
	HasDailyChange  bool
	WeeklyChange    float64
	HasWeeklyChange bool
}

type ChangeSummary struct {
	DailyChange     float64
	HasDailyChange  bool
	WeeklyChange    float64
	HasWeeklyChange bool
}

func GenerateReport(divergences []divergencealerts.Alert, technical []technicalalerts.Alert, timeframe string, emaThreshold float64) string {
	return GenerateReportWithCategoryOrder(divergences, technical, timeframe, emaThreshold, nil)
}

func GenerateReportWithCategoryOrder(divergences []divergencealerts.Alert, technical []technicalalerts.Alert, timeframe string, emaThreshold float64, categoryOrder map[string]int, options ...RankingOptions) string {
	opts := rankingOptions(options)
	divergences, technical = watchlistAlerts(opts.positionTickers(), divergences, technical)
	sortDivergences(divergences)
	sortTechnical(technical)
	groups := groupByTicker(divergences, technical)
	categories := groupByCategory(groups, categoryOrder)

	var sb strings.Builder
	period := "Jour"
	if timeframe == "weekly" {
		period = "Semaine"
	}
	writeDigestHeader(&sb, opts, len(categories), len(groups), alertStats{period, len(divergences), len(technical), emaThreshold})
	writeTopSection(&sb, groups, timeframe, opts)
	if len(categories) > 0 {
		sb.WriteString(`<h2 id="technique">Signaux techniques</h2>`)
	}
	for _, category := range categories {
		writeCategorySection(&sb, category)
	}

	writeDigestFooter(&sb)
	return sb.String()
}

// Filter before grouping so counts and categories match the visible rows.
// The original alerts still feed the position analysis.
func watchlistAlerts(held map[string]bool, divs []divergencealerts.Alert, tech []technicalalerts.Alert) ([]divergencealerts.Alert, []technicalalerts.Alert) {
	if len(held) == 0 {
		return divs, tech
	}
	divs = slices.DeleteFunc(slices.Clone(divs), func(a divergencealerts.Alert) bool { return held[a.Stock.Ticker] })
	tech = slices.DeleteFunc(slices.Clone(tech), func(a technicalalerts.Alert) bool { return held[a.Stock.Ticker] })
	return divs, tech
}

func sortDivergences(divergences []divergencealerts.Alert) {
	sort.SliceStable(divergences, func(i, j int) bool {
		if divergences[i].Divergence.Kind == divergences[j].Divergence.Kind {
			return divergences[i].Stock.Ticker < divergences[j].Stock.Ticker
		}
		return divergences[i].Divergence.Kind == "bearish"
	})
}

func sortTechnical(technical []technicalalerts.Alert) {
	sort.SliceStable(technical, func(i, j int) bool {
		a, b := technical[i], technical[j]
		if ra, rb := signalRank(a.Kind), signalRank(b.Kind); ra != rb {
			return ra < rb
		}
		// Opposite signals can share a rank. Use the same tie breakers for
		// the entire group, independent of the order the workers finish.
		if a.Stock.Ticker != b.Stock.Ticker {
			return a.Stock.Ticker < b.Stock.Ticker
		}
		if a.Period != b.Period {
			return a.Period < b.Period
		}
		return a.Kind < b.Kind
	})
}

func GenerateMultiTimeframeReport(dailyDivergences []divergencealerts.Alert, dailyTechnical []technicalalerts.Alert, weeklyDivergences []divergencealerts.Alert, weeklyTechnical []technicalalerts.Alert, dailyEMAThreshold float64, weeklyEMAThreshold float64, categoryOrder map[string]int) string {
	return GenerateMultiTimeframeReportWithChanges(dailyDivergences, dailyTechnical, weeklyDivergences, weeklyTechnical, dailyEMAThreshold, weeklyEMAThreshold, categoryOrder, nil)
}

func GenerateMultiTimeframeReportWithChanges(dailyDivergences []divergencealerts.Alert, dailyTechnical []technicalalerts.Alert, weeklyDivergences []divergencealerts.Alert, weeklyTechnical []technicalalerts.Alert, dailyEMAThreshold float64, weeklyEMAThreshold float64, categoryOrder map[string]int, changes map[string]ChangeSummary, options ...RankingOptions) string {
	opts := rankingOptions(options)
	held := opts.positionTickers()
	dailyDivergences, dailyTechnical = watchlistAlerts(held, dailyDivergences, dailyTechnical)
	weeklyDivergences, weeklyTechnical = watchlistAlerts(held, weeklyDivergences, weeklyTechnical)
	sortDivergences(dailyDivergences)
	sortDivergences(weeklyDivergences)
	sortTechnical(dailyTechnical)
	sortTechnical(weeklyTechnical)

	groups := groupByTickerMulti(dailyDivergences, dailyTechnical, weeklyDivergences, weeklyTechnical)
	applyChanges(groups, changes)
	categories := groupMultiByCategory(groups, categoryOrder)

	var sb strings.Builder
	if changes != nil {
		opts.Changes = changes
	}
	writeDigestHeader(&sb, opts, len(categories), len(groups),
		alertStats{"Jour", len(dailyDivergences), len(dailyTechnical), dailyEMAThreshold},
		alertStats{"Semaine", len(weeklyDivergences), len(weeklyTechnical), weeklyEMAThreshold})
	writeTopSectionMulti(&sb, groups, opts)
	if len(categories) > 0 {
		sb.WriteString(`<h2 id="technique">Signaux techniques</h2>`)
	}
	for _, category := range categories {
		writeCategorySectionMulti(&sb, category)
	}

	writeDigestFooter(&sb)
	return sb.String()
}

func applyChanges(groups []multiTickerGroup, changes map[string]ChangeSummary) {
	if len(changes) == 0 {
		return
	}
	for i := range groups {
		change, ok := changes[groups[i].Ticker]
		if !ok {
			continue
		}
		if change.HasDailyChange {
			groups[i].DailyChange = change.DailyChange
			groups[i].HasDailyChange = true
		}
		if change.HasWeeklyChange {
			groups[i].WeeklyChange = change.WeeklyChange
			groups[i].HasWeeklyChange = true
		}
	}
}

func groupByTicker(divergences []divergencealerts.Alert, technical []technicalalerts.Alert) []tickerGroup {
	byTicker := make(map[string]*tickerGroup)
	for _, alert := range divergences {
		g := ensureGroup(byTicker, alert.Stock.Ticker, alert.Stock.Name, alert.Stock.Category)
		g.InPortfolio = alert.Stock.InPortfolio
		g.Divergences = append(g.Divergences, alert)
		g.LastClose = alert.LastClose
	}
	for _, alert := range technical {
		g := ensureGroup(byTicker, alert.Stock.Ticker, alert.Stock.Name, alert.Stock.Category)
		g.InPortfolio = alert.Stock.InPortfolio
		g.Technical = append(g.Technical, alert)
		if alert.LastClose > 0 {
			g.LastClose = alert.LastClose
		}
	}
	groups := make([]tickerGroup, 0, len(byTicker))
	for _, g := range byTicker {
		groups = append(groups, *g)
	}
	sort.SliceStable(groups, func(i, j int) bool {
		left := len(groups[i].Divergences) + len(groups[i].Technical)
		right := len(groups[j].Divergences) + len(groups[j].Technical)
		if left == right {
			return groups[i].Ticker < groups[j].Ticker
		}
		return left > right
	})
	return groups
}

func groupByTickerMulti(dailyDivergences []divergencealerts.Alert, dailyTechnical []technicalalerts.Alert, weeklyDivergences []divergencealerts.Alert, weeklyTechnical []technicalalerts.Alert) []multiTickerGroup {
	byTicker := make(map[string]*multiTickerGroup)
	for _, alert := range dailyDivergences {
		g := ensureMultiGroup(byTicker, alert.Stock.Ticker, alert.Stock.Name, alert.Stock.Category)
		g.InPortfolio = alert.Stock.InPortfolio
		g.Daily.Divergences = append(g.Daily.Divergences, alert)
		g.LastClose = alert.LastClose
		g.DailyChange = alert.ChangePercent
		g.HasDailyChange = true
	}
	for _, alert := range dailyTechnical {
		g := ensureMultiGroup(byTicker, alert.Stock.Ticker, alert.Stock.Name, alert.Stock.Category)
		g.InPortfolio = alert.Stock.InPortfolio
		g.Daily.Technical = append(g.Daily.Technical, alert)
		if alert.LastClose > 0 {
			g.LastClose = alert.LastClose
		}
		g.DailyChange = alert.ChangePercent
		g.HasDailyChange = true
	}
	for _, alert := range weeklyDivergences {
		g := ensureMultiGroup(byTicker, alert.Stock.Ticker, alert.Stock.Name, alert.Stock.Category)
		g.InPortfolio = alert.Stock.InPortfolio
		g.Weekly.Divergences = append(g.Weekly.Divergences, alert)
		if g.LastClose == 0 {
			g.LastClose = alert.LastClose
		}
		g.WeeklyChange = alert.ChangePercent
		g.HasWeeklyChange = true
	}
	for _, alert := range weeklyTechnical {
		g := ensureMultiGroup(byTicker, alert.Stock.Ticker, alert.Stock.Name, alert.Stock.Category)
		g.InPortfolio = alert.Stock.InPortfolio
		g.Weekly.Technical = append(g.Weekly.Technical, alert)
		if g.LastClose == 0 && alert.LastClose > 0 {
			g.LastClose = alert.LastClose
		}
		g.WeeklyChange = alert.ChangePercent
		g.HasWeeklyChange = true
	}
	groups := make([]multiTickerGroup, 0, len(byTicker))
	for _, g := range byTicker {
		groups = append(groups, *g)
	}
	sort.SliceStable(groups, func(i, j int) bool {
		left := multiSignalCount(groups[i])
		right := multiSignalCount(groups[j])
		if left == right {
			return groups[i].Ticker < groups[j].Ticker
		}
		return left > right
	})
	return groups
}

func ensureMultiGroup(groups map[string]*multiTickerGroup, ticker, name, category string) *multiTickerGroup {
	g, ok := groups[ticker]
	if ok {
		return g
	}
	g = &multiTickerGroup{Ticker: ticker, Name: name, Category: category}
	groups[ticker] = g
	return g
}

func multiSignalCount(group multiTickerGroup) int {
	return len(group.Daily.Divergences) + len(group.Daily.Technical) + len(group.Weekly.Divergences) + len(group.Weekly.Technical)
}

func groupMultiByCategory(groups []multiTickerGroup, categoryOrder map[string]int) []multiCategoryGroup {
	if categoryOrder == nil {
		categoryOrder = map[string]int{}
	}
	byCategory := make(map[string][]multiTickerGroup)
	for _, group := range groups {
		category := group.Category
		if category == "" {
			category = "Uncategorized"
		}
		byCategory[category] = append(byCategory[category], group)
	}
	categories := make([]multiCategoryGroup, 0, len(byCategory))
	for category, tickers := range byCategory {
		categories = append(categories, multiCategoryGroup{Name: category, Tickers: tickers})
	}
	sort.SliceStable(categories, func(i, j int) bool {
		leftOrder, leftOK := categoryOrder[categories[i].Name]
		rightOrder, rightOK := categoryOrder[categories[j].Name]
		if leftOK && rightOK && leftOrder != rightOrder {
			return leftOrder < rightOrder
		}
		if leftOK != rightOK {
			return leftOK
		}
		return categories[i].Name < categories[j].Name
	})
	return categories
}

type multiCategoryGroup struct {
	Name    string
	Tickers []multiTickerGroup
}

type categoryGroup struct {
	Name    string
	Tickers []tickerGroup
}

func groupByCategory(groups []tickerGroup, categoryOrder map[string]int) []categoryGroup {
	if categoryOrder == nil {
		categoryOrder = map[string]int{}
	}
	byCategory := make(map[string][]tickerGroup)
	for _, group := range groups {
		category := group.Category
		if category == "" {
			category = "Uncategorized"
		}
		byCategory[category] = append(byCategory[category], group)
	}
	categories := make([]categoryGroup, 0, len(byCategory))
	for category, tickers := range byCategory {
		categories = append(categories, categoryGroup{Name: category, Tickers: tickers})
	}
	sort.SliceStable(categories, func(i, j int) bool {
		leftOrder, leftOK := categoryOrder[categories[i].Name]
		rightOrder, rightOK := categoryOrder[categories[j].Name]
		if leftOK && rightOK && leftOrder != rightOrder {
			return leftOrder < rightOrder
		}
		if leftOK != rightOK {
			return leftOK
		}
		return categories[i].Name < categories[j].Name
	})
	return categories
}

func ensureGroup(groups map[string]*tickerGroup, ticker, name, category string) *tickerGroup {
	g, ok := groups[ticker]
	if ok {
		return g
	}
	g = &tickerGroup{Ticker: ticker, Name: name, Category: category}
	groups[ticker] = g
	return g
}

func writeCategoryTitle(sb *strings.Builder, name string, n int) {
	fmt.Fprintf(sb, `<h3>%s <span class="cat-count">%s</span></h3>`, html.EscapeString(name), countLabel(n, "titre", "titres"))
}

func writeCategorySection(sb *strings.Builder, category categoryGroup) {
	writeCategoryTitle(sb, category.Name, len(category.Tickers))
	sb.WriteString(`<table class="signal-table"><tr><th class="stock-col">Titre</th><th>Signaux</th></tr>`)
	for _, g := range category.Tickers {
		fmt.Fprintf(sb, `<tr><td><b>%s</b><small>%s</small></td><td>%s</td></tr>`, html.EscapeString(g.Ticker), html.EscapeString(g.Name), formatSignals(g))
	}
	sb.WriteString("</table>")
}

func writeCategorySectionMulti(sb *strings.Builder, category multiCategoryGroup) {
	writeCategoryTitle(sb, category.Name, len(category.Tickers))
	sb.WriteString(`<table class="signal-table multi"><thead><tr><th class="stock-col">Titre</th><th class="divergence-col">Divergence RSI</th><th class="period-col">Jour</th><th class="period-col">Semaine</th></tr></thead><tbody>`)
	for _, g := range category.Tickers {
		fmt.Fprintf(sb, `<tr><td><b>%s</b><small>%s</small></td><td>%s</td><td>%s</td><td>%s</td></tr>`,
			html.EscapeString(g.Ticker), html.EscapeString(g.Name), formatDivergenceCell(g.Daily, g.Weekly),
			formatPeriodCell(g.DailyChange, g.HasDailyChange, g.Daily), formatPeriodCell(g.WeeklyChange, g.HasWeeklyChange, g.Weekly))
	}
	sb.WriteString("</tbody></table>")
}

func formatPeriodCell(change float64, ok bool, signals timeframeSignals) string {
	value := formatChange(change, ok)
	if len(signals.Technical) == 0 {
		return value
	}
	return value + "<div>" + formatSignals(tickerGroup{Technical: signals.Technical}) + "</div>"
}

func divergenceLabel(period string, alert divergencealerts.Alert) string {
	d := alert.Divergence
	direction, class := "neutre", "neutral"
	switch d.Kind {
	case "bullish":
		direction, class = "haussière", "bullish"
	case "bearish":
		direction, class = "baissière", "bearish"
	}
	if period != "" {
		period += " · "
	}
	return fmt.Sprintf(`<div class="divergence %s">%sDivergence RSI %s<small>%s → %s</small></div>`,
		class, period, direction, formatDate(d.FromTime), formatDate(d.ToTime))
}

func formatDivergenceCell(daily, weekly timeframeSignals) string {
	var sb strings.Builder
	for _, a := range daily.Divergences {
		sb.WriteString(divergenceLabel("Jour", a))
	}
	for _, a := range weekly.Divergences {
		sb.WriteString(divergenceLabel("Semaine", a))
	}
	return sb.String()
}

func formatSignals(group tickerGroup) string {
	parts := make([]string, 0, len(group.Divergences)+len(group.Technical))
	for _, a := range group.Divergences {
		parts = append(parts, divergenceLabel("", a))
	}
	for _, a := range group.Technical {
		bias := a.Bias
		if bias == "" {
			bias = "neutral"
		}
		parts = append(parts, fmt.Sprintf(`<span class="%s">%s</span>`, html.EscapeString(bias), html.EscapeString(technicalLabel(a.Label))))
	}
	return strings.Join(parts, " · ")
}

var technicalLabels = strings.NewReplacer(
	"RSI reclaimed 50", "RSI repasse au-dessus de 50", "RSI lost 50", "RSI passe sous 50",
	"MACD bullish cross", "Croisement haussier du MACD", "MACD bearish cross", "Croisement baissier du MACD",
	" reclaim", " reprise", " loss", " perdue", " near", " proche", " touch", " touchée",
)

func technicalLabel(label string) string {
	if n, ok := strings.CutSuffix(label, "-candle breakout"); ok {
		return "Cassure haussière sur " + n + " bougies"
	}
	if n, ok := strings.CutSuffix(label, "-candle breakdown"); ok {
		return "Cassure baissière sur " + n + " bougies"
	}
	return technicalLabels.Replace(label)
}

func formatChange(value float64, ok bool) string {
	if !ok {
		return "—"
	}
	class := "neutral"
	if value > 0 {
		class = "above"
	} else if value < 0 {
		class = "below"
	}
	return fmt.Sprintf(`<b class="%s">%+.2f%%</b>`, class, value)
}

func signalRank(kind technicalalerts.Kind) int {
	switch kind {
	case technicalalerts.EMAReclaim, technicalalerts.EMALoss:
		return 10
	case technicalalerts.Breakout, technicalalerts.Breakdown:
		return 20
	case technicalalerts.RSIRegimeUp, technicalalerts.RSIRegimeDn:
		return 30
	case technicalalerts.MACDBullish, technicalalerts.MACDBearish:
		return 40
	case technicalalerts.EMAProximity:
		return 90
	default:
		return 100
	}
}

func formatDate(ts int64) string {
	if ts <= 0 {
		return ""
	}
	return time.Unix(ts, 0).Format("02/01/2006")
}
