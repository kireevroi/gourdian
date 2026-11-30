// Package model is the trainer's record of play: matches, their timelines, tips, items, MMR,
// reviews and weekly goals. stats stores them; the coach, the HUD and the AI read them without
// depending on storage.
package model

import "time"

type MatchSummary struct {
	MatchID     string         `json:"match_id"`
	HeroID      int            `json:"hero_id"`
	Hero        string         `json:"hero"`
	Role        string         `json:"role"`
	Team        string         `json:"team"`
	Result      string         `json:"result"`
	EndedAt     time.Time      `json:"ended_at"`
	DurationSec int            `json:"duration_sec"`
	Kills       int            `json:"kills"`
	Deaths      int            `json:"deaths"`
	Assists     int            `json:"assists"`
	LastHits    int            `json:"last_hits"`
	Denies      int            `json:"denies"`
	GPM         int            `json:"gpm"`
	XPM         int            `json:"xpm"`
	LastHitsAt  map[string]int `json:"last_hits_at"`
	DeathClocks []int          `json:"death_clocks"`
	// LastHitsByMinute is OpenDota's per-minute count, for matches the trainer didn't sample live.
	LastHitsByMinute []int          `json:"-"`
	TipCounts        map[string]int `json:"tip_counts"`
	// HabitSeconds is the game time spent in each habit's state, such as without a TP scroll,
	// by rule id. nil for a match from before this was measured, or not watched live.
	HabitSeconds map[string]int `json:"habit_seconds,omitempty"`
	// DeathKinds counts the match's deaths by what was true when they happened, as the Death*
	// constants name; one death can count under several. nil when it wasn't watched live.
	DeathKinds map[string]int `json:"death_kinds,omitempty"`
	// HabitResponse is the usual seconds from a habit's warning to the player fixing it, by
	// rule id, for the habits that were warned about and then fixed.
	HabitResponse map[string]int `json:"habit_response,omitempty"`
	RankTier      int            `json:"rank_tier,omitempty"`
	// GameMode is OpenDota's mode number, 0 until it says; kept since Turbo pays about double.
	GameMode  int    `json:"game_mode,omitempty"`
	Simulated bool   `json:"simulated,omitempty"`
	Ranked    bool   `json:"ranked,omitempty"`
	Source    string `json:"source,omitempty"`

	// Filled in from OpenDota once the replay is parsed.
	Parsed                 bool     `json:"parsed,omitempty"`
	LaneRole               int      `json:"lane_role,omitempty"`
	NetWorth               int      `json:"net_worth,omitempty"`
	HeroDamage             int      `json:"hero_damage,omitempty"`
	TowerDamage            int      `json:"tower_damage,omitempty"`
	ObsPlaced              int      `json:"obs_placed,omitempty"`
	SenPlaced              int      `json:"sen_placed,omitempty"`
	CampsStacked           int      `json:"camps_stacked,omitempty"`
	TeamfightParticipation float64  `json:"teamfight_participation,omitempty"`
	GPMPct                 float64  `json:"gpm_pct,omitempty"`
	LHPct                  float64  `json:"lh_pct,omitempty"`
	HeroDamagePct          float64  `json:"hero_damage_pct,omitempty"`
	EnemyHeroes            []string `json:"enemy_heroes,omitempty"`

	// Items bought during a live match, saved to items.csv rather than matches.csv.
	Items []ItemTiming `json:"-"`

	// Resumed marks a live match that was already recorded when Dota stopped sending updates
	// and that then came back, so this summary replaces the early one.
	Resumed bool `json:"-"`
}

// TakeLive copies what the game itself reported from a later summary of the same match,
// keeping what OpenDota and the player added since.
func (m *MatchSummary) TakeLive(live MatchSummary) {
	m.HeroID, m.Hero, m.Role, m.Team, m.Result, m.EndedAt = live.HeroID, live.Hero, live.Role, live.Team, live.Result, live.EndedAt
	m.DurationSec, m.Kills, m.Deaths, m.Assists = live.DurationSec, live.Kills, live.Deaths, live.Assists
	m.LastHits, m.Denies, m.GPM, m.XPM = live.LastHits, live.Denies, live.GPM, live.XPM
	m.LastHitsAt, m.DeathClocks, m.TipCounts, m.HabitSeconds = live.LastHitsAt, live.DeathClocks, live.TipCounts, live.HabitSeconds
	m.HabitResponse, m.DeathKinds = live.HabitResponse, live.DeathKinds
	if live.RankTier != 0 {
		m.RankTier = live.RankTier
	}
}

