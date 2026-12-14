package decisions

import (
	"fmt"
	"time"

	"stock-portfolio/internal/chartcalc"
)

// EntryTiming is a digest-only assessment. Its zero value means insufficient
// data. The swing badge, score, ranking and stored evaluation are independent.
type EntryTiming struct {
	Exposure          Exposure
	Action, Reason    string
	LevelName         string
	Level             float64
	ZoneLow, ZoneHigh float64
	MinRelativeVolume float64
}

const (
	EntryBuy       = "BUY"
	WaitPullback   = "WAIT PULLBACK"
	WatchBreakout  = "WATCH BREAKOUT"
	WaitEarnings   = "WAIT EARNINGS"
	breakoutVolume = 1.5
)

type BearishDivergences struct {
	Daily, Weekly bool
}

type entryMetrics struct {
	price, ema20, ema50      float64
	previousEMA50            float64
	atr, rsi, relativeVolume float64
	support, resistance      float64
	bearish                  BearishDivergences
}

// AssessEntry uses only completed daily bars. The current weekly bar can be
// provisional even after the daily close, so do not gate on Evaluation.Provisional.
func AssessEntry(daily Series, now time.Time, bearish BearishDivergences) EntryTiming {
	return AssessMarketEntry(daily, now, bearish, Exposure{}, Volatility{})
}

func AssessMarketEntry(daily Series, now time.Time, bearish BearishDivergences, exposure Exposure, vix Volatility) EntryTiming {
	m, ok := closingMetrics(daily, now, bearish)
	if !ok {
		return EntryTiming{}
	}
	entry := applyMarket(classifyEntry(m), m, exposure, vix)
	entry.Exposure = exposure
	return entry
}

// Entry and position reviews share the same completed session, volume
// baseline and support. Neither classification is an input to the other.
func closingMetrics(daily Series, now time.Time, bearish BearishDivergences) (entryMetrics, bool) {
	if !validate(daily, now, 7) || provisional(daily, now, false) {
		return entryMetrics{}, false
	}
	c := daily.Candles
	n := len(c) - 1
	last := c[n]
	if last.Volume <= 0 {
		return entryMetrics{}, false
	}
	// Exclude the candidate candle from both baselines. Including its high
	// would make a closing breakout impossible.
	const lookback = 20
	window := c[n-lookback : n]
	low, high := window[0].Low, window[0].High
	var volume float64
	for _, bar := range window {
		if bar.Volume <= 0 {
			return entryMetrics{}, false
		}
		volume += float64(bar.Volume)
		low = min(low, bar.Low)
		high = max(high, bar.High)
	}
	rsi := chartcalc.CalcRSI14(c)
	slow := ema(c, 50)
	m := entryMetrics{
		price:          last.Close,
		ema20:          ema(c, 20)[n],
		ema50:          slow[n],
		previousEMA50:  slow[n-1],
		atr:            atr14(c),
		rsi:            rsi[len(rsi)-1].Value,
		relativeVolume: float64(last.Volume) / (volume / lookback),
		support:        low,
		resistance:     high,
		bearish:        bearish,
	}
	return m, positive(m.atr) && positive(m.ema20) && positive(m.ema50) && finite(m.rsi)
}

// A market tailwind cannot remove a technical wait. In rising stress a
// sensitive laggard needs a real breakout, not just room below resistance.
func applyMarket(t EntryTiming, m entryMetrics, e Exposure, v Volatility) EntryTiming {
	if t.Action != EntryBuy || v.Close <= 0 || !e.HasBeta || !e.HasRelative {
		return t
	}
	side := e.profileSide()
	switch {
	case v.Close > 25 && v.Change > 0 && side == Offensive && e.Relative20 < 0 && m.price <= m.resistance:
		return watchResistance(m.resistance, "VIX en hausse et retard sur le S&P 500")
	case v.Close > 25 && v.Change < 0 && side == Offensive && e.Relative20 > 0:
		t.Reason += " · Le titre devance le marché et le VIX recule"
	case v.Close < 19 && side == Defensive && e.Relative20 > 0:
		t.Reason += " · Le titre défensif devance le marché"
	}
	return t
}

