package server

import (
	"cmp"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"time"

	"gourdian/internal/coaching/coach"
	"gourdian/internal/coaching/drill"
	"gourdian/internal/coaching/tilt"
	"gourdian/internal/data/stats"
	"gourdian/internal/game/model"
)

type Habit struct {
	Rule     string  `json:"rule"`
	Label    string  `json:"label"`
	Advice   string  `json:"advice"`
	PerMatch float64 `json:"per_match"`
	// Timed says PerMatch is seconds in every ten minutes spent in the habit's state.
	Timed   bool `json:"timed,omitempty"`
	Matches int  `json:"matches"`
}

type summary struct {
	Habits        []Habit `json:"habits"`
	Sample        int     `json:"sample"`
	FromSimulated bool    `json:"from_simulated"`
	WinRate       float64 `json:"win_rate"`
	AvgDeaths     float64 `json:"avg_deaths"`
	AvgGPM        float64 `json:"avg_gpm"`
	AvgLH10       float64 `json:"avg_lh10"`
}

const habitSample = 10

// summarize describes the last few real matches, falling back to simulated ones so the
// dashboard has something to show before the first real game.
func summarize(recent []model.MatchSummary, rules []coach.Rule) summary {
	var sum summary
	var sample []model.MatchSummary
	for _, m := range recent {
		if m.Real() && len(sample) < habitSample {
			sample = append(sample, m)
		}
	}
	if len(sample) == 0 {
		sample, sum.FromSimulated = recent[:min(len(recent), habitSample)], len(recent) > 0
	}
	sum.Sample = len(sample)
	sum.Habits = habits(slices.DeleteFunc(slices.Clone(sample), func(m model.MatchSummary) bool { return !m.Coached() }), rules)
	var wins, decided, lh10n int
	for _, m := range sample {
		sum.AvgDeaths += float64(m.Deaths)
		sum.AvgGPM += float64(m.GPM)
		if lh, ok := m.LastHitsAt["10:00"]; ok {
			sum.AvgLH10 += float64(lh)
			lh10n++
		}
		if m.Result != "unknown" {
			decided++
			if m.Result == "win" {
				wins++
			}
		}
	}
	if n := float64(len(sample)); n > 0 {
		sum.AvgDeaths /= n
		sum.AvgGPM /= n
	}
	if lh10n > 0 {
		sum.AvgLH10 /= float64(lh10n)
	}
	if decided > 0 {
		sum.WinRate = float64(wins) / float64(decided)
	}
	return sum
}

func habits(sample []model.MatchSummary, rules []coach.Rule) []Habit {
	var out []Habit
	for _, r := range rules {
		if r.Advice == "" {
			continue
		}
		h := Habit{Rule: r.ID, Label: cmp.Or(r.Habit, r.Label), Advice: r.Advice}
		fires := make(map[string]int, len(sample))
		for _, m := range sample {
			fires[m.MatchID] = m.TipCounts[r.ID]
		}
		_, values, _ := drill.Measure(r, sample, fires)
		h.PerMatch, h.Timed = drill.Average(r, sample, fires)
		for _, v := range values {
			if v > 0 {
				h.Matches++
			}
		}
		if h.PerMatch == 0 {
			continue
		}
		out = append(out, h)
	}
	slices.SortStableFunc(out, func(a, b Habit) int {
		return cmp.Compare(drill.Weight(b.PerMatch, b.Timed), drill.Weight(a.PerMatch, a.Timed))
	})
	return out[:min(len(out), 5)]
}

func (s *Server) handleHistory(w http.ResponseWriter, r *http.Request) {
	// Recent leaves Turbo out, which is what this is for: the habits and averages it feeds
	// describe a normal game.
	recent, err := s.stats.Recent(50)
	if err != nil {
		s.failed(w, http.StatusInternalServerError, "couldn't read your recent matches", err)
		return
	}
	// Turbo counts towards a sitting as it does towards a break: a run of games is a run of games.
	var session *tilt.Session
	if all, err := s.stats.MatchesWhere(stats.MatchFilter{Since: time.Now().Add(-24 * time.Hour), Turbo: true}); err == nil {
		mmr, _ := s.stats.MMR()
		session = tilt.Sitting(all, mmr, time.Now(), s.cfg.Settings().Language)
	}
	writeJSON(w, struct {
		Matches []model.MatchSummary `json:"matches"`
		Session *tilt.Session        `json:"session,omitempty"`
		summary
	}{recent[:min(len(recent), 20)], session, summarize(recent, s.engine.Rules())})
}

type statsFile struct {
	Name     string    `json:"name"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
}

type ruleLabel struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type statsResponse struct {
	Dir     string               `json:"dir"`
	Files   []statsFile          `json:"files"`
	Matches []model.MatchSummary `json:"matches"`
	MMR     []model.MMREntry     `json:"mmr"`
	Habits  []ruleLabel          `json:"habits"`
	// LastHitsByMinute maps match id to last hits at each minute (-1 where no sample was taken).
	LastHitsByMinute map[string][]int `json:"last_hits_by_minute"`
}

func (s *Server) handleStats(w http.ResponseWriter, r *http.Request) {
	resp := statsResponse{Dir: s.stats.Dir(), LastHitsByMinute: map[string][]int{}}
	var err error
	if resp.Matches, err = s.stats.Matches(); err != nil {
		s.failed(w, http.StatusInternalServerError, "couldn't read your match history", err)
		return
	}
	if resp.MMR, err = s.stats.MMR(); err != nil {
		s.failed(w, http.StatusInternalServerError, "couldn't read your MMR log", err)
		return
	}
	timeline, err := s.stats.Timeline()
	if err != nil {
		s.failed(w, http.StatusInternalServerError, "couldn't read your match timelines", err)
		return
	}
	for _, x := range timeline {
		minute := x.Clock / 60
		if minute > 90 {
			continue
		}
		curve := resp.LastHitsByMinute[x.MatchID]
		for len(curve) <= minute {
			curve = append(curve, -1)
		}
		curve[minute] = x.LastHits
		resp.LastHitsByMinute[x.MatchID] = curve
	}
	for _, m := range resp.Matches {
		if _, sampled := resp.LastHitsByMinute[m.MatchID]; !sampled && len(m.LastHitsByMinute) > 0 {
			resp.LastHitsByMinute[m.MatchID] = m.LastHitsByMinute
		}
	}
	for _, name := range stats.Files {
		if fi, err := os.Stat(filepath.Join(s.stats.Dir(), name)); err == nil {
			resp.Files = append(resp.Files, statsFile{Name: name, Size: fi.Size(), Modified: fi.ModTime()})
		}
	}
	for _, rule := range s.engine.Rules() {
		if rule.Advice != "" {
			resp.Habits = append(resp.Habits, ruleLabel{rule.ID, cmp.Or(rule.Habit, rule.Label)})
		}
	}
	writeJSON(w, resp)
}

func (s *Server) handleStatsFile(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !slices.Contains(stats.Files, name) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	http.ServeFile(w, r, filepath.Join(s.stats.Dir(), name))
}
