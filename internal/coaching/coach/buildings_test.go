package coach

import (
	"strings"
	"testing"

	"gourdian/internal/game/dota"
	"gourdian/internal/game/gsi"
)

// push drops the mid tier 1 tower from full to 30% over 20 seconds, starting at 10:00.
func push(s *gsi.State) {
	hp := 1800
	if c := s.Map.ClockTime; c >= 600 {
		hp = max(540, 1800-(c-600)*63)
	}
	s.Buildings = map[string]map[string]gsi.Building{"radiant": {
		"dota_goodguys_tower1_mid": {Health: hp, MaxHealth: 1800},
		"dota_goodguys_tower2_mid": {Health: 2500, MaxHealth: 2500},
		"good_rax_melee_mid":       {Health: 2200, MaxHealth: 2200},
		"dota_goodguys_tower3_mid": {Health: 2500, MaxHealth: 2500},
	}}
}

func TestGlyphWhenATowerIsPushedHard(t *testing.T) {
	got := byRule(play(newEngine(nil), settings(dota.Mid), 590, 640, push), "glyph")
	if len(got) != 1 || !strings.Contains(got[0].Text, "mid tier 1 tower is dropping fast") || got[0].Severity != Urgent {
		t.Fatalf("glyph tips = %+v", got)
	}
	// A creep wave chipping the tower is not a reason to Glyph.
	slow := func(s *gsi.State) {
		hp := 1800 - max(0, s.Map.ClockTime-600)*5
		s.Buildings = map[string]map[string]gsi.Building{"radiant": {"dota_goodguys_tower1_mid": {Health: hp, MaxHealth: 1800}}}
	}
	if got := byRule(play(newEngine(nil), settings(dota.Mid), 590, 700, slow), "glyph"); len(got) != 0 {
		t.Fatalf("a slow chip triggered the glyph: %+v", got)
	}
}

func TestGlyphInRussianNamesTheBuilding(t *testing.T) {
	e := newEngine(nil)
	e.SetLanguage("ru")
	set := settings(dota.Mid)
	set.Language = "ru"
	got := byRule(play(e, set, 590, 640, push), "glyph")
	if len(got) != 1 || !strings.Contains(got[0].Text, "башня 1-го тира на миде") {
		t.Fatalf("russian glyph tip = %+v", got)
	}
	// Without a Russian voice the English line is spoken, so it must name the tower in English.
	if got[0].SpeechEN != "Glyph your mid tier 1 tower" {
		t.Fatalf("english fallback = %q", got[0].SpeechEN)
	}
}

func TestBuybackToDefend(t *testing.T) {
	dead := func(s *gsi.State) {
		s.Hero.Alive, s.Hero.RespawnSeconds = false, 45
		s.Hero.BuybackCost, s.Player.Gold = 1500, 3000
		hp := 2500 - max(0, s.Map.ClockTime-1800)*40
		s.Buildings = map[string]map[string]gsi.Building{"radiant": {"dota_goodguys_tower3_mid": {Health: hp, MaxHealth: 2500}}}
	}
	got := byRule(play(newEngine(nil), settings(dota.Carry), 1800, 1830, dead), "buyback_defend")
	if len(got) != 1 || !strings.Contains(got[0].Text, "mid tier 3 tower is under attack") {
		t.Fatalf("buyback tips = %+v", got)
	}
}

func TestNoGlyphTipWhileYourGlyphHasNoCharge(t *testing.T) {
	// GSI lists the newest event first.
	pushWith := func(events ...gsi.Event) func(*gsi.State) {
		return func(s *gsi.State) {
			push(s)
			for _, ev := range events {
				if ev.GameTime <= s.Map.GameTime {
					s.Events = append([]gsi.Event{ev}, s.Events...)
				}
			}
		}
	}
	glyphs := func(events ...gsi.Event) []Tip {
		return byRule(play(newEngine(nil), settings(dota.Mid), 585, 640, pushWith(events...)), "glyph")
	}
	ours := chat(590, `{"type":"CHAT_MESSAGE_GLYPH_USED","playerid1":2,"time":590.4}`)
	again := chat(598, `{"type":"CHAT_MESSAGE_GLYPH_USED","playerid1":2,"time":598.2}`)
	if got := glyphs(ours); len(got) != 1 || got[0].Clock < 597 {
		t.Fatalf("one use leaves a charge, ready 7 seconds later: %+v", got)
	}
	if got := glyphs(ours, again); len(got) != 0 {
		t.Fatalf("both charges are spent: %+v", got)
	}
	if got := glyphs(chat(590, `{"type":"CHAT_MESSAGE_GLYPH_USED","playerid1":3,"time":590.4}`)); len(got) != 1 {
		t.Fatalf("the enemy's Glyph isn't yours: %+v", got)
	}
	lost := chat(600, `{"type":"CHAT_MESSAGE_TOWER_KILL","value":3,"playerid1":7,"value3":1,"time":600.5}`)
	if got := glyphs(ours, again, lost); len(got) != 0 {
		t.Fatalf("since 7.42 a lost tower doesn't bring the Glyph back: %+v", got)
	}
}

func TestGlyphCharges(t *testing.T) {
	tm := dota.DefaultTimings()
	g := glyphState{uses: []int{100, 200}}
	for clock, want := range map[int]int{50: 2, 150: 1, 300: 0, 459: 0, 460: 1, 819: 1, 820: 2} {
		if got := (glyphState{uses: usesUntil(g.uses, clock)}).charges(clock, tm); got != want {
			t.Errorf("charges at %d = %d, want %d", clock, got, want)
		}
	}
	if g.ready(205, tm) || (glyphState{uses: []int{100}}).ready(105, tm) || !(glyphState{uses: []int{100}}).ready(107, tm) {
		t.Error("a Glyph is ready 7 seconds after the last one, while a charge is left")
	}
}

func usesUntil(uses []int, clock int) []int {
	var out []int
	for _, u := range uses {
		if u <= clock {
			out = append(out, u)
		}
	}
	return out
}
