package marketdigest

import (
	"fmt"
	"html"
	"math"
	"sort"
	"strings"
	"time"

	"stock-portfolio/internal/decisions"
	"stock-portfolio/internal/models"
)

// Use the full watchlist, independently of the limit and order of the swing
// ranking. A result can appear in both sections with the same final verdict.
func rotationPicks(o RankingOptions) []evaluationPick {
	var picks []evaluationPick
	seen := make(map[string]bool)
	for _, stock := range o.Stocks {
		ticker := stock.Ticker
		e := o.Evaluations[ticker]
		if seen[ticker] || !e.Current() || !e.Eligible || e.QuoteType != "EQUITY" || (e.Signal != "BUY" && e.Signal != "STRONG BUY") || math.IsNaN(e.Score) || math.IsInf(e.Score, 0) {
			continue
		}
		seen[ticker] = true
		p := evaluationPick{stock: stock, evaluation: e, entry: o.EntryTimings[ticker]}
		if p.entryAction() == "" || !o.Rotation.Matches(p.entry.Exposure) {
			continue
		}
		picks = append(picks, p)
	}
	sort.Slice(picks, func(i, j int) bool {
		a, b := picks[i], picks[j]
		readyA, readyB := a.entryAction() == decisions.EntryBuy, b.entryAction() == decisions.EntryBuy
		if readyA != readyB {
			return readyA
		}
		if a.evaluation.Score != b.evaluation.Score {
			return a.evaluation.Score > b.evaluation.Score
		}
		return a.stock.Ticker < b.stock.Ticker
	})
	return picks[:min(3, len(picks))]
}

func rotationText(r decisions.Rotation) (title, explanation, color string) {
	switch r.State {
	case decisions.Calm:
		return "Marché calme", "Le VIX est bas. Les cours ne confirment pas de rotation vers les secteurs défensifs.", "#176242"
	case decisions.DefensiveWatch:
		return "Rotation défensive à surveiller", "Les secteurs défensifs prennent l’avantage sur 5 séances. Surveillez leur avance sur 20 séances avant d’envisager un rééquilibrage.", "#815600"
	case decisions.DefensiveConfirmed:
		return "Rotation défensive confirmée", "Le VIX est bas et le panier défensif devance l’offensif sur 5 et 20 séances. Un rééquilibrage vers les secteurs défensifs mérite d’être étudié.", "#1e568f"
	case decisions.Caution:
		return "Prudence", "Le VIX reste élevé et ne recule pas sur 5 séances. Attendez une détente avant de privilégier les secteurs offensifs.", "#a33438"
	case decisions.ReboundWatch:
		return "Rebond à surveiller", "Le VIX recule. La reprise des secteurs offensifs reste à confirmer sur 5 et 20 séances.", "#815600"
	case decisions.OffensiveConfirmed:
		return "Reprise offensive confirmée", "Le VIX recule et le panier offensif devance le défensif sur 5 et 20 séances. Examinez en priorité les secteurs offensifs en tête.", "#176242"
	default:
		switch r.Leader {
		case decisions.Defensive:
			explanation = "Les secteurs défensifs dominent sur 5 séances."
		case decisions.Offensive:
			explanation = "Les secteurs offensifs dominent sur 5 séances."
		default:
			explanation = "Aucun des deux paniers ne domine nettement sur 5 séances."
		}
		return "Marché intermédiaire", explanation, "#36546d"
	}
}

func writeRotation(sb *strings.Builder, o RankingOptions) {
	r := o.Rotation
	if r.State == decisions.RotationUnavailable {
		sb.WriteString(`<div class="rotation muted">Indisponible</div>`)
		return
	}
	title, explanation, color := rotationText(r)
	v := r.VIX
	asOf, _ := time.Parse(time.DateOnly, v.Date)
	fmt.Fprintf(sb, `<div class="rotation"><div class="regime"><div><strong style="color:%s">%s</strong>
<div class="vix"><b>VIX %.2f</b> · %s</div><small>%+.2f points sur 5 séances · %s</small>
<p>%s</p></div>`, color, title, v.Close, v.Label(), v.Change, asOf.Format("02/01/2006"), explanation)
	if len(r.Leaders) > 0 || r.SOXX != nil {
		sb.WriteString(`<div><table class="sectors"><tr><th>Écart face à SPY</th><th>5 séances</th><th>20 séances</th></tr>`)
		for _, move := range r.Leaders {
			writeSectorMove(sb, move, false)
		}
		if r.SOXX != nil {
			writeSectorMove(sb, *r.SOXX, true)
		}
		sb.WriteString(`</table></div>`)
	}
	sb.WriteString("</div>")
	if picks := rotationPicks(o); len(picks) > 0 {
		sb.WriteString(`<h3>À suivre dans la watchlist</h3>`)
		for _, p := range picks {
			fmt.Fprintf(sb, `<div class="candidate"><strong>%s</strong> · %s · Score %+.1f/10 &nbsp;`, html.EscapeString(p.stock.Ticker), html.EscapeString(p.entry.Exposure.Sector), p.evaluation.Score)
			writeEntryBadge(sb, p.entryAction(), p.evaluation.EarningsAt)
			sb.WriteString("</div>")
		}
	}
	sb.WriteString(`</div>`)
}

func writeSectorMove(sb *strings.Builder, s decisions.SectorMove, separate bool) {
	name := models.ETFLabel(s.Ticker)
	if separate {
		name += " · hors paniers"
	}
	fmt.Fprintf(sb, `<tr><td><strong>%s</strong> · %s</td>`, html.EscapeString(s.Ticker), html.EscapeString(name))
	for _, v := range []float64{s.Relative5, s.Relative20} {
		color := "#526579"
		if v > 0 {
			color = "#176242"
		} else if v < 0 {
			color = "#a33438"
		}
		fmt.Fprintf(sb, `<td style="color:%s">%+.2f pts</td>`, color, v)
	}
	sb.WriteString(`</tr>`)
}
