package marketdigest

import (
	"fmt"
	"html"
	"math"
	"slices"
	"sort"
	"strings"

	"stock-portfolio/internal/decisions"
	"stock-portfolio/internal/models"
)

type evaluationPick struct {
	changes      ChangeSummary
	signals      multiTickerGroup
	stock        models.Stock
	evaluation   models.Evaluation
	entry        decisions.EntryTiming
	showEntry    bool
	pullback     bool
	isNew        bool
	previousRank int
}

func (p evaluationPick) entryAction() string {
	if slices.Contains(p.evaluation.Warnings, decisions.WaitEarnings) {
		return decisions.WaitEarnings
	}
	return p.entry.Action
}

func rankEvaluations(options RankingOptions) (buys, sells, excluded []evaluationPick) {
	seen := map[string]bool{}
	for _, s := range options.Stocks {
		if seen[s.Ticker] {
			continue
		}
		seen[s.Ticker] = true
		e, ok := options.Evaluations[s.Ticker]
		if !ok {
			e.Warnings = []string{"Évaluation indisponible"}
		}
		p := evaluationPick{stock: s, evaluation: e}
		if !e.Current() || !e.Eligible {
			excluded = append(excluded, p)
			continue
		}
		switch decisions.Direction(e.Signal) {
		case 1:
			buys = append(buys, p)
		case -1:
			sells = append(sells, p)
		}
	}
	for _, list := range [][]evaluationPick{buys, sells} {
		sort.Slice(list, func(i, j int) bool {
			a, b := list[i].evaluation, list[j].evaluation
			if decisions.Strength(a.Signal) != decisions.Strength(b.Signal) {
				return decisions.Strength(a.Signal) > decisions.Strength(b.Signal)
			}
			if a.Score != b.Score {
				if decisions.Direction(a.Signal) > 0 {
					return a.Score > b.Score
				}
				return a.Score < b.Score
			}
			return list[i].stock.Ticker < list[j].stock.Ticker
		})
	}
	sort.Slice(excluded, func(i, j int) bool { return excluded[i].stock.Ticker < excluded[j].stock.Ticker })
	limit := rankingOptions([]RankingOptions{options}).Limit
	return buys[:min(limit, len(buys))], sells[:min(limit, len(sells))], excluded
}

// Rebounds are watch candidates, not upgrades to the shared investment signal.
func rankReversals(options RankingOptions) []evaluationPick {
	var picks []evaluationPick
	seen := map[string]bool{}
	for _, stock := range options.Stocks {
		if seen[stock.Ticker] {
			continue
		}
		seen[stock.Ticker] = true
		e, ok := options.Evaluations[stock.Ticker]
		if ok && e.Current() && e.Eligible && e.Signal == "HOLD" && e.Weekly < 0 && e.Daily == 2 {
			picks = append(picks, evaluationPick{stock: stock, evaluation: e})
		}
	}
	sort.Slice(picks, func(i, j int) bool {
		if picks[i].evaluation.Score != picks[j].evaluation.Score {
			return picks[i].evaluation.Score > picks[j].evaluation.Score
		}
		return picks[i].stock.Ticker < picks[j].stock.Ticker
	})
	limit := min(5, rankingOptions([]RankingOptions{options}).Limit)
	return picks[:min(limit, len(picks))]
}

func rankPullbacks(options RankingOptions) []evaluationPick {
	var picks []evaluationPick
	seen := map[string]bool{}
	for _, stock := range options.Stocks {
		if seen[stock.Ticker] {
			continue
		}
		seen[stock.Ticker] = true
		e, ok := options.Evaluations[stock.Ticker]
		if ok && e.Current() && e.Eligible && e.QuoteType == "EQUITY" && e.Fundamental != nil && e.Pullback != nil && e.Pullback.Eligible {
			picks = append(picks, evaluationPick{stock: stock, evaluation: e, pullback: true})
		}
	}
	sort.Slice(picks, func(i, j int) bool {
		a, b := picks[i].evaluation, picks[j].evaluation
		if a.Pullback.Drawdown20 != b.Pullback.Drawdown20 {
			return a.Pullback.Drawdown20 > b.Pullback.Drawdown20
		}
		if a.Pullback.Valuation != b.Pullback.Valuation {
			return a.Pullback.Valuation > b.Pullback.Valuation
		}
		return picks[i].stock.Ticker < picks[j].stock.Ticker
	})
	const limit = 15
	return picks[:min(limit, len(picks))]
}

