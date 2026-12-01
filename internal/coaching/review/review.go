// Package review writes a match review from the numbers alone, for a player with no AI coach
// connected: what stood out, three things to do differently with a target each, and one focus
// for the next game. It says only what the match measured, so it never guesses at why.
package review

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"gourdian/internal/coaching/coach"
	"gourdian/internal/game/dota"
	"gourdian/internal/game/model"
)

// Input is what the review is written from.
type Input struct {
	Match model.MatchSummary
	// LastHits is the target at each checkpoint, keyed like "10:00"; empty for a support.
	LastHits map[string]int
	Rules    []coach.Rule
	// UsualDeaths is the player's average over recent matches, 0 when there are none.
	UsualDeaths float64
}

// point is one thing to work on, with the focus and weekly goal that go with it.
type point struct {
	weight float64 // how far from fine, so the worst leads
	text   string
	focus  string
	goal   model.Goal
}

// Review is the trainer's own review and the one goal it sets, which may be empty.
type Review struct {
	model.Review
	Goals []model.Goal
}

// Write builds the review. ok is false when the match measured nothing worth reviewing, as an
// imported one doesn't.
func Write(in Input) (Review, bool) {
	m := in.Match
	var points []point
	var strengths []string

	if lh, target := m.LastHitsAt["10:00"], in.LastHits["10:00"]; target > 0 && lh > 0 {
		if lh < target {
			points = append(points, point{float64(target-lh) / float64(target) * 3,
				fmt.Sprintf("Reach %d last hits by 10:00; you had %d.", target, lh),
				fmt.Sprintf("Hit %d last hits by 10:00", target),
				model.Goal{Metric: "lh_10", Comparator: "at_least", Target: float64(target), Label: fmt.Sprintf("%d last hits at 10:00", target)}})
		} else {
			strengths = append(strengths, fmt.Sprintf("%d last hits at 10:00, at or above your target of %d.", lh, target))
		}
	}

	if allowed := deathsAllowed(m, in.UsualDeaths); m.Deaths > allowed {
		text := fmt.Sprintf("Die at most %d times; you died %d.", allowed, m.Deaths)
		if kind, n := worstDeaths(m); n*2 >= m.Deaths && n >= 2 {
			text += fmt.Sprintf(" %d of them were %s.", n, model.DeathKindWords[kind])
		}
		points = append(points, point{float64(m.Deaths-allowed) / 2, text, fmt.Sprintf("Stay alive: at most %d deaths", allowed),
			model.Goal{Metric: "deaths", Comparator: "at_most", Target: float64(allowed), Label: fmt.Sprintf("At most %d deaths", allowed)}})
	} else if m.Deaths <= 3 && m.DurationSec >= 1200 {
		strengths = append(strengths, fmt.Sprintf("Only %d deaths in %s.", m.Deaths, dota.Clock(m.DurationSec)))
	}

	for _, r := range in.Rules {
		per10, ok := m.HabitPer10(r.ID)
		if !r.Timed || !ok || per10 < 10 {
			continue
		}
		label, half := cmp.Or(r.Habit, r.Label), int(per10/2)
		text := fmt.Sprintf("%s: %s of this match. Halve it, to under %d seconds in every 10 minutes.", label, dota.Clock(m.HabitSeconds[r.ID]), half)
		if took, ok := m.HabitResponse[r.ID]; ok && took >= 20 {
			text += fmt.Sprintf(" You fixed it about %d seconds after each warning.", took)
		}
		points = append(points, point{per10 / 40, text, strings.TrimSuffix(firstSentence(r.Advice), "."),
			model.Goal{Metric: "habit_" + r.ID, Comparator: "at_most", Target: float64(half), Label: fmt.Sprintf("%s under %ds per 10 min", label, half)}})
	}

	if len(points) == 0 && len(strengths) == 0 {
		return Review{}, false
	}
	slices.SortStableFunc(points, func(a, b point) int { return cmp.Compare(b.weight, a.weight) })
	points = points[:min(len(points), 3)]

	r := Review{Review: model.Review{MatchID: m.MatchID, Hero: m.Hero, HeroID: m.HeroID, Role: m.Role, Result: m.Result, Local: true,
		Strengths: strengths[:min(len(strengths), 2)],
		Summary: fmt.Sprintf("%s on %s in %s: %d/%d/%d, %d GPM. Written by the trainer from the match's numbers, without the AI coach.",
			resultWord(m.Result), m.Hero, dota.Clock(m.DurationSec), m.Kills, m.Deaths, m.Assists, m.GPM)}}
	for _, p := range points {
		r.Improve = append(r.Improve, p.text)
	}
	if len(points) > 0 {
		r.NextGameFocus, r.Goals = points[0].focus, []model.Goal{points[0].goal}
	} else {
		r.NextGameFocus = "Play the same way again"
	}
	return r, true
}

// deathsAllowed is the number to stay under: the player's usual when this match was worse than
// it, and otherwise one death in every six minutes, which is already a lot.
func deathsAllowed(m model.MatchSummary, usual float64) int {
	byLength := max(m.DurationSec/360, 3)
	if usual > 0 {
		return min(byLength, max(int(usual), 3))
	}
	return byLength
}

func worstDeaths(m model.MatchSummary) (kind string, n int) {
	for _, k := range model.DeathKindOrder {
		// Half the game is night, so dying then says little on its own.
		if k != model.DeathNight && m.DeathKinds[k] > n {
			kind, n = k, m.DeathKinds[k]
		}
	}
	return kind, n
}

func firstSentence(s string) string {
	if i := strings.Index(s, ". "); i >= 0 {
		return s[:i+1]
	}
	return s
}

func resultWord(result string) string {
	switch result {
	case "win":
		return "A win"
	case "loss":
		return "A loss"
	}
	return "A game"
}
