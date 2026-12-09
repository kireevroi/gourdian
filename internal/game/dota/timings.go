package dota

// Timings are in-game clock seconds. They ship with each app version instead of being
// user settings, so updating the app is how they follow a patch.
type Timings struct {
	BountyRuneEvery  int   `json:"bounty_rune_every"`
	WaterRunes       []int `json:"water_runes"`
	PowerRuneFirst   int   `json:"power_rune_first"`
	PowerRuneEvery   int   `json:"power_rune_every"`
	WisdomRuneEvery  int   `json:"wisdom_rune_every"`
	LotusEvery       int   `json:"lotus_every"`
	DayNightEvery    int   `json:"day_night_every"`
	TormentorSpawn   int   `json:"tormentor_spawn"`
	NeutralTiers     []int `json:"neutral_tiers"`
	ShardFrom        int   `json:"shard_from"`
	RoshanRespawnMin int   `json:"roshan_respawn_min"`
	RoshanRespawnMax int   `json:"roshan_respawn_max"`
	// Each Roshan death takes RoshanRespawnStep off his next respawn, down to RoshanRespawnFloor.
	RoshanRespawnStep  int `json:"roshan_respawn_step"`
	RoshanRespawnFloor int `json:"roshan_respawn_floor"`
	AegisDuration      int `json:"aegis_duration"`
	GlyphCharges       int `json:"glyph_charges"`
	GlyphRecharge      int `json:"glyph_recharge"`
	GlyphGap           int `json:"glyph_gap"`
	BuybackFrom        int `json:"buyback_from"`
}

// RoshanRespawn is the window, in seconds after his death, in which Roshan comes back once he
// has died kills times this match.
func (t Timings) RoshanRespawn(kills int) (lo, hi int) {
	lo = max(t.RoshanRespawnMin-t.RoshanRespawnStep*kills, min(t.RoshanRespawnFloor, t.RoshanRespawnMin))
	return lo, lo + t.RoshanRespawnMax - t.RoshanRespawnMin
}

// DefaultTimings are the map timings of patch 7.42a, checked against Valve's patch notes
// (dota2.com/datafeed/patchnotes) on 2026-12-01.
func DefaultTimings() Timings {
	return Timings{
		BountyRuneEvery:    240,                       // 0:00, then every 4:00 since 7.38
		WaterRunes:         []int{120, 240},           // 2:00 and 4:00
		PowerRuneFirst:     360,                       // 6:00
		PowerRuneEvery:     120,                       // then every 2:00
		WisdomRuneEvery:    420,                       // Shrines of Wisdom every 7:00 since 7.38
		LotusEvery:         180,                       // a lotus every 3:00, six at most
		DayNightEvery:      300,                       // day from 0:00, night from 5:00, and so on
		TormentorSpawn:     900,                       // 15:00 since 7.42, then 10:00 after it dies
		NeutralTiers:       []int{0, 900, 1800, 3000}, // four tiers since 7.42: 0, 15, 30 and 50 min
		ShardFrom:          900,                       // Aghanim's Shard goes on sale at 15:00
		RoshanRespawnMin:   480,                       // 8 to 11 minutes after he dies,
		RoshanRespawnMax:   660,
		RoshanRespawnStep:  60,  // a minute sooner for each death since 7.42,
		RoshanRespawnFloor: 300, // never under 5 to 8 minutes
		AegisDuration:      300,
		GlyphCharges:       2, // since 7.42 the Glyph holds charges and a lost building no longer resets it
		GlyphRecharge:      360,
		GlyphGap:           7,
		BuybackFrom:        1800, // coaching choice, not a game rule: keep buyback gold from 30:00
	}
}

// ShardItem is Aghanim's Shard under OpenDota's item names.
const ShardItem = "aghanims_shard"

// ShardCost is what Aghanim's Shard costs when OpenDota's item prices haven't loaded yet.
const ShardCost = 1400
