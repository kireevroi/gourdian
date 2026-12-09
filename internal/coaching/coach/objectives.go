package coach

import "gourdian/internal/game/dota"

// roshanState is the last Roshan kill the player saw, and which team made it.
type roshanState struct {
	known  bool
	deadAt int
	team   string
	// kills is how often he has died where the trainer saw it; each one shortens the next respawn.
	kills int
}

// aegisState is the Aegis since it was last picked up.
type aegisState struct {
	known   bool
	expires int
	team    string
	mine    bool
	holder  int
	// used is the Aegis having brought its holder back. The player's own shows at once; anyone
	// else's only once they die for good, as coming back prints no kill.
	used bool
}

// glyphState is the clock of each use of your team's Glyph, oldest first.
type glyphState struct {
	uses []int
}

// charges is how many Glyph charges are left at clock: a spent charge starts a recharge, and
// one recharge runs at a time.
func (g glyphState) charges(clock int, t dota.Timings) int {
	left, back := t.GlyphCharges, 0
	refill := func(until int) {
		for left < t.GlyphCharges && back <= until {
			left++
			back += t.GlyphRecharge
		}
	}
	for _, at := range g.uses {
		refill(at)
		if left == 0 {
			continue
		}
		if left == t.GlyphCharges {
			back = at + t.GlyphRecharge
		}
		left--
	}
	refill(clock)
	return left
}

func (g glyphState) ready(clock int, t dota.Timings) bool {
	if n := len(g.uses); n > 0 && clock < g.uses[n-1]+t.GlyphGap {
		return false
	}
	return g.charges(clock, t) > 0
}
