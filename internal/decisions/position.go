package decisions

import (
	"fmt"
	"slices"
	"time"

	"stock-portfolio/internal/models"
)

// PositionInput uses the same stock, daily close and company snapshot as
// the swing and entry calculations. It does not change either assessment.
type PositionInput struct {
	Result   *models.StockResult
	Daily    Series
	Bearish  BearishDivergences
	Exposure Exposure
	VIX      Volatility
	Entry    EntryTiming
}

func AssessPosition(in PositionInput, now time.Time) ExitTiming {
	r := in.Result
	if r == nil || !r.Stock.IsInPortfolio() || r.Evaluation == nil {
		return ExitTiming{}
	}
	m, ok := exitIndicators(in.Daily, now, in.Bearish)
	if !ok {
		return ExitTiming{}
	}
	t := classifyExit(m, in.Exposure, in.VIX)
	switch r.Evaluation.QuoteType {
	case "ETF":
		t.Financials = "ETF · Analyse technique seule"
		return t
	case "EQUITY":
		asOf := time.Unix(in.Daily.Candles[len(in.Daily.Candles)-1].Time, 0)
		return reviewEquity(t, m, r, in.Entry, asOf, now)
	default:
		return ExitTiming{}
	}
}

type financialAssessment struct {
	available, sound, weak bool
	detail                 string
}

const CompanyNetLoss = "Perte nette de l’entreprise"

// The swing evaluation computes valuation from at least two ratios. Its
// pullback component stores the separate operating-quality and valuation
// scores even for companies that do not pass the pullback screen.
func positionFinancials(r *models.StockResult, closePrice float64, asOf, now time.Time) financialAssessment {
	e, q := r.Evaluation, r.FinancialQuality
	if !e.Current() || !e.Eligible || e.QuoteType != "EQUITY" || e.Fundamental == nil || !finite(*e.Fundamental) ||
		e.Price != closePrice || !e.PriceAt.Equal(asOf) || e.EvaluatedAt.Before(asOf) || e.EvaluatedAt.After(now) ||
		q == nil || (q.QuoteType != "" && q.QuoteType != "EQUITY") || q.CollectedAt.After(e.EvaluatedAt) || now.Sub(q.CollectedAt) > 24*time.Hour ||
		e.Pullback == nil || !finite(e.Pullback.Valuation) || !finite(e.Pullback.Quality) {
		return financialAssessment{}
	}
	p := e.Pullback
	for _, value := range []*float64{q.OperatingMargin, q.ProfitMargin, q.RevenueGrowth, q.FreeCashflow, q.OperatingCashflow} {
		if value == nil || !finite(*value) {
			return financialAssessment{}
		}
	}
	// Avoid treating a low multiple as evidence of a healthy business.
	// Quality +2 requires positive operating margin, growth and free cash flow.
	positiveCash := *q.OperatingCashflow > 0
	sound := p.Quality == 2 && !p.NetLoss && *q.ProfitMargin > 0 && positiveCash && p.Valuation >= 0
	weak := p.Quality < 0 && (p.NetLoss || !positiveCash || p.Valuation < 0)
	detail := fmt.Sprintf("Fondamentaux %+.1f/4 · Qualité opérationnelle %+.1f/2 · Valorisation %+.1f/2", *e.Fundamental, p.Quality, p.Valuation)
	if p.NetLoss {
		detail += " · " + CompanyNetLoss
	}
	if !positiveCash {
		detail += " · Flux de trésorerie d’exploitation non positif"
	}
	return financialAssessment{available: true, sound: sound, weak: weak, detail: detail}
}

func reviewEquity(t ExitTiming, m exitMetrics, r *models.StockResult, entry EntryTiming, asOf, now time.Time) ExitTiming {
	f := positionFinancials(r, m.price, asOf, now)
	t.Financials = f.detail
	original := t.Action
	lostSupport := m.price < m.support || m.lostPreviousSupport
	if m.lostPreviousSupport && m.price >= m.support {
		t.Reason += " · Support de la séance précédente non repris"
	}
	switch {
	case !f.available:
		t.Financials = "Fondamentaux · Indisponible"
		if original == Exit {
			t.Action, t.Rationale = Reduce, "Risque technique élevé. La sortie demande une confirmation financière."
			t.Headline = "Risque technique élevé"
		}
	case original == Exit || original == Reduce:
		switch {
		case f.sound && !lostSupport && !m.distribution():
			t.Action, t.Rationale = ExitHold, "Marges, croissance et flux positifs. Valorisation au moins neutre et support préservé. Attendre une reprise."
			t.Headline = "Fondamentaux solides"
		case original == Exit && f.weak && lostSupport:
			t.Rationale = "Rupture du support et fragilité financière. Réexaminer la thèse d’investissement."
			t.Headline = "Fondamentaux fragiles"
		case lostSupport:
			t.Action, t.Rationale = Reduce, "Support perdu. La situation financière ne suffit pas à écarter le risque."
			if m.price >= m.support {
				t.Headline = "Support de la veille non repris"
			}
		case m.distribution():
			t.Action, t.Rationale = Reduce, "La baisse sur fort volume maintient l’alerte."
			t.Headline = "Baisse sur fort volume"
		case original == Exit:
			t.Action, t.Rationale = Reduce, "Tendance dégradée, sans confirmation suffisante pour une sortie."
		}
	case original == ExitHold && f.sound && m.recovered && !lostSupport && canReinforce(r.Evaluation, entry, now):
		t.Action, t.Rationale = Reinforce, "Reprise de l’EMA20 sur cinq séances, cours au-dessus de l’EMA50 et entrée confirmée."
		t.Headline = "Reprise de l’EMA20 confirmée"
		t.Reason = "Momentum journalier et tendance hebdomadaire favorables"
	}
	if t.Action != original {
		t.TechnicalAction = original
	}
	return t
}

func canReinforce(e *models.Evaluation, entry EntryTiming, now time.Time) bool {
	return (e.Signal == "BUY" || e.Signal == "STRONG BUY") && e.Daily == 2 && e.Weekly > 0 &&
		entry.Action == EntryBuy && !slices.Contains(e.Warnings, WaitEarnings) &&
		e.EarningsAt != nil && e.EarningsAt.After(now.AddDate(0, 0, 7))
}
