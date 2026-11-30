// Package trend says when the player's numbers in a position have moved: their last few games
// against the few before, so a drill or a slump shows up without opening the statistics page.
package trend

import (
	"math"

	"gourdian/internal/game/dota"
	"gourdian/internal/game/model"
	"gourdian/internal/i18n"
)

// Span is how many games each side of the comparison holds, and how often it is made.
const Span = 5

// Line is the biggest change between the latest Span matches and the Span before them, worded
// in lang, or "" when nothing moved enough to be worth a sentence. matches are one position's
// real games, oldest first; it speaks only on every Span-th of them, so it never nags.
func Line(matches []model.MatchSummary, role, lang string) string {
	n := len(matches)
	if n < 2*Span || n%Span != 0 {
		return ""
	}
	before, after := matches[n-2*Span:n-Span], matches[n-Span:]
	who := dota.RoleName(role, lang)
	best, line := 0.0, ""
	consider := func(was, now, least float64, say func() string) {
		// How many times over the least change worth mentioning, so the metrics compare.
		if moved := math.Abs(now-was) / least; moved >= 1 && moved > best {
			best, line = moved, say()
		}
	}
	if was, ok := mean(before, lastHits10); ok && dota.Core(role) {
		if now, ok := mean(after, lastHits10); ok {
			consider(was, now, 5, func() string {
				return i18n.Say(lang, "Your last %d games as %s: %.0f last hits at 10:00, was %.0f", Span, who, now, was)
			})
		}
	}
	was, _ := mean(before, deaths)
	now, _ := mean(after, deaths)
	consider(was, now, 1.5, func() string {
		return i18n.Say(lang, "Your last %d games as %s: %.1f deaths a game, was %.1f", Span, who, now, was)
	})
	if was, ok := mean(before, gpm); ok {
		if now, ok := mean(after, gpm); ok {
			consider(was, now, 40, func() string {
				return i18n.Say(lang, "Your last %d games as %s: %.0f GPM, was %.0f", Span, who, now, was)
			})
		}
	}
	return line
}

func lastHits10(m model.MatchSummary) (float64, bool) {
	lh, ok := m.LastHitsAt["10:00"]
	return float64(lh), ok
}

func deaths(m model.MatchSummary) (float64, bool) { return float64(m.Deaths), true }

func gpm(m model.MatchSummary) (float64, bool) { return float64(m.GPM), m.GPM > 0 }

// mean averages the matches that have the number; ok is false when fewer than three do.
func mean(matches []model.MatchSummary, value func(model.MatchSummary) (float64, bool)) (float64, bool) {
	sum, n := 0.0, 0
	for _, m := range matches {
		if v, ok := value(m); ok {
			sum, n = sum+v, n+1
		}
	}
	if n < 3 {
		return 0, false
	}
	return sum / float64(n), true
}
