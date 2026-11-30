package server

import (
	"strings"
	"testing"
	"time"

	"gourdian/internal/game/model"
)

// A match recorded when Dota went quiet is replaced by its real end, keeping what was added since.
func TestResumedMatchReplacesItsRecord(t *testing.T) {
	srv, _, _ := newTestServer(t, nil)
	early := model.MatchSummary{MatchID: "local-test", Source: model.SourcePractice, HeroID: 1, Hero: "Anti-Mage",
		Role: "carry", Result: "unknown", EndedAt: time.Now(), DurationSec: 600, Kills: 1}
	srv.recordMatch(&early, srv.cfg.Settings())
	if err := srv.stats.UpdateMatch("local-test", func(m *model.MatchSummary) { m.Ranked = true }); err != nil {
		t.Fatal(err)
	}
	final := early
	final.Result, final.DurationSec, final.Kills, final.Resumed = "win", 1800, 9, true
	srv.recordMatch(&final, srv.cfg.Settings())
	got, err := srv.stats.Match("local-test")
	if err != nil {
		t.Fatal(err)
	}
	if got.Result != "win" || got.DurationSec != 1800 || got.Kills != 9 || !got.Ranked {
		t.Fatalf("recorded %+v", got)
	}
}

// A paused coach coming back while a match still waits for its parse must not start a second
// wait, which would end in a second review.
func TestAMatchIsFollowedUpOnce(t *testing.T) {
	srv, _, _ := newTestServer(t, nil)
	m := model.MatchSummary{MatchID: "7000000001", Source: model.SourceLive, HeroID: 1, Hero: "Anti-Mage",
		Role: "carry", Result: "win", EndedAt: time.Now(), DurationSec: 1800}
	srv.afterMatch(m, srv.cfg.Settings())
	if srv.followUps.start(m.MatchID) {
		t.Fatal("the match waiting for its parse could be followed up again")
	}
	srv.followUps.finish(m.MatchID)
	if !srv.followUps.start(m.MatchID) {
		t.Fatal("a finished follow-up still blocks the next one")
	}
}

// With no AI coach connected the trainer reviews the match itself, once, and when a coach does
// review it later that review takes the stand-in's place instead of sitting beside it.
func TestTheTrainerReviewsAMatchWhenNoCoachCan(t *testing.T) {
	srv, _, _ := newTestServer(t, nil)
	m := model.MatchSummary{MatchID: "local-test", Source: model.SourcePractice, HeroID: 1, Hero: "Anti-Mage", Role: "carry",
		Result: "loss", EndedAt: time.Now(), DurationSec: 2400, Deaths: 12, TipCounts: map[string]int{},
		HabitSeconds: map[string]int{}, DeathKinds: map[string]int{model.DeathEnemySide: 8}}
	set := srv.cfg.Settings()
	if srv.localReview(m, set) {
		t.Fatal("a practice match was reviewed")
	}
	m.MatchID, m.Source = "local-real", model.SourceLive
	if !srv.localReview(m, set) {
		t.Fatal("the match wasn't reviewed")
	}
	if srv.localReview(m, set) {
		t.Error("the match was reviewed a second time")
	}
	reviews, _ := srv.stats.Reviews()
	if len(reviews) != 1 || !reviews[0].Local || !strings.Contains(reviews[0].Improve[0], "8 of them were on the enemy's side of the map") {
		t.Fatalf("reviews = %+v", reviews)
	}
	if err := srv.stats.AppendReview(model.Review{MatchID: m.MatchID, Date: time.Now(), Summary: "from the coach", NextGameFocus: "x"}); err != nil {
		t.Fatal(err)
	}
	if reviews, _ = srv.stats.Reviews(); len(reviews) != 1 || reviews[0].Local || reviews[0].Summary != "from the coach" {
		t.Errorf("after the coach's review: %+v", reviews)
	}
}
