package marketdigest

import (
	"fmt"
	"html"
	"math"
	"sort"
	"strings"

	"stock-portfolio/internal/decisions"
	"stock-portfolio/internal/models"
)

// WATCH is the digest label for the existing MONITOR decision.
var positionStatuses = []struct {
	action, label, bg, color string
}{
	{decisions.Reinforce, decisions.Reinforce, "#dcf5e6", "#12603d"},
	{decisions.ExitHold, decisions.ExitHold, "#eaf3ff", "#1e568f"},
	{decisions.Monitor, "WATCH", "#fff4ce", "#795200"},
	{decisions.Trim, decisions.Trim, "#ffeddc", "#903900"},
	{decisions.Reduce, decisions.Reduce, "#ffebe3", "#a53621"},
	{decisions.Exit, decisions.Exit, "#fae0e1", "#98212c"},
	{"", "Indisponible", "#edf1f6", "#435972"},
}

// Scores only determine the order of tickers within a status.
func positionScore(e models.Evaluation) float64 {
	if !e.Current() || !e.Eligible || math.IsNaN(e.Score) || math.IsInf(e.Score, 0) {
		return math.Inf(-1)
	}
	return e.Score
}

func writePositions(sb *strings.Builder, o RankingOptions) {
	held := o.positionTickers()
	if len(held) == 0 {
		return
	}
	groups := make([][]string, len(positionStatuses))
	for ticker := range held {
		action := o.ExitTimings[ticker].Action
		for i, status := range positionStatuses {
			if status.action == action || status.action == "" {
				groups[i] = append(groups[i], ticker)
				break
			}
		}
	}

	fmt.Fprintf(sb, `<section class="position-review"><h2 id="positions">Suivi des positions <span class="cat-count">· %d</span></h2>`, len(held))
	sb.WriteString(`<table class="holdings" width="100%" cellspacing="0" cellpadding="6"><tbody>`)
	for i, tickers := range groups {
		if len(tickers) == 0 {
			continue
		}
		sort.Slice(tickers, func(i, j int) bool {
			a, b := tickers[i], tickers[j]
			if sa, sb := positionScore(o.Evaluations[a]), positionScore(o.Evaluations[b]); sa != sb {
				return sa > sb
			}
			return a < b
		})
		status := positionStatuses[i]
		sb.WriteString(`<tr><th scope="row" width="100" align="left" valign="top">`)
		writeBadge(sb, "badge", status.label, status.bg, status.color)
		sb.WriteString("</th><td>")
		for j, ticker := range tickers {
			if j > 0 {
				sb.WriteString(" &nbsp; ")
			}
			fmt.Fprintf(sb, "<strong>%s</strong>", html.EscapeString(ticker))
		}
		sb.WriteString("</td></tr>")
	}
	sb.WriteString("</tbody></table></section>")
}
