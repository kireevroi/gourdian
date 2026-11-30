package server

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gourdian/internal/coaching/coach"
	"gourdian/internal/data/opendota"
	"gourdian/internal/game/gsi"
	"gourdian/internal/game/model"
	"gourdian/internal/sys/config"
)

// The briefing was built with fmt.Sprintf and reached Russian players in English: a real one
// read "Dawnbreaker: aim for 40 last hits at 10:00 · Blade Mail by 15:00 · goal: 45 добиваний
// к 10:00", the drill's own label being the only Russian in it.
func TestBriefingIsSpokenInThePlayersLanguage(t *testing.T) {
	b := &coach.Briefing{
		Hero:     "Dawnbreaker",
		Target10: 40,
		Items:    []coach.ItemGoal{{Name: "Blade Mail", By: 900}},
		Goals:    []model.GoalProgress{{Goal: model.Goal{Label: "45 добиваний к 10:00"}, Met: 1}},
	}
	text, speech := briefingWords(b, "ru")
	want := fmt.Sprintf("Dawnbreaker: цель — 40 добиваний к 10:00 · Blade Mail к 15:00 · цель: 45 добиваний к 10:00 (1/%d)", model.GoalsDone)
	if text != want {
		t.Errorf("text = %q, want %q", text, want)
	}
	for _, en := range []string{"aim for", "last hits", "by 15:00", "goal:"} {
		if strings.Contains(text, en) || strings.Contains(speech, en) {
			t.Errorf("English %q left in %q / %q", en, text, speech)
		}
	}
	if text, _ := briefingWords(b, "en"); !strings.Contains(text, "aim for 40 last hits at 10:00") {
		t.Errorf("English briefing = %q", text)
	}
}

// Before the horn the briefing says who the match is against, from the draft read off the
// screen, with the player's own record against each hero they have met often enough to count.
func TestTheBriefingSaysWhoTheMatchIsAgainst(t *testing.T) {
	srv, h, _ := newTestServer(t, func(s *config.Settings) { s.Screen.Draft = true })
	cache := t.TempDir()
	os.WriteFile(filepath.Join(cache, "heroes.json"), []byte(`{"35":{"id":35,"localized_name":"Sniper"},"26":{"id":26,"localized_name":"Lion"},"74":{"id":74,"localized_name":"Invoker"}}`), 0o644)
	os.WriteFile(filepath.Join(cache, "items.json"), []byte(`{}`), 0o644)
	data := opendota.New(cache, slog.New(slog.NewTextHandler(io.Discard, nil)))
	t.Cleanup(data.Wait)
	data.SetBaseURL("http://127.0.0.1:1")
	data.Start(t.Context())
	data.WaitReady(t.Context())
	srv.data = data
	for i, result := range []string{"win", "loss", "loss", "unknown"} {
		srv.stats.AppendMatch(model.MatchSummary{MatchID: fmt.Sprint(800 + i), HeroID: 74, Hero: "Invoker", Role: "mid",
			Source: model.SourceLive, Result: result, EndedAt: time.Now().Add(-time.Duration(i+1) * time.Hour), EnemyHeroes: []string{"Sniper", "Axe"}})
	}
	postState(t, h, payload(-90, func(s *gsi.State) {
		s.Hero = &gsi.Hero{}
		s.Map.GameState = gsi.StateHeroSelection
	}))
	seeDraft(t, srv, `{"ours":[74],"theirs":[35,26]}`)
	postState(t, h, payload(-60, func(s *gsi.State) { s.Map.GameState = gsi.StatePreGame }))
	b := srv.snapshot(srv.cfg.Settings()).Briefing
	if b == nil || len(b.Against) != 2 {
		t.Fatalf("briefing = %+v", b)
	}
	if sniper := b.Against[0]; sniper.Name != "Sniper" || sniper.Record() != "1–2" {
		t.Errorf("Sniper = %+v (%q), want 1–2 from the three decided matches", sniper, sniper.Record())
	}
	if lion := b.Against[1]; lion.Name != "Lion" || lion.Record() != "" {
		t.Errorf("Lion = %+v, want no record for a hero never met", lion)
	}
}
