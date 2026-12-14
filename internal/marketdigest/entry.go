package marketdigest

import (
	"fmt"
	"html"
	"strings"
	"time"

	"stock-portfolio/internal/decisions"
)

// Levels use the instrument's quote units. A dollar prefix would be incorrect
// for the non-US listings mixed into the same ranking.
func entryPrice(v float64) string {
	if v > 0 && v < 1 {
		return fmt.Sprintf("%.4g", v)
	}
	return fmt.Sprintf("%.2f", v)
}

func entryColors(action string) (string, string) {
	switch action {
	case "Pas d’achat":
		return "#edf1f6", "#435972"
	case "Attendre":
		return "#fff4ce", "#795200"
	case decisions.WaitPullback:
		return "#fff6d9", "#815600"
	case decisions.WatchBreakout:
		return "#eaf3ff", "#1e568f"
	default:
		return "#e5f5ed", "#176242"
	}
}

func writeEntryBadge(sb *strings.Builder, action string, earningsAt *time.Time) {
	if action == decisions.WaitEarnings {
		if earningsAt != nil {
			action += " · " + earningsAt.UTC().Format("02/01")
		}
		writeBadge(sb, "earnings-warning", action, "#ffeddc", "#943d0b")
		return
	}
	bg, fg := entryColors(action)
	writeBadge(sb, "badge", action, bg, fg)
}

func writeEarningsEntry(sb *strings.Builder, earningsAt *time.Time) {
	sb.WriteString(`<div class="pick-action"><span class="entry-label">Entrée </span>`)
	writeEntryBadge(sb, decisions.WaitEarnings, earningsAt)
	sb.WriteString("</div>")
}

func writeEntryTiming(sb *strings.Builder, t decisions.EntryTiming, closePrice float64) {
	switch t.Action {
	case decisions.WaitPullback, decisions.WatchBreakout, decisions.EntryBuy:
		sb.WriteString(`<div class="entry-timing"><span class="entry-label">Entrée </span>`)
		writeEntryBadge(sb, t.Action, nil)
		writeEntryEvidence(sb, t, closePrice)
		sb.WriteString("</div>")
	default:
		sb.WriteString(`<div class="entry-timing" style="color:#526579">Indisponible</div>`)
	}
}

func writeEntryEvidence(sb *strings.Builder, t decisions.EntryTiming, closePrice float64) {
	var reference string
	switch t.Action {
	case decisions.WaitPullback:
		if t.Level > 0 {
			reference = fmt.Sprintf("Repli %s–%s · %s %s", entryPrice(t.ZoneLow), entryPrice(t.ZoneHigh), t.LevelName, entryPrice(t.Level))
		}
	case decisions.WatchBreakout:
		reference = "Clôture > " + entryPrice(t.Level)
		if t.MinRelativeVolume > 0 {
			reference += fmt.Sprintf(" · Volume ≥ %.1f× la moyenne sur 20 séances", t.MinRelativeVolume)
		}
	case decisions.EntryBuy:
		reference = t.LevelName + " " + entryPrice(t.Level)
	}
	sb.WriteString(" " + html.EscapeString(t.Reason))
	if reference != "" {
		if closePrice > 0 {
			reference = "Cours " + entryPrice(closePrice) + " · " + reference
		}
		fmt.Fprintf(sb, `<small>%s</small>`, html.EscapeString(reference))
	}
}

func writeExposure(sb *strings.Builder, e decisions.Exposure) {
	if e.Profile == "" {
		return
	}
	parts := []string{}
	if e.Sector != "" {
		parts = append(parts, e.Sector)
	}
	parts = append(parts, e.Profile)
	if e.HasBeta {
		parts = append(parts, fmt.Sprintf("β %.2f", e.Beta))
	}
	var detail string
	if e.HasRelative {
		detail = fmt.Sprintf("Écart de performance sur 20 séances face à SPY · %+.2f points", e.Relative20)
	}
	fmt.Fprintf(sb, `<div class="exposure" title="%s">%s</div>`, html.EscapeString(detail), html.EscapeString(strings.Join(parts, " · ")))
}