// HabitPer10 is the seconds in every ten minutes of the match spent in a habit's state, which
// compares a long game with a short one and doesn't move with how often the warning repeats.
// ok is false when the match didn't measure it.
func (m MatchSummary) HabitPer10(rule string) (float64, bool) {
	if m.HabitSeconds == nil || m.DurationSec <= 0 {
		return 0, false
	}
	return float64(m.HabitSeconds[rule]) * 600 / float64(m.DurationSec), true
}

// GameModeTurbo is the mode that pays double, as OpenDota numbers the modes.
const GameModeTurbo = 23

// Turbo reports a Turbo match, which pays about double, so history leaves it out. A match
// OpenDota hasn't described yet counts as normal, as nearly all are.
func (m MatchSummary) Turbo() bool { return m.GameMode == GameModeTurbo }

const (
	SourceLive     = "live"
	SourceOpenDota = "opendota"
	SourceSim      = "sim"
	SourcePractice = "practice" // lobby and bot games
	// SourceGSI marks item timings the trainer saw live, as opposed to OpenDota's.
	SourceGSI = "gsi"
)

// Real reports whether a match counts toward trends: not simulated and not practice.
func (m MatchSummary) Real() bool { return !m.Simulated && m.Source != SourcePractice }

// Coached is a match the trainer watched, so it has tips; imported history has only the scoreboard.
func (m MatchSummary) Coached() bool { return m.Source != SourceOpenDota }

type ItemTiming struct {
	MatchID string `json:"match_id"`
	Hero    string `json:"hero"`
	Item    string `json:"item"`
	Time    int    `json:"time"`
	Source  string `json:"source"`
}

type Sample struct {
	MatchID  string `json:"match_id"`
	Clock    int    `json:"clock"`
	Gold     int    `json:"gold"`
	GPM      int    `json:"gpm"`
	XPM      int    `json:"xpm"`
	LastHits int    `json:"last_hits"`
	Denies   int    `json:"denies"`
	Kills    int    `json:"kills"`
	Deaths   int    `json:"deaths"`
	Assists  int    `json:"assists"`
	Level    int    `json:"level"`
	Alive    bool   `json:"alive"`
}

type TipRecord struct {
	At       time.Time
	MatchID  string
	Clock    int
	Rule     string
	Category string
	Severity string
	Habit    bool
	Text     string
}

type MMREntry struct {
	Date    time.Time `json:"date"`
	MMR     int       `json:"mmr"`
	Note    string    `json:"note,omitempty"`
	MatchID string    `json:"match_id,omitempty"`
}

type Review struct {
	Date          time.Time `json:"date"`
	MatchID       string    `json:"match_id"`
	Hero          string    `json:"hero"`
	HeroID        int       `json:"hero_id,omitempty"`
	Role          string    `json:"role,omitempty"`
	Result        string    `json:"result"`
	Summary       string    `json:"summary"`
	FollowedFocus string    `json:"followed_focus,omitempty"`
	Strengths     []string  `json:"strengths"`
	Improve       []string  `json:"improve"`
	NextGameFocus string    `json:"next_game_focus"`
	// Local marks a review the trainer wrote itself from the numbers, with no AI coach to ask.
	Local bool `json:"local,omitempty"`
}

// What was true when the player died, for DeathKinds.
const (
	DeathEnemySide = "enemy_side" // on the enemy's half of the map
	DeathNight     = "night"      // at night
	DeathNoTP      = "no_tp"      // carrying no TP scroll
	DeathWithGold  = "with_gold"  // holding a lot of gold that a death takes a share of
	DeathNoBuyback = "no_buyback" // late in the game without the gold to buy back
)

// DeathKindOrder is the order the kinds are listed in, the most telling first.
var DeathKindOrder = []string{DeathEnemySide, DeathNoBuyback, DeathWithGold, DeathNoTP, DeathNight}

// DeathKindWords says a kind as the end of "3 of your 7 deaths were ...".
var DeathKindWords = map[string]string{
	DeathEnemySide: "on the enemy's side of the map", DeathNight: "at night", DeathNoTP: "without a TP scroll",
	DeathWithGold: "with 600 or more unreliable gold unspent", DeathNoBuyback: "after 30:00 without buyback gold",
}
