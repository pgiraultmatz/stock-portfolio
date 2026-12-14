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

var exitStyles = map[string]struct {
	priority           int
	bg, color, meaning string
}{
	decisions.Reinforce: {6, "#dcf5e6", "#12603d", "Renforcement à étudier"},
	decisions.ExitHold:  {5, "#eaf3ff", "#1e568f", "Conserver"},
	decisions.Monitor:   {4, "#fff4ce", "#795200", "Surveiller"},
	decisions.Trim:      {3, "#ffeddc", "#903900", "Allègement partiel à étudier"},
	decisions.Reduce:    {2, "#ffebe3", "#a53621", "Allègement à étudier"},
	decisions.Exit:      {1, "#fae0e1", "#98212c", "Sortie à étudier"},
}

func positionHeadline(t decisions.ExitTiming) string {
	if t.Headline != "" {
		return t.Headline
	}
	first, _, _ := strings.Cut(t.Reason, " · ")
	return first
}

// Show one reason and just the level that matters to the final verdict.
func positionBrief(t decisions.ExitTiming) string {
	reason := positionHeadline(t)
	if t.Support <= 0 {
		return reason
	}
	level := "Support " + entryPrice(t.Support)
	switch {
	case t.Action == decisions.ExitHold && t.TechnicalAction != "":
		level = "Réévaluer sous " + entryPrice(t.Support)
	case t.Price > 0 && t.Price < t.Support:
		level = "Support rompu à " + entryPrice(t.Support)
		if t.Action == decisions.Monitor {
			return level
		}
	}
	if reason == "" {
		return level
	}
	return reason + " · " + level
}

func writePositionDecision(sb *strings.Builder, t decisions.ExitTiming, entry decisions.EntryTiming) {
	style, ok := exitStyles[t.Action]
	if !ok {
		sb.WriteString(`<span class="muted">Indisponible</span>`)
		return
	}
	sb.WriteString(`<details><summary>`)
	writeBadge(sb, "badge", t.Action, style.bg, style.color)
	fmt.Fprintf(sb, ` %s</summary><div class="evidence"><strong>%s</strong>`, html.EscapeString(positionBrief(t)), style.meaning)
	if t.Rationale != "" {
		fmt.Fprintf(sb, "<div>%s</div>", html.EscapeString(t.Rationale))
	}
	if t.Reason != "" && t.Reason != positionHeadline(t) {
		fmt.Fprintf(sb, "<div>%s</div>", html.EscapeString(t.Reason))
	}
	if t.Financials != "" {
		fmt.Fprintf(sb, "<small>%s</small>", html.EscapeString(t.Financials))
	}
	if t.EMA20 > 0 && t.EMA50 > 0 {
		fmt.Fprintf(sb, `<small>EMA20 %s · EMA50 %s · Support 20 j %s</small>`, entryPrice(t.EMA20), entryPrice(t.EMA50), entryPrice(t.Support))
	}
	if t.Action == decisions.ExitHold && t.TechnicalAction != "" {
		fmt.Fprintf(sb, `<small class="watch">Sous surveillance · Réévaluer en cas de clôture sous %s.</small>`, entryPrice(t.Support))
	}
	if entry.Action != "" {
		sb.WriteString(`<div class="entry-timing"><strong>Entrée</strong>`)
		writeEntryEvidence(sb, entry, 0)
		sb.WriteString("</div>")
	}
	sb.WriteString("</div></details>")
}

func positionScore(e models.Evaluation) float64 {
	if !e.Current() || !e.Eligible || math.IsNaN(e.Score) || math.IsInf(e.Score, 0) {
		return math.Inf(-1)
	}
	return e.Score
}

func positionScoreLabel(e models.Evaluation) string {
	if score := positionScore(e); !math.IsInf(score, -1) {
		return fmt.Sprintf("%+.1f/10", score)
	}
	return "—"
}

// Rank the final holding decision first. A missing swing
// score sorts after valid scores within that decision, never as a zero.
func orderedPositions(o RankingOptions) []string {
	held := o.positionTickers()
	rows := make([]string, 0, len(held))
	for ticker := range held {
		rows = append(rows, ticker)
	}
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		pa, pb := exitStyles[o.ExitTimings[a].Action].priority, exitStyles[o.ExitTimings[b].Action].priority
		if pa != pb {
			return pa > pb
		}
		if sa, sb := positionScore(o.Evaluations[a]), positionScore(o.Evaluations[b]); sa != sb {
			return sa > sb
		}
		return a < b
	})
	return rows
}

func writePositions(sb *strings.Builder, o RankingOptions) {
	rows := orderedPositions(o)
	if len(rows) == 0 {
		return
	}
	fmt.Fprintf(sb, `<section class="position-review"><h2 id="positions">Suivi des positions <span class="cat-count">· %d</span></h2>
<p class="muted">Tri par décision puis par score décroissant. Cliquez sur une décision pour voir les indicateurs. Signaux expérimentaux à la clôture.</p>`, len(rows))
	sb.WriteString(`<table class="holdings"><thead><tr><th>Titre</th><th>Score</th><th>Entrée</th><th>Position et analyse</th></tr></thead><tbody>`)
	for _, ticker := range rows {
		t := o.ExitTimings[ticker]
		fmt.Fprintf(sb, "<tr><td><strong>%s</strong></td><td>", html.EscapeString(ticker))
		e, entry := o.Evaluations[ticker], o.EntryTimings[ticker]
		sb.WriteString(positionScoreLabel(e))
		sb.WriteString("</td><td>")
		action := entryIndication(e, entry)
		if action != "" {
			writeEntryBadge(sb, action, e.EarningsAt)
		} else if t.Action != "" {
			sb.WriteString(`<span class="muted">Indisponible</span>`)
		}
		sb.WriteString("</td><td>")
		if action != entry.Action {
			entry = decisions.EntryTiming{}
		}
		writePositionDecision(sb, t, entry)
		sb.WriteString("</td></tr>")
	}
	sb.WriteString("</tbody></table></section>")
}

// Keep the closing entry decision separate from the existing-position action.
// A positive swing score alone is insufficient for an immediate entry.
func entryIndication(e models.Evaluation, entry decisions.EntryTiming) string {
	if !e.Current() || !e.Eligible {
		return ""
	}
	p := evaluationPick{evaluation: e, entry: entry}
	switch {
	case p.entryAction() == decisions.WaitEarnings:
		return decisions.WaitEarnings
	case e.Signal == "BUY" || e.Signal == "STRONG BUY":
		return entry.Action
	case decisions.Direction(e.Signal) < 0:
		return "Pas d’achat"
	default:
		return "Attendre"
	}
}