// Wilder smoothing, seeded with the first 14 true ranges with a prior close.
func atr14(c []chartcalc.Candle) float64 {
	const period = 14
	if len(c) <= period {
		return 0
	}
	var atr float64
	for i := 1; i < len(c); i++ {
		bar, prev := c[i], c[i-1].Close
		tr := max(bar.High, prev) - min(bar.Low, prev)
		if i <= period {
			atr += tr
			if i == period {
				atr /= period
			}
		} else {
			atr += (tr - atr) / period
		}
	}
	return atr
}

func classifyEntry(m entryMetrics) EntryTiming {
	d20 := (m.price - m.ema20) / m.atr
	d50 := (m.price - m.ema50) / m.atr

	// A high RSI alone is not enough to reject a strong trend.
	var heat string
	switch {
	case d20 > 2:
		heat = fmt.Sprintf("Cours à +%.2f ATR de l’EMA20 · RSI %.0f", d20, m.rsi)
	case m.bearish.Weekly:
		heat = "Divergence RSI baissière hebdomadaire"
	case m.bearish.Daily && (d20 >= 1 || m.rsi >= 65):
		heat = fmt.Sprintf("Divergence RSI baissière journalière · RSI %.0f", m.rsi)
	case d20 >= 1 && m.rsi > 75:
		heat = fmt.Sprintf("RSI %.1f · Cours à +%.2f ATR de l’EMA20", m.rsi, d20)
	case d20 >= 1 && d50 >= 3 && m.rsi >= 65:
		heat = fmt.Sprintf("Cours à +%.2f ATR de l’EMA50 · RSI %.0f", d50, m.rsi)
	}
	if heat != "" {
		// Prefer a retest of the fast average. Never project a pullback
		// above the last close or below zero.
		level, name := m.ema20, "EMA20"
		if level >= m.price {
			level, name = m.ema50, "EMA50"
		}
		if level >= m.price {
			level, name = m.support, "Support 20 j"
		}
		t := EntryTiming{Action: WaitPullback, Reason: heat}
		if level < m.price {
			halfWidth := min(0.5*m.atr, (m.price-level)/2, level/2)
			t.LevelName, t.Level = name, level
			t.ZoneLow, t.ZoneHigh = level-halfWidth, level+halfWidth
		}
		return t
	}

	level, name := m.ema20, "EMA20"
	if m.ema50 > level {
		level, name = m.ema50, "EMA50"
	}
	// A moving average still overhead must be reclaimed first.
	if m.price < level {
		return EntryTiming{Action: WatchBreakout, Reason: name + " à reconquérir", Level: level, LevelName: name}
	}
	vol := fmt.Sprintf("Volume %.2f×", m.relativeVolume)
	if m.price > m.resistance {
		if m.relativeVolume < breakoutVolume {
			// Don't round a near miss up to the confirmation threshold.
			if m.relativeVolume >= breakoutVolume-0.005 {
				vol = fmt.Sprintf("Volume < %.1f×", breakoutVolume)
			}
			return watchResistance(m.resistance, "Cassure à confirmer · "+vol)
		}
		return EntryTiming{Action: EntryBuy, Reason: "Cassure confirmée · " + vol, Level: m.resistance, LevelName: "Seuil franchi"}
	}
	if m.resistance-m.price <= m.atr {
		return watchResistance(m.resistance, fmt.Sprintf("Résistance à %.1f %% · %s", 100*(m.resistance/m.price-1), vol))
	}

	// Use the nearest support below the close in a non-breakout setup.
	if m.support > level && m.support <= m.price {
		level, name = m.support, "Support 20 j"
	}
	reason := fmt.Sprintf("Marge avant résistance %.1f ATR · RSI %.0f", (m.resistance-m.price)/m.atr, m.rsi)
	if m.price-level <= 0.5*m.atr {
		reason = "Proche du support · " + vol
	}
	return EntryTiming{Action: EntryBuy, Reason: reason, Level: level, LevelName: name}
}

func watchResistance(level float64, reason string) EntryTiming {
	return EntryTiming{
		Action: WatchBreakout, Reason: reason, Level: level,
		LevelName: "Résistance", MinRelativeVolume: breakoutVolume,
	}
}
