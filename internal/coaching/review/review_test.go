package review

import (
	"strings"
	"testing"

	"gourdian/internal/coaching/coach"
	"gourdian/internal/game/model"
)

var rules = []coach.Rule{{ID: "no_tp", Label: "No TP scroll", Habit: "No TP scroll", Timed: true,
	Advice: "Always carry a TP scroll. It saves towers, teammates and your own life."}}

func TestTheReviewLeadsWithWhatWasFurthestOff(t *testing.T) {
	m := model.MatchSummary{MatchID: "1", Hero: "Sven", Role: "carry", Result: "loss", DurationSec: 2400, Kills: 4, Deaths: 11, Assists: 6, GPM: 420,
		LastHitsAt:   map[string]int{"10:00": 52},
		HabitSeconds: map[string]int{"no_tp": 240}, HabitResponse: map[string]int{"no_tp": 45},
		DeathKinds: map[string]int{model.DeathEnemySide: 7, model.DeathNight: 9}}
	r, ok := Write(Input{Match: m, LastHits: map[string]int{"10:00": 55}, Rules: rules, UsualDeaths: 6.4})
	if !ok || !r.Local || len(r.Improve) != 3 {
		t.Fatalf("review = %+v, %v", r, ok)
	}
	if want := "Die at most 6 times; you died 11. 7 of them were on the enemy's side of the map."; r.Improve[0] != want {
		t.Errorf("first improvement = %q, want %q", r.Improve[0], want)
	}
	if r.NextGameFocus != "Stay alive: at most 6 deaths" || len(r.Goals) != 1 || r.Goals[0].Metric != "deaths" || r.Goals[0].Target != 6 {
		t.Errorf("focus %q, goals %+v", r.NextGameFocus, r.Goals)
	}
	all := strings.Join(r.Improve, " ")
	for _, want := range []string{"No TP scroll: 4:00 of this match", "under 30 seconds in every 10 minutes", "about 45 seconds after each warning", "Reach 55 last hits by 10:00; you had 52."} {
		if !strings.Contains(all, want) {
			t.Errorf("improvements missing %q:\n%s", want, all)
		}
	}
	if !strings.Contains(r.Summary, "without the AI coach") {
		t.Errorf("the summary doesn't say who wrote it: %q", r.Summary)
	}
}

func TestAGoodGameIsSaidToBeOneAndAnEmptyOneIsNotReviewed(t *testing.T) {
	m := model.MatchSummary{Hero: "Sven", Result: "win", DurationSec: 2100, Deaths: 2, LastHitsAt: map[string]int{"10:00": 60},
		HabitSeconds: map[string]int{}}
	r, ok := Write(Input{Match: m, LastHits: map[string]int{"10:00": 55}, Rules: rules})
	if !ok || len(r.Improve) != 0 || len(r.Strengths) != 2 || r.NextGameFocus == "" {
		t.Fatalf("review of a good game = %+v, %v", r, ok)
	}
	if _, ok := Write(Input{Match: model.MatchSummary{Hero: "Sven", Result: "win", DurationSec: 2100, Deaths: 5}, Rules: rules}); ok {
		t.Error("a match that measured nothing was reviewed")
	}
}
