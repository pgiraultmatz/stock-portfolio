package main

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"stock-portfolio/internal/decisions"
	"stock-portfolio/internal/models"
	"stock-portfolio/internal/technicalalerts"
)

// Benchmark requests happen once after the coverage check. They are never
// inserted into the watchlist or counted towards its coverage or ranking.
func digestMarket(ctx context.Context, snapshot decisionSnapshot, client *technicalalerts.Client, now time.Time, logger *slog.Logger) (decisions.Market, decisions.Rotation) {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	tickers := append([]string{"SPY", "^VIX"}, decisions.RotationFunds()...)
	series := make([]decisions.Series, len(tickers))
	jobs := make(chan int, len(tickers))
	for i, ticker := range tickers {
		if s := snapshot.Daily[ticker]; len(s.Candles) > 0 {
			series[i] = decisionSeries(s)
		} else {
			jobs <- i
		}
	}
	close(jobs)
	var wg sync.WaitGroup
	for range min(4, len(jobs)) {
		wg.Go(func() {
			for i := range jobs {
				s, err := client.FetchSeries(ctx, tickers[i], technicalalerts.Daily)
				if err != nil {
					logger.Warn("digest benchmark unavailable", "ticker", tickers[i], "error", err)
					continue
				}
				series[i] = decisionSeries(s)
			}
		})
	}
	wg.Wait()
	histories := make(map[string]decisions.Series, len(tickers))
	for i, ticker := range tickers {
		histories[ticker] = series[i]
	}
	market := decisions.NewMarket(histories["SPY"], histories["^VIX"], now)
	return market, market.Rotation(histories, now)
}

type profileLookup func(context.Context, string) (*models.CompanyProfile, error)

// Use a separate time budget so cold caches and Yahoo outages don't block
// the report. Process buy candidates and holdings before other equities.
func digestProfiles(ctx context.Context, results []*models.StockResult, concurrency int, now time.Time, lookup profileLookup, logger *slog.Logger) map[string]*models.CompanyProfile {
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	profiles := make(map[string]*models.CompanyProfile)
	var buys, held, others []string
	for _, r := range results {
		e := r.Evaluation
		if e.QuoteType != "EQUITY" {
			continue
		}
		t := r.Stock.Ticker
		if r.CompanyProfile.Fresh(now) {
			profiles[t] = r.CompanyProfile
		} else if e.Eligible && (e.Signal == "BUY" || e.Signal == "STRONG BUY") {
			buys = append(buys, t)
		} else if r.Stock.IsInPortfolio() {
			held = append(held, t)
		} else {
			others = append(others, t)
		}
	}
	jobs := make(chan string, len(buys)+len(held)+len(others))
	for _, t := range append(append(buys, held...), others...) {
		jobs <- t
	}
	close(jobs)
	var mu sync.Mutex
	var wg sync.WaitGroup
	for range min(max(1, concurrency), 4, cap(jobs)) {
		wg.Go(func() {
			for t := range jobs {
				if ctx.Err() != nil {
					return
				}
				requestCtx, done := context.WithTimeout(ctx, 4*time.Second)
				p, err := lookup(requestCtx, t)
				done()
				if err != nil || p == nil {
					logger.Debug("company profile unavailable", "ticker", t, "error", err)
					continue
				}
				mu.Lock()
				profiles[t] = p
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	logger.Info("digest equity profiles", "available", len(profiles), "refresh_requested", cap(jobs))
	return profiles
}
