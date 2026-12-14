package decisions

import (
	"math"
	"strings"
	"testing"
	"time"
)

func TestExitIndependentFromEntry(t *testing.T) {
	m := exitMetrics{entryMetrics: entryMetrics{price: 117.58, ema20: 106.95, ema50: 105.72, atr: 4.59, rsi: 66, support: 90, relativeVolume: 1.2, bearish: BearishDivergences{Weekly: true}}, previousClose: 116}
	if classifyEntry(m.entryMetrics).Action != WaitPullback {
		t.Fatal("expected a wait on an extended price")
	}
	m.weakMACD, m.fadingVolume = true, true
	x := classifyExit(m, Exposure{}, Volatility{})
	if x.Action != Monitor || !strings.Contains(x.Reason, "+2.32 ATR") || !strings.Contains(x.Reason, "hebdomadaire") {
		t.Fatal(x)
	}
	m.previousClose = 121
	m.relativeVolume = 1.499
	if classifyExit(m, Exposure{}, Volatility{}).Action != Monitor {
		t.Fatal("unconfirmed volume")
	}
	m.relativeVolume = 1.5
	if x := classifyExit(m, Exposure{}, Volatility{}); x.Action != Trim || !strings.Contains(x.Reason, "1.50×") {
		t.Fatal(x)
	}
}

func TestExitConfirmation(t *testing.T) {
	base := exitMetrics{entryMetrics: entryMetrics{price: 100, ema20: 102, ema50: 101, previousEMA50: 101, atr: 2, rsi: 45, support: 97, relativeVolume: 1}, previousClose: 100, weakMACD: true}
	for _, tc := range []struct {
		name   string
		change func(*exitMetrics)
		want   string
	}{
		{"first close", func(m *exitMetrics) { m.previousClose = 101 }, Monitor},
		{"two closes", func(m *exitMetrics) {}, Reduce},
		{"first close high volume breakdown", func(m *exitMetrics) { m.previousClose = 102; m.support = 101; m.relativeVolume = 1.5 }, Reduce},
		{"support failure", func(m *exitMetrics) { m.previousClose = 100.7; m.support = 100.5 }, Exit},
		{"bearish alignment", func(m *exitMetrics) { m.ema20 = 100.5 }, Exit},
		{"missing momentum confirmation", func(m *exitMetrics) { m.ema20 = 100.5; m.weakMACD = false }, Monitor},
		{"rsi improving", func(m *exitMetrics) { m.ema20 = 100.5; m.rsi = 46 }, Reduce},
		{"no extension on distribution", func(m *exitMetrics) { m.ema20 = 99; m.ema50 = 98; m.relativeVolume = 2; m.previousClose = 101 }, Monitor},
		{"volume fading with MACD", func(m *exitMetrics) { m.ema20 = 99; m.ema50 = 98; m.fadingVolume = true }, Monitor},
		{"RSI alone", func(m *exitMetrics) { m.ema20 = 99; m.ema50 = 98; m.rsi = 83 }, ExitHold},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := base
			tc.change(&m)
			if got := classifyExit(m, Exposure{}, Volatility{}); got.Action != tc.want || got.Reason == "" {
				t.Fatal(got)
			}
		})
	}
}

func TestExitMarketContextRequiresLocalWeakness(t *testing.T) {
	m := exitMetrics{entryMetrics: entryMetrics{price: 100, ema20: 99, ema50: 97, atr: 2, rsi: 51}, previousClose: 99}
	e := Exposure{HasBeta: true, Profile: "Offensif", HasRelative5: true, Relative5: -1}
	v := Volatility{Close: 27, Change: 2}
	if classifyExit(m, e, v).Action != ExitHold {
		t.Fatal("VIX alone")
	}
	m.weakMACD = true
	if got := classifyExit(m, e, v); got.Action != Monitor || !strings.Contains(got.Reason, "VIX") {
		t.Fatal(got)
	}
	e.HasRelative5 = false
	if classifyExit(m, e, v).Action != ExitHold {
		t.Fatal("missing comparison treated as underperformance")
	}
	e.HasRelative5 = true
	e.Profile = "Défensif"
	if classifyExit(m, e, v).Action != ExitHold {
		t.Fatal("defensive stock penalized")
	}
}

func TestExitUsesOnlyValidClosedBars(t *testing.T) {
	for name, mutate := range map[string]func(*Series){
		"empty":          func(d *Series) { d.Candles = nil },
		"future":         func(d *Series) { d.Candles[len(d.Candles)-1].Time = testNow.Add(time.Hour).Unix() },
		"invalid bar":    func(d *Series) { d.Candles[0].Close = math.NaN() },
		"missing volume": func(d *Series) { d.Candles[len(d.Candles)-21].Volume = 0 },
		"intraday": func(d *Series) {
			d.Candles[len(d.Candles)-1].Time = testNow.Add(-time.Hour).Unix()
			d.SessionEnd = testNow.Add(time.Hour)
		},
	} {
		t.Run(name, func(t *testing.T) {
			d := entrySeries()
			mutate(&d)
			if x := AssessExit(d, testNow, BearishDivergences{}, Exposure{}, Volatility{}); x != (ExitTiming{}) {
				t.Fatal(x)
			}
		})
	}
	d := entrySeries()
	c := d.Candles
	c[len(c)-1].Low = 85
	if x := AssessExit(d, testNow, BearishDivergences{}, Exposure{}, Volatility{}); x.Action != ExitHold || x.Support != 99 || x.Price != 101.25 {
		t.Fatal(x)
	}
}
