package coach

import (
	"slices"
	"strings"

	"gourdian/internal/data/opendota"
)

// Trait is something about a hero that a rule can count a side's heroes by.
type Trait struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// Traits are OpenDota's role tags, then the ones kept by hand in handTraits.
var Traits = []Trait{
	{"disabler", "Disabler"}, {"nuker", "Nuker"}, {"durable", "Durable"}, {"escape", "Escape"},
	{"initiator", "Initiator"}, {"pusher", "Pusher"}, {"carry", "Carry"}, {"support", "Support"},
	{"invisible", "Turns invisible"}, {"evasive", "Dodges attacks"},
}

// handTraits are the traits OpenDota has no role for, by hero short name. They follow the
// heroes' abilities, so a patch that reworks one is a reason to look here.
var handTraits = map[string][]string{
	"invisible": strings.Fields(`riki bounty_hunter clinkz nyx_assassin weaver templar_assassin invoker mirana
		sand_king treant`),
	"evasive": strings.Fields(`phantom_assassin windrunner brewmaster`),
}

func knownTrait(id string) bool {
	return slices.ContainsFunc(Traits, func(t Trait) bool { return t.ID == id })
}

// heroKey is a hero's short name, the way rules name one: "riki" for npc_dota_hero_riki.
func heroKey(h opendota.HeroInfo) string { return strings.TrimPrefix(h.Name, "npc_dota_hero_") }

func hasTrait(h opendota.HeroInfo, trait string) bool {
	if slices.Contains(handTraits[trait], heroKey(h)) {
		return true
	}
	return slices.ContainsFunc(h.Roles, func(r string) bool { return strings.EqualFold(r, trait) })
}

// lineup is the other heroes on one side, as the draft was read off the screen: nothing when
// it wasn't, which leaves every rule about them silent.
type lineup struct {
	match           string
	allies, enemies []int
}

// SetLineup tells the rules who is in the match. Either side may include the player's own hero.
func (e *Engine) SetLineup(matchID string, allies, enemies []int) {
	e.mu.Lock()
	e.lineup = lineup{match: matchID, allies: slices.Clone(allies), enemies: slices.Clone(enemies)}
	e.mu.Unlock()
}

// side is the enemy heroes, or the player's allies without the player.
func (c *Ctx) side(enemy bool) []opendota.HeroInfo {
	if c.data == nil || c.m == nil || c.lineup.match != c.m.id {
		return nil
	}
	ids := c.lineup.allies
	if enemy {
		ids = c.lineup.enemies
	}
	var out []opendota.HeroInfo
	for _, id := range ids {
		if c.S.Hero != nil && id == c.S.Hero.ID {
			continue
		}
		if h, ok := c.data.Hero(id); ok {
			out = append(out, h)
		}
	}
	return out
}

func (c *Ctx) sideHas(enemy bool, hero string) bool {
	return slices.ContainsFunc(c.side(enemy), func(h opendota.HeroInfo) bool { return heroKey(h) == hero })
}

// sideWith is the heroes of a side carrying a trait; an empty trait is all of them.
func (c *Ctx) sideWith(enemy bool, trait string) []opendota.HeroInfo {
	all := c.side(enemy)
	if trait == "" {
		return all
	}
	return slices.DeleteFunc(all, func(h opendota.HeroInfo) bool { return !hasTrait(h, trait) })
}

// named lists heroes the way a sentence does: "Riki, Clinkz and Weaver".
func (c *Ctx) named(heroes []opendota.HeroInfo) string {
	names := make([]string, len(heroes))
	for i, h := range heroes {
		names[i] = h.LocalizedName
	}
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	and := " and "
	if c.Settings.Language == "ru" {
		and = " и "
	}
	return strings.Join(names[:len(names)-1], ", ") + and + names[len(names)-1]
}

var lineupFields = []Field{
	{ID: "enemy_known", Label: "The enemy line-up is known", Group: "Line-ups", Type: "bool",
		Help: "Needs \"Read the enemy picks off your screen\" switched on; without it nothing about the line-ups is ever true.",
		flag: flag(func(c *Ctx) bool { return len(c.side(true)) > 0 })},
	{ID: "enemy_has", Label: "The enemy has the hero", Group: "Line-ups", Type: "bool", Arg: "hero",
		flag: func(c *Ctx, arg string) bool { return c.sideHas(true, arg) }},
	{ID: "enemy_with", Label: "Enemy heroes that are", Group: "Line-ups", Type: "number", Arg: "trait",
		Help: "How many of the enemy heroes carry the trait. Roles come from OpenDota; invisibility and evasion are kept by hand.",
		num:  func(c *Ctx, arg string) float64 { return f64(len(c.sideWith(true, arg))) }},
	{ID: "enemy_named", Label: "Names of the enemy heroes that are", Group: "Line-ups", Type: "text", Arg: "trait",
		text: func(c *Ctx, arg string) string { return c.named(c.sideWith(true, arg)) }},
	{ID: "enemy_names", Label: "Names of the enemy heroes", Group: "Line-ups", Type: "text",
		text: func(c *Ctx, _ string) string { return c.named(c.side(true)) }},
	{ID: "ally_has", Label: "Your team has the hero", Group: "Line-ups", Type: "bool", Arg: "hero",
		flag: func(c *Ctx, arg string) bool { return c.sideHas(false, arg) }},
	{ID: "ally_with", Label: "Allied heroes that are", Group: "Line-ups", Type: "number", Arg: "trait",
		num: func(c *Ctx, arg string) float64 { return f64(len(c.sideWith(false, arg))) }},
}
