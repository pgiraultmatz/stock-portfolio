package yahoo

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"stock-portfolio/internal/config"
)

func TestProfileNeedsExactEquity(t *testing.T) {
	c := NewClient(config.YahooAPIConfig{})
	c.httpClient.Transport = valuationTransport(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"quotes":[{"symbol":"AAA.PA","sector":"Other","quoteType":"EQUITY"},{"symbol":"BBB","sector":"Technology","quoteType":"ETF"},{"symbol":"AAA","sector":" Technology ","industry":"Semiconductors","quoteType":"EQUITY"}]}`))}, nil
	})
	p, err := c.GetCompanyProfile(context.Background(), "AAA")
	if err != nil || p.Sector != "Technology" || p.Industry != "Semiconductors" || !p.Fresh(time.Now()) {
		t.Fatal(p, err)
	}
	for _, ticker := range []string{"BBB", "AA"} {
		if _, err := c.GetCompanyProfile(context.Background(), ticker); err == nil {
			t.Fatal(ticker)
		}
	}
}