func rankHeatingUp(options RankingOptions) []evaluationPick {
	var picks []evaluationPick
	seen := make(map[string]bool)
	for _, stock := range options.Stocks {
		change := options.Changes[stock.Ticker]
		if seen[stock.Ticker] || !change.HasWeeklyChange || change.WeeklyChange < 30 || math.IsNaN(change.WeeklyChange) || math.IsInf(change.WeeklyChange, 0) {
			continue
		}
		seen[stock.Ticker] = true
		picks = append(picks, evaluationPick{stock: stock, changes: change})
	}
	sort.Slice(picks, func(i, j int) bool {
		if picks[i].changes.WeeklyChange == picks[j].changes.WeeklyChange {
			return picks[i].stock.Ticker < picks[j].stock.Ticker
		}
		return picks[i].changes.WeeklyChange > picks[j].changes.WeeklyChange
	})
	return picks
}

func writeHeatingUp(sb *strings.Builder, options RankingOptions) {
	picks := rankHeatingUp(options)
	if len(picks) == 0 {
		return
	}
	sb.WriteString(`<h2>Fortes hausses</h2><p class="muted">Au moins 30 % sur une semaine glissante.</p><ul class="surges">`)
	for _, pick := range picks {
		stock, change := pick.stock, pick.changes
		fmt.Fprintf(sb, `<li><strong>%s · Semaine %s</strong> · %s · Jour %s`, html.EscapeString(stock.Ticker),
			formatChange(change.WeeklyChange, true), html.EscapeString(stock.Name), formatChange(change.DailyChange, change.HasDailyChange))
		if options.Previous.isNew(sectionHeatingUp, stock.Ticker) {
			sb.WriteString(` · <strong>Nouveau</strong>`)
		}
		sb.WriteString("</li>")
	}
	sb.WriteString("</ul>")
}

func writeEvaluationTopSection(sb *strings.Builder, all RankingOptions) {
	options := all.watchlist()
	if options.EntryTimings != nil {
		writeRotation(sb, options)
	}
	writePositions(sb, all)
	if len(options.Stocks) == 0 {
		return
	}
	buys, sells, _ := rankEvaluations(options)
	attach := func(picks []evaluationPick) []evaluationPick {
		for i := range picks {
			picks[i].signals = options.DigestSignals[picks[i].stock.Ticker]
			picks[i].changes = options.Changes[picks[i].stock.Ticker]
			picks[i].entry = options.EntryTimings[picks[i].stock.Ticker]
			signal := picks[i].evaluation.Signal
			picks[i].showEntry = options.EntryTimings != nil && (signal == "BUY" || signal == "STRONG BUY")
		}
		return picks
	}
	limit := rankingOptions([]RankingOptions{options}).Limit
	sb.WriteString(`<h2 id="priorites">Priorités à examiner`)
	if options.ExitTimings != nil {
		sb.WriteString(` <span class="cat-count">· Watchlist hors portefeuille</span>`)
	}
	sb.WriteString(`</h2><p class="muted">Le score couvre plusieurs semaines à plusieurs mois. Le signal d’entrée porte sur la dernière clôture.</p>`)
	fmt.Fprintf(sb, `<table role="presentation" class="rankings" width="100%%" cellspacing="0" cellpadding="0"><tr><td class="picks-buy" width="50%%" valign="top"><h3 class="bullish">↗ Top %d achats à étudier</h3>`, limit)
	writeEvaluationList(sb, attach(markNewPicks(buys, options.Previous, sectionBuys)), true)
	fmt.Fprintf(sb, `</td><td class="picks-sell" width="50%%" valign="top"><h3 class="bearish">↘ Top %d signaux baissiers</h3>`, limit)
	writeEvaluationList(sb, attach(markNewPicks(sells, options.Previous, sectionSells)), false)
	sb.WriteString("</td></tr></table>")
	writeHeatingUp(sb, options)
	sb.WriteString(`<h2 id="replis">Opportunités en repli</h2><p class="muted">Baisse d’au moins 10 % depuis le sommet sur 20 séances. Marge opérationnelle, croissance et flux de trésorerie libre positifs. Valorisation au moins neutre. Classement par ampleur du repli.</p><div class="reversal-picks">`)
	writeEvaluationList(sb, attach(markNewPicks(rankPullbacks(options), options.Previous, sectionPullbacks)), false)
	sb.WriteString("</div>")
	if reversals := rankReversals(options); len(reversals) > 0 {
		sb.WriteString(`<h2>Retournements à surveiller</h2><p class="muted">Signal journalier positif, tendance hebdomadaire encore défavorable.</p><div class="reversal-picks">`)
		writeEvaluationList(sb, attach(markNewPicks(reversals, options.Previous, sectionReversals)), false)
		sb.WriteString("</div>")
	}
}

