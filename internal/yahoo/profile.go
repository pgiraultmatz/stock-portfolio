package yahoo

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"stock-portfolio/internal/models"
)

// GetCompanyProfile uses the same search as the watchlist. Results also contain
// fuzzy matches and other listings, so never use the first hit by default.
func (c *Client) GetCompanyProfile(ctx context.Context, ticker string) (*models.CompanyProfile, error) {
	endpoint := "https://query1.finance.yahoo.com/v1/finance/search?q=" + url.QueryEscape(ticker) + "&quotesCount=8&newsCount=0&listsCount=0"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", c.config.UserAgent)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("profile search: HTTP %d", resp.StatusCode)
	}
	var payload struct {
		Quotes []struct{ Symbol, QuoteType, Sector, Industry string }
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, err
	}
	for _, q := range payload.Quotes {
		if q.QuoteType == "EQUITY" && strings.EqualFold(q.Symbol, ticker) && strings.TrimSpace(q.Sector) != "" {
			return &models.CompanyProfile{
				Sector: strings.TrimSpace(q.Sector), Industry: strings.TrimSpace(q.Industry), CollectedAt: time.Now().UTC(),
			}, nil
		}
	}
	return nil, fmt.Errorf("no sector for exact equity match")
}
