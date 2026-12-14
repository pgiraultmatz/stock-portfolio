package decisions

import (
	"sort"
	"time"
)

var defensiveFunds = [...]string{"XLP", "XLV", "XLU"}
var offensiveFunds = [...]string{"XLK", "XLY", "XLI"}

// RotationFunds returns a fresh list. SOXX is a separate observation, never
// a fourth vote in the offensive basket.
func RotationFunds() []string {
	funds := append(defensiveFunds[:], offensiveFunds[:]...)
	return append(funds, "SOXX")
}

type RotationState int

const (
	RotationUnavailable RotationState = iota
	Calm
	DefensiveWatch
	DefensiveConfirmed
	Intermediate
	Caution
	ReboundWatch
	OffensiveConfirmed
)

type Leadership int

const (
	NoLeader Leadership = iota
	Defensive
	Offensive
)

type SectorMove struct {
	Ticker                string
	Relative5, Relative20 float64
}

type Rotation struct {
	VIX     Volatility
	State   RotationState
	Leader  Leadership
	Leaders []SectorMove
	SOXX    *SectorMove
}

// Each basket has exactly three equally weighted funds. Compare sums of
// excess returns, which preserves the ordering of their means.
func leadership(moves map[string]SectorMove, period func(SectorMove) float64) Leadership {
	stats := func(funds [3]string) (int, float64) {
		var count int
		var total float64
		for _, ticker := range funds {
			value := period(moves[ticker])
			if value > 0 {
				count++
			}
			total += value
		}
		return count, total
	}
	d, def := stats(defensiveFunds)
	o, off := stats(offensiveFunds)
	switch {
	case d >= 2 && def > off:
		return Defensive
	case o >= 2 && off > def:
		return Offensive
	default:
		return NoLeader
	}
}

func rotationState(v Volatility, recent, longer Leadership) RotationState {
	switch {
	case v.Close < 19:
		if recent != Defensive {
			return Calm
		}
		if longer == Defensive {
			return DefensiveConfirmed
		}
		return DefensiveWatch
	case v.Close <= 25:
		return Intermediate
	case v.Change >= 0:
		return Caution
	case recent == Offensive && longer == Offensive:
		return OffensiveConfirmed
	default:
		return ReboundWatch
	}
}

// Rotation uses the same completed SPY sessions as the individual exposures.
// Missing core constituents invalidate the comparison, never the swing scores.
func (m Market) Rotation(series map[string]Series, now time.Time) Rotation {
	if !positive(m.VIX.Close) || !finite(m.VIX.Change) {
		return Rotation{}
	}
	r := Rotation{VIX: m.VIX}
	moves := make(map[string]SectorMove, 6)
	for _, ticker := range RotationFunds() {
		e := m.compare(series[ticker], now)
		if !e.HasRelative5 || !e.HasRelative {
			if ticker == "SOXX" {
				continue
			}
			return Rotation{}
		}
		move := SectorMove{Ticker: ticker, Relative5: e.Relative5, Relative20: e.Relative20}
		if ticker == "SOXX" {
			r.SOXX = &move
		} else {
			moves[ticker] = move
		}
	}
	r.Leader = leadership(moves, func(m SectorMove) float64 { return m.Relative5 })
	longer := leadership(moves, func(m SectorMove) float64 { return m.Relative20 })
	r.State = rotationState(r.VIX, r.Leader, longer)
	// With no clear basket leader, report the strongest individual sectors
	// without suggesting an allocation to either side.
	for _, move := range moves {
		if move.Relative5 <= 0 {
			continue
		}
		if r.Leader != NoLeader && fundSide(move.Ticker) != r.Leader {
			continue
		}
		r.Leaders = append(r.Leaders, move)
	}
	sort.Slice(r.Leaders, func(i, j int) bool {
		a, b := r.Leaders[i], r.Leaders[j]
		if a.Relative5 != b.Relative5 {
			return a.Relative5 > b.Relative5
		}
		return a.Ticker < b.Ticker
	})
	r.Leaders = r.Leaders[:min(len(r.Leaders), 3)]
	return r
}

func fundSide(ticker string) Leadership {
	for _, symbol := range defensiveFunds {
		if ticker == symbol {
			return Defensive
		}
	}
	for _, symbol := range offensiveFunds {
		if ticker == symbol {
			return Offensive
		}
	}
	return NoLeader
}

func (e Exposure) profileSide() Leadership {
	switch e.Profile {
	case "Très offensif", "Offensif":
		return Offensive
	case "Très défensif", "Défensif":
		return Defensive
	default:
		return NoLeader
	}
}

// Matches requires a leading sector and a consistent individual profile.
// A calm market alone is insufficient to recommend defensive candidates.
func (r Rotation) Matches(e Exposure) bool {
	if r.Leader == NoLeader || r.Leader != e.profileSide() || !e.HasRelative || !positive(e.Relative20) {
		return false
	}
	switch r.State {
	case RotationUnavailable, Calm:
		return false
	case Caution:
		if r.Leader != Defensive {
			return false
		}
	case ReboundWatch:
		if r.Leader != Offensive {
			return false
		}
	}
	for _, sector := range r.Leaders {
		if e.SectorETF == sector.Ticker {
			return true
		}
	}
	return false
}