func writeEvaluationList(sb *strings.Builder, picks []evaluationPick, buy bool) {
	if len(picks) == 0 {
		sb.WriteString(`<span class="muted">Aucun candidat admissible.</span>`)
		return
	}
	sb.WriteString(`<ol class="cards">`)
	for i, p := range picks {
		e := p.evaluation
		class := "bearish"
		if buy {
			class = "bullish"
		}
		if e.Signal == "HOLD" || p.pullback {
			class = "watch"
		}
		card := "digest-card"
		if p.isNew {
			card = "new-entry"
		}
		fmt.Fprintf(sb, `<li class="%s"><div class="%s">`, class, card)
		sb.WriteString(`<table role="presentation" class="card-head" width="100%" cellspacing="0" cellpadding="0"><tr><td>`)
		fmt.Fprintf(sb, "<strong>%s", html.EscapeString(p.stock.Ticker))
		if !p.showEntry {
			sb.WriteString(" — " + html.EscapeString(e.Signal))
		}
		if rank := i + 1; p.previousRank > 0 && p.previousRank != rank {
			arrow, places := "▲", p.previousRank-rank
			if places < 0 {
				arrow, places = "▼", -places
			}
			// Inherit the ticker/signal color in every section, including email clients.
			fmt.Fprintf(sb, ` <span class="rank-change" title="Rang %d → %d" aria-label="Rang %d → %d">%s %d</span>`, p.previousRank, rank, p.previousRank, rank, arrow, places)
		}
		fmt.Fprintf(sb, `</strong></td><td align="right" class="score" style="white-space:nowrap">Score %+.1f/10</td></tr></table>`, e.Score)
		info := make([]string, 0, 3)
		name, category := strings.TrimSpace(p.stock.Name), strings.TrimSpace(p.stock.Category)
		if name != "" {
			info = append(info, name)
		}
		etf := e.QuoteType == "ETF"
		if category != "" && !(etf && (strings.EqualFold(category, "ETF") || strings.EqualFold(category, "ETFs"))) {
			info = append(info, category)
		}
		if etf && !slices.Contains(strings.Fields(strings.ToUpper(name)), "ETF") {
			info = append(info, "ETF")
		}
		if len(info) > 0 {
			fmt.Fprintf(sb, "<small>%s</small>", html.EscapeString(strings.Join(info, " · ")))
		}
		if p.showEntry {
			writeExposure(sb, p.entry.Exposure)
		}
		fmt.Fprintf(sb, `<div class="change">Jour %s · Semaine %s</div>`, formatChange(p.changes.DailyChange, p.changes.HasDailyChange), formatChange(p.changes.WeeklyChange, p.changes.HasWeeklyChange))
		// The swing evaluator owns the seven-day earnings window. Never
		// show a second, conflicting entry instruction on the same card.
		if p.entryAction() == decisions.WaitEarnings {
			writeEarningsEntry(sb, e.EarningsAt)
		} else if p.showEntry {
			writeEntryTiming(sb, p.entry, e.Price)
		}
		for _, a := range p.signals.Daily.Divergences {
			sb.WriteString(divergenceLabel("Jour", a))
		}
		for _, a := range p.signals.Weekly.Divergences {
			sb.WriteString(divergenceLabel("Semaine", a))
		}
		if p.pullback && e.Pullback != nil {
			fmt.Fprintf(sb, `<div class="drawdown">Repli −%.1f%% sur 20 séances</div>`, e.Pullback.Drawdown20)
		}
		if e.QuoteType == "EQUITY" && e.Pullback != nil && e.Pullback.NetLoss {
			fmt.Fprintf(sb, `<div class="watch">%s</div>`, decisions.CompanyNetLoss)
		}
		var warnings []string
		for _, warning := range e.Warnings {
			if warning == decisions.WaitEarnings || warning == "Provisoire" || warning == "Date de résultats inconnue" {
				continue
			}
			warnings = append(warnings, warning)
		}
		if len(warnings) > 0 {
			fmt.Fprintf(sb, `<div class="muted">%s</div>`, html.EscapeString(strings.Join(warnings, " · ")))
		}
		sb.WriteString("</div>")
		sb.WriteString("</li>")
	}
	sb.WriteString("</ol>")
}

func markNewPicks(picks []evaluationPick, previous *SectionHistory, section string) []evaluationPick {
	for i := range picks {
		picks[i].isNew = previous.isNew(section, picks[i].stock.Ticker)
		picks[i].previousRank = previous.previousRank(section, picks[i].stock.Ticker)
	}
	return picks
}

func evaluationOutlook(score float64) string {
	if score > 0 {
		return "favorable"
	}
	if score < 0 {
		return "défavorable"
	}
	return "neutre"
}
