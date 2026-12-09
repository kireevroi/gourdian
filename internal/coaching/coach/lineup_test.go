package coach

import (
	"strings"
	"testing"

	"gourdian/internal/data/opendota"
	"gourdian/internal/game/dota"
	"gourdian/internal/game/gsi"
	"gourdian/internal/sys/config"
)

type lineupData struct{ fakeData }

var lineupHeroes = map[int]opendota.HeroInfo{
	1:  {ID: 1, Name: "npc_dota_hero_antimage", LocalizedName: "Anti-Mage", Roles: []string{"Carry", "Escape"}},
	32: {ID: 32, Name: "npc_dota_hero_riki", LocalizedName: "Riki", Roles: []string{"Carry", "Escape", "Disabler"}},
	26: {ID: 26, Name: "npc_dota_hero_lion", LocalizedName: "Lion", Roles: []string{"Support", "Disabler", "Nuker"}},
	27: {ID: 27, Name: "npc_dota_hero_shadow_shaman", LocalizedName: "Shadow Shaman", Roles: []string{"Support", "Disabler", "Pusher"}},
	44: {ID: 44, Name: "npc_dota_hero_phantom_assassin", LocalizedName: "Phantom Assassin", Roles: []string{"Carry", "Escape"}},
	5:  {ID: 5, Name: "npc_dota_hero_crystal_maiden", LocalizedName: "Crystal Maiden", Roles: []string{"Support", "Disabler"}},
}

func (lineupData) Hero(id int) (opendota.HeroInfo, bool) { h, ok := lineupHeroes[id]; return h, ok }
func (lineupData) Items() map[string]opendota.ItemInfo {
	return map[string]opendota.ItemInfo{"black_king_bar": {DName: "Black King Bar"}, "monkey_king_bar": {DName: "Monkey King Bar"}}
}

// against plays a stretch with the draft read as these enemies, and every rule switched on.
func against(role string, enemies []int, from, to int, mutate func(*gsi.State)) []Tip {
	e := newEngine(lineupData{})
	set := settings(role)
	set.DisabledRules = nil
	tips := e.Update(state(from), set).Tips
	e.SetLineup("123", []int{1, 5}, enemies)
	return append(tips, play(e, set, from+1, to, mutate)...)
}

func TestSupportIsToldToCarryDetection(t *testing.T) {
	got := byRule(against(dota.HardSupport, []int{32, 26}, 290, 400, nil), "enemy_invisible")
	if len(got) != 1 || got[0].Text != "They have Riki: carry Dust or Sentry Wards" {
		t.Fatalf("tips = %+v", got)
	}
	withDust := func(s *gsi.State) { s.Items = map[string]gsi.Item{"slot0": {Name: "item_dust"}} }
	if got := byRule(against(dota.HardSupport, []int{32, 26}, 290, 400, withDust), "enemy_invisible"); len(got) != 0 {
		t.Fatalf("carrying dust: %+v", got)
	}
	if got := byRule(against(dota.HardSupport, []int{26, 27}, 290, 400, nil), "enemy_invisible"); len(got) != 0 {
		t.Fatalf("nobody invisible: %+v", got)
	}
	if got := byRule(against(dota.Carry, []int{32}, 290, 400, nil), "enemy_invisible"); len(got) != 0 {
		t.Fatalf("a carry isn't asked to buy detection: %+v", got)
	}
}

func TestCoreIsPointedAtTheItemTheirDraftAsksFor(t *testing.T) {
	got := byRule(against(dota.Carry, []int{32, 26, 27, 44}, 1190, 1210, nil), "enemy_disables")
	if len(got) != 1 || got[0].Text != "Riki, Lion and Shadow Shaman can all disable you: plan a Black King Bar" {
		t.Fatalf("disables = %+v", got)
	}
	if got := byRule(against(dota.Carry, []int{32, 26, 44}, 1190, 1210, nil), "enemy_disables"); len(got) != 0 {
		t.Fatalf("two disablers: %+v", got)
	}
	got = byRule(against(dota.Carry, []int{44, 26}, 1490, 1510, nil), "enemy_evasive")
	if len(got) != 1 || !strings.HasPrefix(got[0].Text, "Phantom Assassin dodges attacks") {
		t.Fatalf("evasive = %+v", got)
	}
}

func TestNothingIsSaidAboutALineupThatWasNotRead(t *testing.T) {
	e := newEngine(lineupData{})
	set := settings(dota.HardSupport)
	set.DisabledRules = nil
	for _, tip := range play(e, set, 290, 1510, nil) {
		if strings.HasPrefix(tip.Rule, "enemy_") {
			t.Fatalf("no draft was read: %+v", tip)
		}
	}
	// A line-up kept for another match says nothing about this one.
	e = newEngine(lineupData{})
	e.Update(state(290), set)
	e.SetLineup("another", nil, []int{32})
	if got := byRule(play(e, set, 291, 400, nil), "enemy_invisible"); len(got) != 0 {
		t.Fatalf("another match's draft: %+v", got)
	}
}

func TestLineupValues(t *testing.T) {
	e := newEngine(lineupData{})
	set := settings(dota.Mid)
	e.Update(state(100), set)
	e.SetLineup("123", []int{1, 5}, []int{32, 26})
	e.Update(state(101), set)
	spec := RuleSpec{Name: "x", Category: "items", Match: "all", When: Trigger{Type: WhenChange},
		Then: AlertSpec{Text: "x", Severity: "info"},
		If: []Cond{
			{Field: "enemy_known", Op: "true"},
			{Field: "enemy_has", Arg: "riki", Op: "true"},
			{Field: "enemy_has", Arg: "antimage", Op: "false"},
			{Field: "enemy_with", Arg: "disabler", Op: "eq", Num: 2},
			{Field: "ally_has", Arg: "crystal_maiden", Op: "true"},
			{Field: "ally_has", Arg: "antimage", Op: "false"}, // the player's own hero is no ally
			{Field: "ally_with", Arg: "support", Op: "eq", Num: 1},
			{Field: "enemy_names", Op: "is", Text: "Riki and Lion"},
		}}
	if err := spec.Validate(); err != nil {
		t.Fatal(err)
	}
	results, all, err := e.CheckSpec(spec, set)
	if err != nil || !all {
		t.Fatalf("conditions = %+v, %v", results, err)
	}
	spec.If = []Cond{{Field: "enemy_with", Arg: "sneaky", Op: "ge", Num: 1}}
	if err := spec.Validate(); err == nil {
		t.Fatal("an unknown trait must be refused")
	}
}

func TestRuleReplayIsGivenTheSavedEnemies(t *testing.T) {
	spec := RuleSpec{Name: "x", Category: "items", Match: "all", When: Trigger{Type: WhenChange}, Once: true,
		Then: AlertSpec{Text: "They have {enemy_names}", Severity: "info"},
		If:   []Cond{{Field: "enemy_has", Arg: "riki", Op: "true"}}}
	states := func(yield func(*gsi.State) bool) {
		for clock := 100; clock < 110; clock++ {
			if !yield(state(clock)) {
				return
			}
		}
	}
	saved := func(id string) []int {
		if id == "123" {
			return []int{32}
		}
		return nil
	}
	if tips := TestSpec(lineupData{}, spec, config.Default().Settings, states, saved); len(tips) != 1 || tips[0].Text != "They have Riki" {
		t.Fatalf("tips = %+v", tips)
	}
	if tips := TestSpec(lineupData{}, spec, config.Default().Settings, states, nil); len(tips) != 0 {
		t.Fatalf("no saved line-up: %+v", tips)
	}
}
