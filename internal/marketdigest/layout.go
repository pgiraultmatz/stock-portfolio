package marketdigest

import (
	_ "embed"
	"fmt"
	"html"
	"strings"

	"stock-portfolio/internal/decisions"
)

// Keep the standalone HTML self-contained for both email and browser previews.
//
//go:embed digest.css
var digestCSS string

func countLabel(n int, singular, plural string) string {
	if n == 1 {
		return "1 " + singular
	}
	return fmt.Sprintf("%d %s", n, plural)
}

type alertStats struct {
	period               string
	divergences, signals int
	threshold            float64
}

func writeDigestHeader(sb *strings.Builder, o RankingOptions, categories, tickers int, stats ...alertStats) {
	date := o.Now.Format("02/01/2006")
	fmt.Fprintf(sb, `<!DOCTYPE html>
<html lang="fr"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>Market Signal Digest - %s</title><style>%s</style></head>
<body><div class="digest">
<h1 style="font-size:20px;color:#24303d;border-bottom:2px solid #34495e;padding-bottom:8px">Market Signal Digest - %s</h1>`, date, digestCSS, date)

	var parts []string
	if tickers > 0 {
		parts = append(parts, countLabel(categories, "catégorie", "catégories"), countLabel(tickers, "titre", "titres"))
	}
	for _, stat := range stats {
		if tickers == 0 {
			parts = append(parts, stat.period)
			continue
		}
		parts = append(parts, fmt.Sprintf("%s · %s / %s · EMA %.2f%%", stat.period,
			countLabel(stat.divergences, "divergence RSI", "divergences RSI"),
			countLabel(stat.signals, "signal", "signaux"), stat.threshold))
	}
	if o.EntryTimings != nil && o.Rotation.State == decisions.RotationUnavailable {
		parts = append(parts, "Rotation sectorielle indisponible")
	}
	fmt.Fprintf(sb, `<p class="muted">%s</p>`, strings.Join(parts, " · "))
}

func writeDigestFooter(sb *strings.Builder) {
	sb.WriteString(`<p class="end">Signaux expérimentaux à la clôture.</p></div></body></html>`)
}

// Keep the decision colors even in email clients that strip the stylesheet.
func writeBadge(sb *strings.Builder, class, label, bg, fg string) {
	fmt.Fprintf(sb, `<span class="%s" style="display:inline-block;text-align:center;background:%s;color:%s;padding:3px 6px;border-radius:5px;font-size:11px;font-weight:bold">%s</span>`, class, bg, fg, html.EscapeString(label))
}
