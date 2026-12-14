package decisions

import (
	"fmt"
	"strings"
	"time"
)

const (
	ExitHold  = "HOLD"
	Reinforce = "REINFORCE"
	Monitor   = "MONITOR"
	Trim      = "TRIM"
	Reduce    = "REDUCE"
	Exit      = "EXIT"
)

// ExitTiming is a digest-only review. Action is the final indication.
// TechnicalAction records the original alert when the review changes it.
type ExitTiming struct {
	Action, Headline, Reason               string
	TechnicalAction, Financials, Rationale string
	Price, EMA20, EMA50, Support           float64
}

type exitMetrics struct {
	entryMetrics
	previousClose                  float64
	weakMACD, fadingVolume         bool
	recovered, lostPreviousSupport bool
}

func (m exitMetrics) distribution() bool {
	return m.previousClose-m.price >= 0.5*m.atr && m.relativeVolume >= 1.5
}

// AssessExit requires a confirmed daily close, even for weekly digests.
// The weekly divergence can raise vigilance but cannot confirm a breakdown.
func AssessExit(daily Series, now time.Time, bearish BearishDivergences, exposure Exposure, vix Volatility) ExitTiming {
	m, ok := exitIndicators(daily, now, bearish)
	if !ok {
		return ExitTiming{}
	}
	return classifyExit(m, exposure, vix)
}

func exitIndicators(daily Series, now time.Time, bearish BearishDivergences) (exitMetrics, bool) {
	m, ok := closingMetrics(daily, now, bearish)
	if !ok {
		return exitMetrics{}, false
	}
	c := daily.Candles
	n := len(c) - 1
	_, macd, signal := momentum(c)
	if !finite(macd) || !finite(signal) {
		return exitMetrics{}, false
	}
	// Yesterday's break must not disappear solely because its low just
	// entered today's rolling baseline.
	previousSupport := c[n-21].Low
	for _, bar := range c[n-20 : n-1] {
		previousSupport = min(previousSupport, bar.Low)
	}
	fast := ema(c, 20)
	var wasBelow bool
	for i := n - 5; i < n; i++ {
		wasBelow = wasBelow || c[i].Close <= fast[i]
	}
	var recent, prior float64
	for i := n - 4; i <= n; i++ {
		recent += float64(c[i].Volume)
		prior += float64(c[i-5].Volume)
	}
	return exitMetrics{
		entryMetrics: m, previousClose: c[n-1].Close,
		weakMACD:            macd < signal,
		fadingVolume:        m.price > c[n-5].Close && recent <= 0.75*prior,
		recovered:           wasBelow && m.price > m.ema20 && m.price > m.ema50,
		lostPreviousSupport: c[n-1].Close < previousSupport && m.price < previousSupport,
	}, true
}

func classifyExit(m exitMetrics, e Exposure, v Volatility) ExitTiming {
	t := ExitTiming{Price: m.price, EMA20: m.ema20, EMA50: m.ema50, Support: m.support}
	belowFast := m.price < m.ema20
	belowBoth := belowFast && m.price < m.ema50
	twoCloses := belowBoth && m.previousClose < m.previousEMA50
	broken := m.price < m.support
	distribution := m.distribution()
	d20, d50 := (m.price-m.ema20)/m.atr, (m.price-m.ema50)/m.atr
	extended := d20 > 2 || (d20 >= 1 && d50 >= 3 && m.rsi >= 65)
	divergence := m.bearish.Weekly || m.bearish.Daily
	lagging := e.HasRelative5 && e.Relative5 < 0
	weakRelative := lagging && e.HasRelative && e.Relative20 < 0
	stress := lagging && e.HasBeta && e.profileSide() == Offensive && v.Close > 25 && v.Change > 0

	var reasons []string
	// A support failure on strong volume can warrant a review at the
	// first close. An EXIT always needs persistence and weak momentum.
	switch {
	case twoCloses && m.weakMACD && m.rsi <= 45 && (broken || m.ema20 < m.ema50):
		t.Action = Exit
		reasons = append(reasons, "Deux clôtures sous l’EMA50", fmt.Sprintf("RSI %.0f", m.rsi))
		if !broken {
			reasons = append(reasons, "EMA20 sous l’EMA50")
		}
	case twoCloses && (m.weakMACD || broken || distribution || weakRelative):
		t.Action = Reduce
		reasons = append(reasons, "Deux clôtures sous l’EMA50")
	case belowFast && broken && distribution:
		t.Action = Reduce
		reasons = append(reasons, "Clôture sous l’EMA20")
	case extended && distribution:
		t.Action = Trim
		t.Headline = "Baisse sur fort volume après une forte hausse"
	case extended || divergence || distribution || broken || belowBoth ||
		(belowFast && (m.weakMACD || weakRelative || stress)) ||
		(m.weakMACD && (m.fadingVolume || stress)):
		t.Action = Monitor
		if belowBoth {
			reasons = append(reasons, "Sous les EMA20 et EMA50")
		} else if belowFast {
			reasons = append(reasons, "Sous l’EMA20")
		}
	default:
		t.Action = ExitHold
		t.Reason = "Seuils de réduction non atteints"
		t.Headline = t.Reason
		return t
	}

	if broken {
		reasons = append(reasons, "Support 20 j rompu")
	}
	if extended {
		reasons = append(reasons, fmt.Sprintf("EMA20 %+.2f ATR · EMA50 %+.2f ATR", d20, d50))
	}
	if distribution {
		reasons = append(reasons, fmt.Sprintf("Baisse sur volume %.2f×", m.relativeVolume))
	}
	if m.weakMACD {
		reasons = append(reasons, "MACD sous son signal")
	}
	if m.bearish.Weekly {
		reasons = append(reasons, "Divergence RSI baissière hebdomadaire")
	} else if m.bearish.Daily {
		reasons = append(reasons, "Divergence RSI baissière journalière")
	}
	if m.fadingVolume {
		reasons = append(reasons, "Hausse sur volumes en baisse")
	}
	if weakRelative {
		reasons = append(reasons, "Retard sur SPY à 5 et 20 séances")
	}
	if stress {
		reasons = append(reasons, "Profil offensif en retard sur SPY · VIX élevé en hausse")
	}
	if t.Headline == "" && len(reasons) > 0 {
		t.Headline = reasons[0]
	}
	t.Reason = strings.Join(reasons, " · ")
	return t
}
