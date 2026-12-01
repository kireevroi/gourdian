// Package drill scores the habit a player is working on: how often its alert fired in recent
// matches, how that compares with their usual, and which habit to suggest if they picked none.
package drill

import (
	"cmp"
	"math"
	"slices"
	"time"

	"gourdian/internal/coaching/coach"
	"gourdian/internal/game/model"
)

const (
	// Matches is how many recent matches the drill is scored over.
	Matches = 10
	// Window is how many to read to find them, since practice and imported games drop out.
	Window = Matches * 3
)

// View is the habit the player is working on: what it is, how it went in recent matches, and
// which habit the trainer would pick if they haven't chosen one.
type View struct {
	Rule    string  `json:"rule,omitempty"`
	Label   string  `json:"label,omitempty"`
	Advice  string  `json:"advice,omitempty"`
	Average float64 `json:"average"`
	// Timed says Average, Best and each match's Count are seconds in every ten minutes spent in
	// the habit's state, not how often its warning fired.
	Timed           bool     `json:"timed,omitempty"`
	Best            int      `json:"best"`
	Recent          []Match  `json:"recent,omitempty"`
	Suggestion      string   `json:"suggestion,omitempty"`
	SuggestionLabel string   `json:"suggestion_label,omitempty"`
	Choices         []Choice `json:"choices"`
}

type Match struct {
	MatchID string    `json:"match_id"`
	Hero    string    `json:"hero"`
	EndedAt time.Time `json:"ended_at"`
	Count   int       `json:"count"`
}

type Choice struct {
	Rule    string  `json:"rule"`
	Label   string  `json:"label"`
	Average float64 `json:"average"`
	Timed   bool    `json:"timed,omitempty"`
}

// Habits are the rules whose alerts count as a mistake, so they can be drilled.
func Habits(rules []coach.Rule) []coach.Rule {
	var out []coach.Rule
	for _, r := range rules {
		if r.Habit != "" {
			out = append(out, r)
		}
	}
	return out
}

// Countable keeps the matches a drill is scored over: real games the trainer watched, newest
// first, at most Matches of them.
func Countable(recent []model.MatchSummary) []model.MatchSummary {
	out := make([]model.MatchSummary, 0, Matches)
	for _, m := range recent {
		if !m.Real() || !m.Coached() {
			continue
		}
		if out = append(out, m); len(out) == Matches {
			break
		}
	}
	return out
}

// Measure reads a habit in each match that can say: a timed habit, such as carrying no TP
// scroll, as the seconds in every ten minutes spent that way, and any other as how often its
// warning fired. Time is the honest number, since it doesn't grow with a long game or with how
// often the warning repeats, so it is used as soon as one match has it; matches from before it
// was measured are then left out rather than mixed in.
func Measure(r coach.Rule, recent []model.MatchSummary, fires map[string]int) (used []model.MatchSummary, values []float64, timed bool) {
	if r.Timed {
		for _, m := range recent {
			if v, ok := m.HabitPer10(r.ID); ok {
				used, values = append(used, m), append(values, v)
			}
		}
		if len(used) > 0 {
			return used, values, true
		}
	}
	values = make([]float64, len(recent))
	for i, m := range recent {
		values[i] = float64(fires[m.MatchID])
	}
	return recent, values, false
}

// Average is Measure's mean over the matches it used.
func Average(r coach.Rule, recent []model.MatchSummary, fires map[string]int) (avg float64, timed bool) {
	_, values, timed := Measure(r, recent, fires)
	for _, v := range values {
		avg += v
	}
	if len(values) > 0 {
		avg /= float64(len(values))
	}
	return avg, timed
}

// timedWeight puts seconds per ten minutes beside warnings per match when habits are put in
// order: about 13 seconds in ten minutes is one 45-second lapse in a 35-minute game.
const timedWeight = 13.0

// Weight is a habit's average on one scale, for ordering habits of both kinds; never shown.
func Weight(avg float64, timed bool) float64 {
	if timed {
		return avg / timedWeight
	}
	return avg
}

// Score builds the view from the drillable rules, the matches from Countable and how often each
// rule fired per match. Passing nothing gives the empty view a failed read shows.
func Score(habits []coach.Rule, recent []model.MatchSummary, fires map[string]map[string]int, chosen string) View {
	v := View{Rule: chosen, Choices: []Choice{}}
	for _, r := range habits {
		used, values, timed := Measure(r, recent, fires[r.ID])
		avg, _ := Average(r, recent, fires[r.ID])
		v.Choices = append(v.Choices, Choice{Rule: r.ID, Label: r.Label, Average: avg, Timed: timed})
		if r.ID != chosen {
			continue
		}
		v.Label, v.Advice, v.Average, v.Timed = r.Label, r.Advice, avg, timed
		for i, m := range used {
			n := int(math.Round(values[i]))
			v.Recent = append(v.Recent, Match{MatchID: m.MatchID, Hero: m.Hero, EndedAt: m.EndedAt, Count: n})
			if i == 0 || n < v.Best {
				v.Best = n
			}
		}
	}
	slices.SortStableFunc(v.Choices, func(a, b Choice) int {
		return cmp.Compare(Weight(b.Average, b.Timed), Weight(a.Average, a.Timed))
	})
	if len(v.Choices) > 0 && v.Choices[0].Average > 0 {
		v.Suggestion, v.SuggestionLabel = v.Choices[0].Rule, v.Choices[0].Label
	}
	return v
}
