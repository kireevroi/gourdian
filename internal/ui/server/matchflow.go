package server

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"

	"gourdian/internal/coaching/review"
	"gourdian/internal/data/ingest"
	"gourdian/internal/data/stats"
	"gourdian/internal/game/dota"
	"gourdian/internal/game/model"
	"gourdian/internal/sys/config"
)

const (
	// parseWait is how long the trainer keeps waiting for OpenDota to parse a replay. Parsing
	// is usually done in a few minutes, but the queue can be much slower.
	parseWait     = 3 * time.Hour
	resumeWithin  = 24 * time.Hour
	importTimeout = 30 * time.Minute
)

func isOpenDotaMatch(m model.MatchSummary) bool {
	_, err := strconv.ParseInt(m.MatchID, 10, 64)
	return err == nil && m.Real() && m.MatchID != "0"
}

// reviewStatus: Waiting offers a review with live data before the parse; Failed offers a retry.
type reviewStatus struct {
	Text    string `json:"text"`
	MatchID string `json:"match_id,omitempty"`
	Waiting bool   `json:"waiting,omitempty"`
	Failed  bool   `json:"failed,omitempty"`
}

// reviewFailed ends a review the dashboard is showing as under way.
func (s *Server) reviewFailed(matchID string) {
	s.hub.publish("review_status", reviewStatus{Text: "The match review couldn't be written. Check the AI coach, then try again.",
		MatchID: matchID, Failed: true})
}

// checkRanked asks OpenDota what kind of match it was, so the MMR prompt only stays for
// ranked games. The summary is there within a couple of minutes, long before the replay parse.
func (s *Server) checkRanked(matchID string) {
	ctx, cancel := context.WithTimeout(s.bg.Context(), 10*time.Minute)
	defer cancel()
	for wait := 30 * time.Second; ; wait *= 2 {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		match, err := s.data.Match(ctx, matchID)
		if err != nil {
			continue
		}
		s.saveMatchKind(matchID, match.LobbyType, match.GameMode)
		return
	}
}

// saveMatchKind records what OpenDota says the match was. Its lobby type can mark a match ranked
// but never unmark one; the mode is kept so history can leave out Turbo, which pays about double.
func (s *Server) saveMatchKind(matchID string, lobbyType, gameMode int) {
	ranked := lobbyType == rankedLobby
	if err := s.stats.UpdateMatch(matchID, func(row *model.MatchSummary) {
		row.Ranked = row.Ranked || ranked
		row.GameMode = gameMode
		ranked = row.Ranked
	}); err != nil {
		s.log.Warn("save what kind of match it was", "err", err)
	}
	if gameMode == model.GameModeTurbo {
		s.log.Info("match was Turbo; it is kept but left out of targets and averages", "match", matchID)
	}
	s.confirmRanked(matchID, ranked)
}

// afterMatch waits for OpenDota to parse a real match, stores the parsed data and then writes
// the review with it, in the background so the trainer keeps coaching.
func (s *Server) afterMatch(m model.MatchSummary, set config.Settings) {
	if !isOpenDotaMatch(m) {
		if !s.reviewMatch(m, set, false, nil, nil) {
			s.localReview(m, set)
		}
		return
	}
	// A paused coach coming back picks up unreviewed matches, this one included while it waits.
	if !s.followUps.start(m.MatchID) {
		return
	}
	release := func() { s.followUps.finish(m.MatchID) }
	reviewing := set.AI.Review
	if _, _, ok := s.providers.Pick(set.AI.Reviews, set.AI); !ok {
		reviewing = false
	}
	status := func(waited time.Duration) {
		if !reviewing {
			return
		}
		text := "Waiting for OpenDota to parse the replay, then the review is written. This is usually a few minutes, but can take longer."
		if waited >= time.Minute {
			text = fmt.Sprintf("Waiting for OpenDota to parse the replay: %d minutes so far. The review follows as soon as it lands.", int(waited.Minutes()))
		}
		s.hub.publish("review_status", reviewStatus{Text: text, MatchID: m.MatchID, Waiting: true})
	}
	status(0)
	s.bg.Go(func(context.Context) { s.checkRanked(m.MatchID) })
	s.bg.Go(func(ctx context.Context) {
		ctx, cancel := context.WithTimeout(ctx, parseWait)
		defer cancel()
		detail, err := s.matches.Enrich(ctx, m, s.cfg.Settings().AccountID, status)
		switch {
		case s.bg.Context().Err() != nil:
			release()
			return
		case err != nil:
			s.log.Warn("OpenDota match data unavailable", "match", m.MatchID, "err", err)
		case detail.Parsed:
			s.log.Info("parsed match data saved", "match", m.MatchID)
			s.hub.publish("match", m)
		default:
			s.log.Warn("OpenDota didn't parse the replay in time; reviewing with live data", "match", m.MatchID)
		}
		// Reviewed as recorded now: a match that went quiet and came back has its real end by then.
		if row, err := s.stats.Match(m.MatchID); err == nil {
			row.Items = m.Items
			m = row
		}
		if cur := s.cfg.Settings(); !s.reviewMatch(m, cur, false, detail, release) {
			release()
			if !s.localReview(m, cur) && reviewing {
				s.reviewFailed(m.MatchID)
			}
		}
	})
}

