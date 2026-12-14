package marketdigest

import (
	_ "embed"
	"fmt"
	"html"
	"strings"
	"time"
)

// Keep the standalone HTML self-contained for both email and browser previews.
//
//go:embed digest.css
var digestCSS string

func digestDate(d time.Time) string {
	months := [...]string{"", "janvier", "février", "mars", "avril", "mai", "juin", "juillet", "août", "septembre", "octobre", "novembre", "décembre"}
	return fmt.Sprintf("%d %s %d", d.Day(), months[d.Month()], d.Year())
}

func digestPeriod(timeframe string) string {
	switch timeframe {
	case "weekly":
		return "Hebdomadaire"
	case "both":
		return "Quotidien et hebdomadaire"
	default:
		return "Quotidien"
	}
}

func writeDigestHeader(sb *strings.Builder, o RankingOptions, timeframe string, alerts bool) {
	period := digestPeriod(timeframe)
	fmt.Fprintf(sb, `<!DOCTYPE html>
<html lang="fr"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>Market Signal Digest - %s</title><style>%s</style></head>
<body>
<div class="digest" id="haut">
<div class="mast"><div class="edition"><b>%s</b> <span>%s</span></div>
<h1><span class="mark" aria-hidden="true"><i></i><i></i><i></i></span>Market Signal Digest</h1></div>`, o.Now.Format("02/01/2006"), digestCSS, digestDate(o.Now), period)
	held := o.positionTickers()
	review := len(held) > 0
	priorities := o.Evaluations == nil
	for _, stock := range o.Stocks {
		if !held[stock.Ticker] {
			priorities = true
			break
		}
	}
	if !review && !priorities && !alerts {
		return
	}
	sb.WriteString(`<div class="jump" role="navigation" aria-label="Sommaire"><a href="#haut" aria-label="Retour en haut">↑</a> `)
	if review {
		sb.WriteString(`<a href="#positions">Positions</a> `)
	}
	if priorities {
		sb.WriteString(`<a href="#priorites">Priorités</a> `)
		if o.Evaluations != nil {
			sb.WriteString(`<a href="#replis">Replis</a> `)
		}
	}
	if alerts {
		sb.WriteString(`<a href="#technique">Technique</a>`)
	}
	sb.WriteString(`</div>`)
}

func writeDigestFooter(sb *strings.Builder) {
	sb.WriteString(`<div class="end"><a href="#haut">↑ Retour en haut</a>Market Signal Digest · Stock Checker</div></div></body></html>`)
}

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

func writeTechnicalHeader(sb *strings.Builder, categories, tickers int, stats ...alertStats) {
	if tickers == 0 {
		return
	}
	fmt.Fprintf(sb, `<h2 id="technique">Signaux techniques <span class="cat-count">%s · %s</span></h2>`,
		countLabel(categories, "catégorie", "catégories"), countLabel(tickers, "titre", "titres"))
	for _, stat := range stats {
		fmt.Fprintf(sb, `<div class="muted"><strong>%s</strong> · %s · %s · Proximité EMA %.2f%%</div>`,
			stat.period, countLabel(stat.divergences, "divergence RSI", "divergences RSI"), countLabel(stat.signals, "signal technique", "signaux techniques"), stat.threshold)
	}
}

// Keep the decision colors even in email clients that strip the stylesheet.
func writeBadge(sb *strings.Builder, class, label, bg, fg string) {
	fmt.Fprintf(sb, `<span class="%s" style="display:inline-block;text-align:center;background:%s;color:%s;padding:3px 6px;border-radius:5px;font-size:11px;font-weight:bold">%s</span>`, class, bg, fg, html.EscapeString(label))
}

func writeScore(sb *strings.Builder, score float64) {
	fmt.Fprintf(sb, `<span class="score">Score %+.1f/10</span>`, score)
}
