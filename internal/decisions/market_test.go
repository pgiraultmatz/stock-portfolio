package decisions

import (
	"math"
	"testing"
	"time"

	"stock-portfolio/internal/chartcalc"
	"stock-portfolio/internal/models"
)

func TestMarketAlignsFiveSPYSessionsAcrossThanksgiving(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	spy := Series{Timezone: "America/New_York"}
	vix := Series{Timezone: "America/Chicago"}
	for i, day := range []int{20, 23, 24, 25, 26, 27, 30} {
		if day != 26 {
			spy.Candles = append(spy.Candles, chartcalc.Candle{Time: time.Date(2026, 11, day, 14, 30, 0, 0, time.UTC).Unix(), Close: 100})
		}
		vix.Candles = append(vix.Candles, chartcalc.Candle{Time: time.Date(2026, 11, day, 8, 0, 0, 0, time.UTC).Unix(), Close: 33 - float64(i)})
	}
	m := NewMarket(spy, vix, now)
	if m.VIX.Date != "2026-11-30" || m.VIX.Close != 27 || m.VIX.Change != -6 {
		t.Fatal(m.VIX)
	}
	if NewMarket(spy, vix, now.AddDate(0, 0, 7)).VIX.Close != 0 {
		t.Fatal("stale quotes")
	}
	vix.Candles = vix.Candles[1:]
	if NewMarket(spy, vix, now).VIX.Close != 0 {
		t.Fatal("missing base date")
	}
}

func pairedSeries(beta float64) (Series, Series) {
	x := Series{Timezone: "America/New_York"}
	y := Series{Timezone: x.Timezone}
	p, q := 100., 100.
	for i := 0; i < 130; i++ {
		v := float64(i%5-2) / 100
		p *= 1 + v
		q *= 1 + beta*v - 0.002
		at := testNow.AddDate(0, 0, i-130).Unix()
		x.Candles = append(x.Candles, chartcalc.Candle{Time: at, Close: p})
		y.Candles = append(y.Candles, chartcalc.Candle{Time: at, Close: q})
	}
	return x, y
}

func TestMatchedBetaAndExposure(t *testing.T) {
	x, y := pairedSeries(1.5)
	m := NewMarket(x, Series{}, testNow)
	y.Candles = append(y.Candles[:50], y.Candles[51:]...)
	profile := &models.CompanyProfile{Sector: "Technology", Industry: "Semiconductors", CollectedAt: testNow}
	e := m.Exposure("NVDA", "EQUITY", profile, y, testNow)
	if e.Sector != "Semi-conducteurs" || e.Profile != "Très offensif" || !e.HasBeta || math.Abs(e.Beta-1.5) > 1e-9 || !e.HasRelative || e.Relative20 >= 0 {
		t.Fatalf("%+v", e)
	}
	if z := m.Exposure("QQQ", "ETF", profile, y, testNow); z.Sector != "Nasdaq 100" || z.Profile != "Offensif" {
		t.Fatal(z)
	}
	if z := m.Exposure("XLP", "ETF", nil, y, testNow); z.Profile != "Neutre" {
		t.Fatal(z)
	}
	_, low := pairedSeries(.55)
	if z := m.Exposure("KO", "EQUITY", &models.CompanyProfile{Sector: "Consumer Defensive", CollectedAt: testNow}, low, testNow); z.Profile != "Très défensif" {
		t.Fatal(z)
	}
	if z := m.Exposure("XLV", "ETF", nil, low, testNow); z.Profile != "Très défensif" {
		t.Fatal(z)
	}
	if z := m.Exposure("BIO", "EQUITY", &models.CompanyProfile{Sector: "Healthcare", Industry: "Biotechnology", CollectedAt: testNow}, y, testNow); z.Profile != "Très offensif" {
		t.Fatal(z)
	}
	y.Candles = y.Candles[len(y.Candles)-60:]
	if m.compare(y, testNow).HasBeta {
		t.Fatal("short history")
	}
	y.Candles = y.Candles[:len(y.Candles)-1]
	if m.compare(y, testNow).HasRelative {
		t.Fatal("stale ticker")
	}
	for i := range x.Candles {
		x.Candles[i].Close = 100
	}
	if NewMarket(x, Series{}, testNow).compare(low, testNow).HasBeta {
		t.Fatal("flat benchmark")
	}
}

func TestMarketOnlyRestrictsUnconfirmedBuys(t *testing.T) {
	e := Exposure{Profile: "Offensif", HasBeta: true, HasRelative: true, Beta: 1.3, Relative20: -3}
	v := Volatility{Close: 27, Change: 7}
	m := entryMetrics{price: 100, resistance: 106}
	buy := EntryTiming{Action: EntryBuy}
	got := applyMarket(buy, m, e, v)
	if got.Action != WatchBreakout || got.Level != 106 || got.MinRelativeVolume != 1.5 {
		t.Fatal(got)
	}
	if applyMarket(buy, m, e, Volatility{}) != buy || applyMarket(buy, m, Exposure{}, v) != buy {
		t.Fatal("missing inputs changed buy")
	}
	m.price = 107
	if applyMarket(buy, m, e, v) != buy {
		t.Fatal("confirmed breakout blocked")
	}
	v.Change = -8
	e.Relative20 = 2
	if got := applyMarket(buy, m, e, v); got.Action != EntryBuy || got.Reason == "" {
		t.Fatal(got)
	}
	for _, a := range []string{WaitPullback, WatchBreakout, ""} {
		timing := EntryTiming{Action: a}
		if applyMarket(timing, m, e, v) != timing {
			t.Fatal("market overrode a safeguard")
		}
	}
}
