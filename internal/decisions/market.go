package decisions

import (
	"strings"
	"time"

	"stock-portfolio/internal/models"
)

// Volatility uses the same thresholds as the daily report. Change is in VIX
// points over five SPY sessions, excluding any extra index-only holidays.
type Volatility struct {
	Date          string
	Close, Change float64
}

func (v Volatility) Label() string {
	switch {
	case v.Close <= 0:
		return "Indisponible"
	case v.Close < 19:
		return "Volatilité contenue"
	case v.Close <= 25:
		return "Volatilité modérée"
	case v.Change < 0:
		return "Volatilité élevée en baisse"
	case v.Change > 0:
		return "Volatilité élevée en hausse"
	default:
		return "Volatilité élevée stable"
	}
}

// Exposure summarizes a listing, independently of personal watchlist categories.
// Missing or misaligned market data must not count as a zero beta or return.
type Exposure struct {
	Sector, Profile, SectorETF         string
	Beta, Relative5, Relative20        float64
	HasBeta, HasRelative5, HasRelative bool
}

type Market struct {
	VIX      Volatility
	sessions []string
	spy      map[string]float64
}

func usCloses(s Series, now time.Time, limit int) ([]string, map[string]float64) {
	if (s.Timezone != "America/New_York" && s.Timezone != "America/Chicago") || len(s.Candles) == 0 {
		return nil, nil
	}
	loc, err := time.LoadLocation(s.Timezone)
	if err != nil {
		return nil, nil
	}
	c := s.Candles
	if provisional(s, now, false) {
		c = c[:len(c)-1]
	}
	if len(c) == 0 || time.Unix(c[len(c)-1].Time, 0).Before(now.AddDate(0, 0, -4)) {
		return nil, nil
	}
	c = c[max(0, len(c)-limit):]
	dates := make([]string, 0, len(c))
	prices := make(map[string]float64, len(c))
	for _, b := range c {
		at := time.Unix(b.Time, 0).In(loc)
		date := at.Format(time.DateOnly)
		if !positive(b.Close) || at.After(now) || (len(dates) > 0 && date <= dates[len(dates)-1]) {
			return nil, nil
		}
		dates = append(dates, date)
		prices[date] = b.Close
	}
	return dates, prices
}

func NewMarket(spy, vix Series, now time.Time) Market {
	days, prices := usCloses(spy, now, 127)
	m := Market{sessions: days, spy: prices}
	if len(days) < 6 {
		return m
	}
	_, v := usCloses(vix, now, 12)
	today, base := days[len(days)-1], days[len(days)-6]
	if v[today] > 0 && v[base] > 0 {
		m.VIX = Volatility{Date: today, Close: v[today], Change: v[today] - v[base]}
	}
	return m
}

// Match both endpoints of every return. A missing stock session must never
// be compared to a one-day index move using a multi-day stock move.
func (m Market) compare(s Series, now time.Time) Exposure {
	var e Exposure
	d := m.sessions
	if len(d) < 21 {
		return e
	}
	dates, p := usCloses(s, now, 127)
	last := d[len(d)-1]
	if len(dates) == 0 || dates[len(dates)-1] != last {
		return e
	}
	relative := func(n int) (float64, bool) {
		base := d[len(d)-1-n]
		if p[base] <= 0 {
			return 0, false
		}
		diff := 100 * (p[last]/p[base] - m.spy[last]/m.spy[base])
		return diff, finite(diff)
	}
	e.Relative5, e.HasRelative5 = relative(5)
	e.Relative20, e.HasRelative = relative(20)
	var meanX, meanY, covariance, variance float64
	n := 0
	for i := 1; i < len(d); i++ {
		a, b := d[i-1], d[i]
		if p[a] <= 0 || p[b] <= 0 {
			continue
		}
		x, y := m.spy[b]/m.spy[a]-1, p[b]/p[a]-1
		n++
		dx := x - meanX
		meanX += dx / float64(n)
		meanY += (y - meanY) / float64(n)
		covariance += dx * (y - meanY)
		variance += dx * (x - meanX)
	}
	if n >= 60 && variance > 1e-12 {
		e.Beta = covariance / variance
		e.HasBeta = finite(e.Beta)
	}
	return e
}

// Sector is one vote, realized sensitivity is another. An industry can
// override a broad classification (e.g. biotech within health care).
func equityExposure(p *models.CompanyProfile, now time.Time) (string, string, int) {
	if !p.Fresh(now) {
		return "", "", 0
	}
	switch strings.ToLower(p.Industry) {
	case "semiconductors", "semiconductor equipment & materials":
		return "Semi-conducteurs", "XLK", 1
	case "biotechnology":
		return "Biotechnologies", "XLV", 1
	case "internet content & information":
		return "Communication numérique", "", 1
	case "internet retail":
		return "Commerce en ligne", "XLY", 1
	case "telecom services":
		return "Télécommunications", "", -1
	}
	switch strings.ToLower(p.Sector) {
	case "technology", "information technology":
		return "Technologie", "XLK", 1
	case "consumer cyclical", "consumer discretionary":
		return "Consommation discrétionnaire", "XLY", 1
	case "industrials":
		return "Industrie", "XLI", 1
	case "consumer defensive", "consumer staples":
		return "Consommation courante", "XLP", -1
	case "utilities":
		return "Services publics", "XLU", -1
	case "healthcare", "health care":
		return "Santé", "XLV", -1
	case "financial services", "financials":
		return "Finance", "", 0
	case "communication services":
		return "Communication", "", 0
	case "energy":
		return "Énergie", "", 0
	case "basic materials", "materials":
		return "Matériaux", "", 0
	case "real estate":
		return "Immobilier", "", 0
	}
	return "", "", 0
}

func (m Market) Exposure(ticker, kind string, p *models.CompanyProfile, s Series, now time.Time) Exposure {
	e := m.compare(s, now)
	var vote int
	switch kind {
	case "EQUITY":
		e.Sector, e.SectorETF, vote = equityExposure(p, now)
	case "ETF":
		e.Sector = models.ETFLabel(ticker)
		switch ticker {
		case "XLK", "XLY", "XLI", "SOXX", "DRAM":
			vote = 1
		case "XLV", "XLP", "XLU", "WHEA.SW":
			vote = -1
		}
	default:
		return Exposure{}
	}
	if !e.HasBeta && e.Sector == "" {
		return e
	}
	if e.HasBeta {
		switch {
		case e.Beta >= 1.2:
			vote++
		case e.Beta <= 0.8:
			vote--
		}
	}
	e.Profile = [...]string{"Très défensif", "Défensif", "Neutre", "Offensif", "Très offensif"}[vote+2]
	return e
}
