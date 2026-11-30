package trend

import (
	"strings"
	"testing"

	"gourdian/internal/game/model"
)

func played(n, lh, deaths, gpm int) []model.MatchSummary {
	out := make([]model.MatchSummary, n)
	for i := range out {
		out[i] = model.MatchSummary{LastHitsAt: map[string]int{"10:00": lh}, Deaths: deaths, GPM: gpm}
	}
	return out
}

func TestTheBiggestChangeIsTheOneSaid(t *testing.T) {
	// Last hits moved by two of their steps, deaths by barely one.
	matches := append(played(5, 40, 7, 400), played(5, 50, 5, 410)...)
	got := Line(matches, "carry", "en")
	if want := "Your last 5 games as carry: 50 last hits at 10:00, was 40"; got != want {
		t.Errorf("trend = %q, want %q", got, want)
	}
	// A support isn't told about last hits.
	if got := Line(matches, "hard_support", "en"); !strings.Contains(got, "5.0 deaths a game, was 7.0") {
		t.Errorf("a support's trend = %q", got)
	}
	if got := Line(matches, "carry", "ru"); strings.Contains(got, "last hits") || got == "" {
		t.Errorf("Russian trend = %q", got)
	}
}

func TestItSpeaksOnlyWhenSomethingMovedAndOnlyEveryFifthGame(t *testing.T) {
	if got := Line(append(played(5, 40, 7, 400), played(5, 42, 7, 410)...), "carry", "en"); got != "" {
		t.Errorf("a flat stretch was called a trend: %q", got)
	}
	if got := Line(append(played(5, 40, 7, 400), played(6, 60, 2, 600)...), "carry", "en"); got != "" {
		t.Errorf("spoke on the eleventh game: %q", got)
	}
	if got := Line(played(5, 40, 7, 400), "carry", "en"); got != "" {
		t.Errorf("spoke with nothing to compare against: %q", got)
	}
}
