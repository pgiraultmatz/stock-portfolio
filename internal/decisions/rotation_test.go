package decisions

import (
	"math"
	"testing"
	"time"

	"stock-portfolio/internal/chartcalc"
	"stock-portfolio/internal/models"
)

func TestRotationStates(t *testing.T) {
	for _, tc := range []struct {
		level, change  float64
		recent, longer Leadership
		want           RotationState
	}{
		{15, -2, NoLeader, Defensive, Calm},
		{18, 1, Offensive, Offensive, Calm},
		{18, -2, Defensive, NoLeader, DefensiveWatch},
		{18, 2, Defensive, Offensive, DefensiveWatch},
		{18, 2, Defensive, Defensive, DefensiveConfirmed},
		{19, 2, Defensive, Defensive, Intermediate},
		{25, -3, Offensive, Offensive, Intermediate},
		{26, 0, Offensive, Offensive, Caution},
		{28, 3, Defensive, Defensive, Caution},
		{27, -4, NoLeader, Offensive, ReboundWatch},
		{27, -4, Offensive, Defensive, ReboundWatch},
		{27, -4, Offensive, Offensive, OffensiveConfirmed},
	} {
		got := rotationState(Volatility{Close: tc.level, Change: tc.change}, tc.recent, tc.longer)
		if got != tc.want {
			t.Errorf("%+v got %d", tc, got)
		}
	}
}

// SPY gains 1% and 2%. Build prices for the specified excess returns.
func rotationSeries(five, twenty float64) Series {
	s := Series{Timezone: "America/New_York"}
	for n := 20; n >= 0; n-- {
		price := 100.
		switch n {
		case 5:
			price = 100 / (1.01 + five/100)
		case 20:
			price = 100 / (1.02 + twenty/100)
		}
		s.Candles = append(s.Candles, chartcalc.Candle{Time: testNow.AddDate(0, 0, -1-n).Unix(), Close: price})
	}
	return s
}

func TestRotationRequiresBreadthAndRelativeLeadership(t *testing.T) {
	vix := rotationSeries(0, 0)
	vix.Candles[20].Close = 15
	m := NewMarket(rotationSeries(0, 0), vix, testNow)
	s := map[string]Series{
		"XLP": rotationSeries(3, 4), "XLV": rotationSeries(1, 2), "XLU": rotationSeries(-1, -1),
		"XLK": rotationSeries(-1, -2), "XLY": rotationSeries(1, 1), "XLI": rotationSeries(-1, -1),
		"SOXX": rotationSeries(50, 80),
	}
	get := func() Rotation { return m.Rotation(s, testNow) }
	r := get()
	if r.State != DefensiveConfirmed || len(r.Leaders) != 2 || r.Leaders[0].Ticker != "XLP" || math.Abs(r.Leaders[0].Relative5-3) > 1e-8 || math.Abs(r.Leaders[0].Relative20-4) > 1e-8 || r.SOXX == nil {
		t.Fatalf("%+v", r)
	}
	for _, tc := range []struct {
		sector string
		want   bool
	}{{"Consumer Defensive", true}, {"Healthcare", true}, {"Utilities", false}, {"Technology", false}, {"", false}} {
		p := &models.CompanyProfile{Sector: tc.sector, CollectedAt: testNow}
		e := m.Exposure("TEST", "EQUITY", p, rotationSeries(1, 2), testNow)
		if r.Matches(e) != tc.want {
			t.Errorf("unexpected match for %+v", e)
		}
	}
	delete(s, "SOXX")
	if get().State != r.State || get().SOXX != nil {
		t.Fatal("SOXX affected the baskets")
	}
	s["XLV"] = rotationSeries(1, -2)
	if get().State != DefensiveWatch {
		t.Fatal("20-session confirmation lost")
	}
	s["XLV"] = rotationSeries(-1, -2)
	if get().State != Calm {
		t.Fatal("one outperformer cannot drive rotation")
	}
	s["XLV"] = rotationSeries(1, 2)
	s["XLY"] = rotationSeries(12, 10)
	if get().Leader != NoLeader {
		t.Fatal("defensive basket trails and only one offensive ETF beats SPY")
	}
	s["XLI"] = rotationSeries(2, 3)
	m.VIX = Volatility{Date: m.VIX.Date, Close: 28, Change: -4}
	if get().State != OffensiveConfirmed {
		t.Fatal("failed switch to offensive")
	}
	delete(s, "XLI")
	if get().State != RotationUnavailable {
		t.Fatal("incomplete offensive basket")
	}
}

func TestRotationRequiresMatchingCompletedSessions(t *testing.T) {
	m := NewMarket(rotationSeries(0, 0), rotationSeries(1, 2), testNow)
	s := map[string]Series{}
	for _, ticker := range RotationFunds() {
		s[ticker] = rotationSeries(1, 2)
	}
	if m.Rotation(s, testNow).Leader != NoLeader {
		t.Fatal("tie classified as a rotation")
	}
	for _, i := range []int{0, 15, 20} {
		bad := rotationSeries(1, 2)
		bad.Candles = append(bad.Candles[:i], bad.Candles[i+1:]...)
		s["XLP"] = bad
		if m.Rotation(s, testNow).State != RotationUnavailable {
			t.Errorf("missing endpoint %d", i)
		}
	}
	current := rotationSeries(1, 2)
	current.Candles = append(current.Candles, chartcalc.Candle{Time: testNow.Add(-time.Hour).Unix(), Close: 1})
	current.SessionEnd = testNow.Add(time.Hour)
	s["XLP"] = current
	if got := m.Rotation(s, testNow); got.State == RotationUnavailable || got.Leader != NoLeader {
		t.Errorf("unfinished day used: %+v", got)
	}
	m.VIX = Volatility{}
	if m.Rotation(s, testNow).State != RotationUnavailable {
		t.Fatal("missing VIX")
	}
}