// localReview writes the trainer's own review of a match the AI coach can't review, from the
// numbers alone, so a player with no coach connected still gets a focus for the next game. It
// never writes over a review the match already has.
func (s *Server) localReview(m model.MatchSummary, set config.Settings) bool {
	if !set.AI.Review || !m.Real() || !m.Coached() {
		return false
	}
	reviews, err := s.stats.Reviews()
	if err != nil || slices.ContainsFunc(reviews, func(r model.Review) bool { return r.MatchID == m.MatchID }) {
		return false
	}
	in := review.Input{Match: m, Rules: s.engine.Rules()}
	if dota.Core(m.Role) {
		in.LastHits = s.targets.TargetsFor(m.HeroID, m.Role).LastHitMap()
	}
	if recent, err := s.stats.Recent(50); err == nil {
		recent = slices.DeleteFunc(recent, func(r model.MatchSummary) bool { return r.MatchID == m.MatchID })
		in.UsualDeaths = summarize(recent, in.Rules).AvgDeaths
	}
	r, ok := review.Write(in)
	if !ok {
		return false
	}
	now := time.Now()
	r.Date, r.Role = now, reviewRole(m, set)
	if err := s.stats.AppendReview(r.Review); err != nil {
		s.log.Error("save review", "err", err)
		return false
	}
	for i := range r.Goals {
		r.Goals[i].Created, r.Goals[i].Week, r.Goals[i].MatchID = now, model.Week(now), m.MatchID
	}
	if err := s.stats.AppendGoals(r.Goals); err != nil {
		s.log.Error("save goals", "err", err)
	}
	s.engine.SetFocus(r.NextGameFocus)
	s.hub.publish("goals", s.weekProgress(now))
	s.hub.publish("review", r.Review)
	s.log.Info("match reviewed by the trainer, with no AI coach to ask", "match", m.MatchID, "focus", r.NextGameFocus)
	return true
}

// inFlight is the matches whose parse and review are under way, so none is started twice.
type inFlight struct {
	mu  sync.Mutex
	ids map[string]bool
}

func (f *inFlight) start(id string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.ids[id] {
		return false
	}
	if f.ids == nil {
		f.ids = map[string]bool{}
	}
	f.ids[id] = true
	return true
}

func (f *inFlight) finish(id string) {
	f.mu.Lock()
	delete(f.ids, id)
	f.mu.Unlock()
}

// resumePending picks up matches from the last day whose parse or review was cut short by
// quitting the trainer or by the AI coach being paused.
func (s *Server) resumePending() {
	// Turbo counts here too: this is unfinished bookkeeping, not a number about how the
	// player is doing, and a Turbo match has a review and an MMR prompt like any other.
	matches, err := s.stats.MatchesWhere(stats.MatchFilter{Since: time.Now().Add(-resumeWithin), Turbo: true})
	if err != nil {
		return
	}
	reviewed := map[string]bool{}
	if reviews, err := s.stats.Reviews(); err == nil {
		for _, r := range reviews {
			// One the trainer wrote itself is a stand-in, and the AI coach's replaces it.
			reviewed[r.MatchID] = !r.Local
		}
	}
	for _, m := range matches {
		if m.Source == model.SourceLive && !reviewed[m.MatchID] && time.Since(m.EndedAt) < resumeWithin && isOpenDotaMatch(m) {
			s.log.Info("resuming match data and review", "match", m.MatchID)
			s.afterMatch(m, s.cfg.Settings())
		}
	}
}

// rememberAccount stores the Steam account id the first time Dota reports it.
func (s *Server) rememberAccount(accountID string) {
	if accountID == "" || accountID == "0" {
		return
	}
	if s.cfg.Settings().AccountID != "" {
		return // known already; every game-state post asks
	}
	learned := false
	if _, err := s.cfg.Update(func(set *config.Settings) error {
		if set.AccountID == "" {
			set.AccountID, learned = accountID, true
		}
		return nil
	}); err != nil {
		s.log.Error("save account id", "err", err)
		return
	}
	if learned {
		s.log.Info("learned Steam account id", "account", accountID)
	}
}

type importStatus struct {
	Running bool   `json:"running"`
	Done    int    `json:"done"`
	Total   int    `json:"total"`
	Added   int    `json:"added"`
	Error   string `json:"error,omitempty"`
}

func (s *Server) handleImport(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Count int `json:"count"`
	}
	if err := readOptionalJSON(w, r, 1<<10, &body); err != nil {
		http.Error(w, "bad request: "+err.Error(), http.StatusBadRequest)
		return
	}
	count := min(max(body.Count, 1), 100)
	if body.Count == 0 {
		count = 50
	}
	account := s.cfg.Settings().AccountID
	if account == "" {
		http.Error(w, "No Steam account id yet. Play a match with the trainer running, or enter it in Settings.", http.StatusBadRequest)
		return
	}
	if !s.importing.CompareAndSwap(false, true) {
		http.Error(w, "an import is already running", http.StatusConflict)
		return
	}
	s.bg.Go(func(ctx context.Context) {
		defer s.importing.Store(false)
		ctx, cancel := context.WithTimeout(ctx, importTimeout)
		defer cancel()
		s.hub.publish("import_status", importStatus{Running: true})
		added, err := s.matches.Import(ctx, account, count, func(p ingest.ImportProgress) {
			s.hub.publish("import_status", importStatus{Running: true, Done: p.Done, Total: p.Total, Added: p.Added})
		})
		final := importStatus{Added: added}
		if err != nil {
			final.Error = err.Error()
		}
		s.hub.publish("import_status", final)
		s.hub.publish("match", nil)
		s.log.Info("import finished", "added", added, "err", err)
	})
	writeJSON(w, importStatus{Running: true})
}
