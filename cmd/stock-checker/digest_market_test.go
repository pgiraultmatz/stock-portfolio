package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"stock-portfolio/internal/chartcalc"
	"stock-portfolio/internal/config"
	"stock-portfolio/internal/decisions"
	"stock-portfolio/internal/models"
	"stock-portfolio/internal/technicalalerts"
)

func TestDigestProfilesCacheAndExpiry(t *testing.T) {
	now := time.Now()
	var results []*models.StockResult
	for _, s := range []string{"FRESH", "OLD", "NEW", "ETF"} {
		r := &models.StockResult{Stock: models.Stock{Ticker: s}, Evaluation: &models.Evaluation{QuoteType: "EQUITY", Signal: "HOLD", Eligible: true}}
		switch s {
		case "FRESH":
			r.CompanyProfile = &models.CompanyProfile{CollectedAt: now.Add(-29 * 24 * time.Hour), Sector: "Technology"}
		case "OLD":
			r.CompanyProfile = &models.CompanyProfile{CollectedAt: now.Add(-30 * 24 * time.Hour), Sector: "Energy"}
		case "NEW":
			r.Evaluation.Signal = "BUY"
		case "ETF":
			r.Evaluation.QuoteType = "ETF"
		}
		results = append(results, r)
	}
	var fetched []string
	profiles := digestProfiles(context.Background(), results, 1, now, func(ctx context.Context, ticker string) (*models.CompanyProfile, error) {
		fetched = append(fetched, ticker)
		if ticker == "OLD" {
			return nil, context.DeadlineExceeded
		}
		return &models.CompanyProfile{Sector: "Utilities", CollectedAt: now}, nil
	}, slog.Default())
	if len(fetched) != 2 || fetched[0] != "NEW" || fetched[1] != "OLD" || len(profiles) != 2 || profiles["NEW"].Sector != "Utilities" || profiles["FRESH"].Sector != "Technology" {
		t.Fatal(fetched, profiles)
	}
}

func TestDigestMarketReusesSeriesAndIsolatesBenchmarkFailures(t *testing.T) {
	now := time.Date(2026, 11, 4, 12, 0, 0, 0, time.UTC)
	var stamps []int64
	var prices []float64
	base := technicalalerts.Series{Timezone: "America/New_York"}
	for i := 21; i > 0; i-- {
		ts := now.AddDate(0, 0, -i).Unix()
		base.Candles = append(base.Candles, chartcalc.Candle{Time: ts, Close: 100})
		prices = append(prices, 100)
		stamps = append(stamps, ts)
	}
	snapshot := decisionSnapshot{Daily: map[string]technicalalerts.Series{"SPY": base, "XLP": base, "XLI": base}}
	for _, fail := range []string{"SOXX", "XLY"} {
		t.Run(fail, func(t *testing.T) {
			var mu sync.Mutex
			calls := map[string]int{}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				ticker := r.URL.Path[1:]
				mu.Lock()
				calls[ticker]++
				mu.Unlock()
				if ticker == fail {
					http.Error(w, "offline", 503)
					return
				}
				q := map[string][]float64{"open": prices, "high": prices, "low": prices, "close": prices}
				meta := map[string]string{"symbol": ticker, "exchangeTimezoneName": "America/New_York"}
				result := map[string]any{"timestamp": stamps, "meta": meta, "indicators": map[string]any{"quote": []any{q}}}
				json.NewEncoder(w).Encode(map[string]any{"chart": map[string]any{"result": []any{result}}})
			}))
			defer server.Close()
			client := technicalalerts.NewClient(config.YahooAPIConfig{BaseURL: server.URL})
			m, r := digestMarket(context.Background(), snapshot, client, now, slog.Default())
			if len(snapshot.Daily) != 3 || m.VIX.Close != 100 || (r.State == decisions.RotationUnavailable) != (fail == "XLY") {
				t.Fatal(m.VIX, r)
			}
			mu.Lock()
			defer mu.Unlock()
			if len(calls) != 6 {
				t.Fatal(calls)
			}
			for _, ticker := range []string{"^VIX", "XLV", "XLU", "XLK", "XLY", "SOXX"} {
				if calls[ticker] != 1 {
					t.Fatal(calls)
				}
			}
		})
	}
}
