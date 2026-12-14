package decisions

import (
	"math"
	"strings"
	"testing"
	"time"

	"stock-portfolio/internal/chartcalc"
)

func TestATR14IncludesGapsAndUsesWilderSmoothing(t *testing.T) {
	c := make([]chartcalc.Candle, 16)
	for i := range c {
		c[i] = chartcalc.Candle{Close: 100, High: 101, Low: 99}
	}
	// 13 ranges of 2, then an up gap (range 16), then a down gap (range 17).
	c[14] = chartcalc.Candle{Close: 115, High: 116, Low: 114}
	c[15] = chartcalc.Candle{Close: 99, High: 100, Low: 98}
	if atr14(c[:14]) != 0 || atr14(c[:15]) != 3 || atr14(c) != 4 {
		t.Fatalf("unexpected ATR seed or smoothing: %v, %v, %v", atr14(c[:14]), atr14(c[:15]), atr14(c))
	}
}

func entrySeries() Series {
	d := fixture().Daily
	for i := range d.Candles {
		b := &d.Candles[i]
		b.High, b.Low, b.Open, b.Close, b.Volume = 101, 99, 100, 100, 1000
	}
	// Immediately outside the 20 prior sessions.
	c := d.Candles
	c[len(c)-22].High, c[len(c)-22].Volume = 115, 100000
	last := &c[len(c)-1]
	last.High, last.Close, last.Volume = 103, 101.25, 1500
	return d
}

func TestEntryBreakoutRequiresCloseAndRelativeVolume(t *testing.T) {
	for _, tc := range []struct {
		close  float64
		volume int64
		want   string
	}{
		{101, 2000, WatchBreakout}, // intraday high alone never qualifies
		{101.25, 1499, WatchBreakout},
		{101.25, 1500, EntryBuy},
	} {
		d := entrySeries()
		last := &d.Candles[len(d.Candles)-1]
		last.Close, last.Volume = tc.close, tc.volume
		got := AssessEntry(d, testNow, BearishDivergences{})
		if got.Action != tc.want || got.Level != 101 {
			t.Errorf("close %v, volume %d: %+v", tc.close, tc.volume, got)
		}
		if tc.volume == 1499 && strings.Contains(got.Reason, "1.50×") {
			t.Errorf("unconfirmed volume rounded up: %s", got.Reason)
		}
	}
}

func TestEntryRequiresCompleteDailyData(t *testing.T) {
	for name, mutate := range map[string]func(*Series){
		"empty":                   func(d *Series) { d.Candles = nil },
		"old":                     func(d *Series) { d.Candles = d.Candles[:70] },
		"bad bar":                 func(d *Series) { d.Candles[12].High = math.NaN() },
		"unknown timezone":        func(d *Series) { d.Timezone = "" },
		"missing last volume":     func(d *Series) { d.Candles[len(d.Candles)-1].Volume = 0 },
		"missing baseline volume": func(d *Series) { d.Candles[len(d.Candles)-21].Volume = 0 },
		"zero ATR": func(d *Series) {
			for i := range d.Candles {
				b := &d.Candles[i]
				b.High, b.Low, b.Close = 100, 100, 100
			}
		},
		"in session": func(d *Series) {
			d.Candles[len(d.Candles)-1].Time = testNow.Add(-time.Hour).Unix()
			d.SessionEnd = testNow.Add(time.Hour)
		},
	} {
		t.Run(name, func(t *testing.T) {
			d := entrySeries()
			mutate(&d)
			if got := AssessEntry(d, testNow, BearishDivergences{}); got != (EntryTiming{}) {
				t.Errorf("expected unavailable, got %+v", got)
			}
		})
	}
	d := entrySeries()
	d.Candles[len(d.Candles)-1].Time = testNow.Add(-time.Hour).Unix()
	d.SessionEnd = testNow
	if got := AssessEntry(d, testNow, BearishDivergences{}); got.Action != EntryBuy {
		t.Fatalf("at close: %+v", got)
	}
}

func TestEntryPriorityAndLevels(t *testing.T) {
	base := entryMetrics{price: 100, ema20: 99, ema50: 96, atr: 2, rsi: 60, support: 90, resistance: 105, relativeVolume: 1.8}
	for _, tc := range []struct {
		name   string
		set    func(*entryMetrics)
		want   string
		level  float64
		reason string
	}{
		{"high RSI alone", func(m *entryMetrics) { m.rsi = 80 }, EntryBuy, 99, "support"},
		{"20-day floor", func(m *entryMetrics) { m.support = 99.5 }, EntryBuy, 99.5, "support"},
		{"near resistance", func(m *entryMetrics) { m.resistance = 102 }, WatchBreakout, 102, "Résistance"},
		{"reclaim EMA50", func(m *entryMetrics) { m.ema50 = 103 }, WatchBreakout, 103, "EMA50"},
		{"exactly two ATR", func(m *entryMetrics) { m.ema20 = 96 }, EntryBuy, 96, "résistance"},
		{"extended despite breakout", func(m *entryMetrics) { m.ema20 = 95; m.resistance = 99 }, WaitPullback, 95, "EMA20"},
		{"overheated", func(m *entryMetrics) { m.ema20 = 98; m.rsi = 76 }, WaitPullback, 98, "RSI"},
		{"extended from EMA50", func(m *entryMetrics) { m.ema20 = 98; m.ema50 = 94; m.rsi = 65 }, WaitPullback, 98, "EMA50"},
		{"daily divergence and hot RSI", func(m *entryMetrics) { m.bearish.Daily = true; m.rsi = 66 }, WaitPullback, 99, "journalière"},
		{"weekly before breakout", func(m *entryMetrics) { m.bearish.Weekly = true; m.resistance = 101 }, WaitPullback, 99, "hebdomadaire"},
		{"fallback EMA50", func(m *entryMetrics) { m.bearish.Weekly = true; m.ema20 = 101 }, WaitPullback, 96, "hebdomadaire"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := base
			tc.set(&m)
			got := classifyEntry(m)
			if got.Action != tc.want || got.Level != tc.level || !strings.Contains(got.Reason, tc.reason) {
				t.Fatalf("got %+v", got)
			}
			if got.LevelName == "Résistance" && got.MinRelativeVolume != 1.5 || got.LevelName != "Résistance" && got.MinRelativeVolume != 0 {
				t.Fatalf("incorrect volume requirement: %+v", got)
			}
			if got.Action == WaitPullback && !(0 < got.ZoneLow && got.ZoneLow < got.Level && got.Level < got.ZoneHigh && got.ZoneHigh < m.price && got.ZoneHigh-got.ZoneLow <= m.atr) {
				t.Fatalf("invalid pullback zone: %+v", got)
			}
		})
	}
}
