// Package feed keeps the Favorites of sites whose plugins answer "feed": the creators followed on each site, their
// works and checks of them now and then, more often for creators with recent works. Favorites is read from here, so
// opening it fetches nothing but the info of works shown for the first time.
package feed

import (
	"context"
	"log"
	"math/rand/v2"
	"strings"
	"sync"
	"time"

	"poruneko/internal/model"
	"poruneko/internal/site"
)

const (
	// defaultPerMinute is how many creators are asked about in a minute when the plugin does not say
	defaultPerMinute = 20
	// importPerMinute is how many creators are taken in for the first time in a minute at most (slowly, behind checks)
	importPerMinute = 10
	// activeFor is how long checks go on after Favorites was opened while the site's own checks are off
	activeFor = 10 * time.Minute
	// pause is the first wait after a site answered 429; it doubles each time up to maxPause
	pause    = 5 * time.Minute
	maxPause = 2 * time.Hour
	// defaultInfoMB is how much work info is kept when the settings do not say
	defaultInfoMB = 50
)

// Feed is the feeds of every site
type Feed struct {
	db *db

	// Source is the site's feed (nil when the site has none now)
	Source func(id model.SiteID) site.FeedSource
	// Settings are the app's settings now
	Settings func() model.Settings
	// OnChange is told a site's status when it changed (works found, creators taken in, a pause)
	OnChange func(id model.SiteID, s model.FeedStatus)
	// Had reports whether the user has a work found already: it or another version of it is bookmarked (g: its
	// info, nil when not kept). Such works are not counted new
	Had func(id model.SiteID, work string, g *model.GallerySummary) bool
	// Shown tells which of the works found new Favorites lists by what it was last shown by (view: what SetView
	// was given; works: their info, nil when not kept). Those it leaves out are not counted new; nil counts all
	Shown func(id model.SiteID, view string, works map[string]*model.GallerySummary) map[string]bool

	ctx     context.Context
	mu      sync.Mutex
	runners map[model.SiteID]*runner
}

// Open opens (or makes) the feed's database at path
func Open(ctx context.Context, path string) (*Feed, error) {
	d, err := openDB(path)
	if err != nil {
		return nil, err
	}
	// a creator taken in with no cursor gave nothing to ask on from (a plugin that could not find it): taken in again
	if _, err := d.Exec(`UPDATE creators SET imported = 0 WHERE imported = 1 AND cursor = ''`); err != nil {
		log.Printf("[feed] %v", err)
	}
	f := &Feed{db: d, ctx: ctx, runners: map[model.SiteID]*runner{}}
	go f.trimEvery(time.Hour)
	return f, nil
}

// Close stops the checks and closes the database
func (f *Feed) Close() {
	f.mu.Lock()
	for _, r := range f.runners {
		r.stop()
	}
	f.runners = map[model.SiteID]*runner{}
	f.mu.Unlock()
	f.db.Close()
}

// Follow makes tags the creators followed on a site and starts its checks (new creators are taken in slowly)
func (f *Feed) Follow(id model.SiteID, tags []string) {
	changed, err := f.db.setCreators(id, tags)
	if err != nil {
		log.Printf("[feed] %s: creators: %v", id, err)
		return
	}
	r := f.runner(id)
	if changed {
		r.wake()
		f.changed(id)
	}
}

// Stop stops a site's checks (its plugin is gone, or its Favorites is no longer a feed); what is kept stays
func (f *Feed) Stop(id model.SiteID) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r := f.runners[id]; r != nil {
		r.stop()
		delete(f.runners, id)
	}
}

// Opened tells that Favorites of a site is shown: the count of its works found since is cleared (each stays marked
// new till opened), and while the site's own checks are off they go on for a while
func (f *Feed) Opened(id model.SiteID, seen bool) {
	if seen {
		if err := f.db.setSeen(id, now()); err != nil {
			log.Printf("[feed] %s: seen: %v", id, err)
		}
		f.changed(id)
	}
	r := f.runner(id)
	r.mu.Lock()
	r.activeUntil = time.Now().Add(activeFor)
	r.mu.Unlock()
	r.wake()
}

// SetView keeps what Favorites of a site is shown by (the works found new are counted by it from now on)
func (f *Feed) SetView(id model.SiteID, view string) {
	changed, err := f.db.setView(id, view)
	if err != nil {
		log.Printf("[feed] %s: view: %v", id, err)
	}
	if changed {
		f.changed(id)
	}
}

// CheckAll asks every creator of a site about new works now (at the site's pace), apart from when each is due
func (f *Feed) CheckAll(id model.SiteID) {
	r := f.runner(id)
	r.mu.Lock()
	if r.allSince == 0 {
		r.allSince = now()
		r.allDone = 0
	}
	r.activeUntil = time.Now().Add(activeFor)
	r.mu.Unlock()
	r.wake()
	f.changed(id)
}

// Wake makes every site's checks look again at what is due (the settings changed)
func (f *Feed) Wake() {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, r := range f.runners {
		r.wake()
	}
}

// Status is how a site's feed stands
func (f *Feed) Status(id model.SiteID) model.FeedStatus {
	s, err := f.db.status(id)
	if err != nil {
		log.Printf("[feed] %s: status: %v", id, err)
	}
	if s.New > 0 && (f.Had != nil || f.Shown != nil) {
		if works, err := f.db.newWorks(id); err == nil {
			var shown map[string]bool
			if f.Shown != nil {
				if view, err := f.db.view(id); err == nil && view != "" {
					shown = f.Shown(id, view, works)
				}
			}
			s.New = 0
			for k, g := range works {
				if (shown == nil || shown[k]) && (f.Had == nil || !f.Had(id, k, g)) {
					s.New++
				}
			}
		}
	}
	f.mu.Lock()
	r := f.runners[id]
	f.mu.Unlock()
	if r != nil {
		r.mu.Lock()
		s.Checking, s.Checked = r.allSince != 0, r.allDone
		r.mu.Unlock()
	}
	return s
}

// Works are the ids of the works of any of tags on a site, newest first
func (f *Feed) Works(id model.SiteID, tags []string) ([]string, error) {
	es, err := f.db.works(id, tags)
	if err != nil {
		return nil, err
	}
	out := make([]string, len(es))
	for i, e := range es {
		out[i] = e.id
	}
	return out, nil
}

// Candidates are works with the info kept of them (none for those without), for the plugin's filters
func (f *Feed) Candidates(id model.SiteID, ids []string) ([]model.FeedWork, error) {
	sums, err := f.db.summaries(id, ids, false)
	if err != nil {
		return nil, err
	}
	out := make([]model.FeedWork, len(ids))
	for i, k := range ids {
		out[i] = model.FeedWork{ID: k, Summary: sums[k]}
	}
	return out, nil
}

// Summaries is the info of works shown, read from the site for those without it kept (failed: ids that could not
// be read)
func (f *Feed) Summaries(ctx context.Context, id model.SiteID, src site.FeedSource, ids []string) (items []model.GallerySummary, failed []string, err error) {
	have, err := f.db.summaries(id, ids, true)
	if err != nil {
		return nil, nil, err
	}
	var missing []string
	for _, k := range ids {
		if have[k] == nil {
			missing = append(missing, k)
		}
	}
	if len(missing) > 0 {
		r, err := src.Summaries(ctx, missing)
		if err != nil {
			return nil, nil, err
		}
		if err := f.db.saveSummaries(id, r.Items); err != nil {
			log.Printf("[feed] %s: keeping info: %v", id, err)
		}
		for i := range r.Items {
			have[r.Items[i].ID] = &r.Items[i]
		}
		failed = r.Failed
	}
	items = make([]model.GallerySummary, 0, len(ids))
	for _, k := range ids {
		if g := have[k]; g != nil {
			items = append(items, *g)
		}
	}
	return items, failed, nil
}

// Fresh are those of ids found by a check and not opened yet (marked new)
func (f *Feed) Fresh(id model.SiteID, ids []string) map[string]bool {
	out, err := f.db.fresh(id, ids)
	if err != nil {
		log.Printf("[feed] %s: fresh works: %v", id, err)
	}
	return out
}

// WorkOpened tells that a work was opened: it is no longer marked new
func (f *Feed) WorkOpened(id model.SiteID, work string) {
	if err := f.db.setOpened(id, work); err != nil {
		log.Printf("[feed] %s: opened %s: %v", id, work, err)
	}
}

// AllOpened takes the new mark off every work of a site
func (f *Feed) AllOpened(id model.SiteID) {
	if err := f.db.setAllOpened(id); err != nil {
		log.Printf("[feed] %s: all opened: %v", id, err)
	}
}

// Recount tells every site's status again (what the user has changed: the works counted new)
func (f *Feed) Recount() {
	f.mu.Lock()
	ids := make([]model.SiteID, 0, len(f.runners))
	for id := range f.runners {
		ids = append(ids, id)
	}
	f.mu.Unlock()
	for _, id := range ids {
		f.changed(id)
	}
}

func (f *Feed) changed(id model.SiteID) {
	if f.OnChange != nil {
		f.OnChange(id, f.Status(id))
	}
}

// runner is the site's checks (started on first use)
func (f *Feed) runner(id model.SiteID) *runner {
	f.mu.Lock()
	defer f.mu.Unlock()
	r := f.runners[id]
	if r == nil {
		ctx, cancel := context.WithCancel(f.ctx)
		r = &runner{f: f, site: id, ctx: ctx, cancel: cancel, poke: make(chan struct{}, 1)}
		r.pace = r.settings().Pace
		f.runners[id] = r
		go r.run()
	}
	return r
}

// trimEvery keeps the info of works under its limit
func (f *Feed) trimEvery(d time.Duration) {
	for {
		mb := defaultInfoMB
		if f.Settings != nil && f.Settings().FeedInfoMB > 0 {
			mb = f.Settings().FeedInfoMB
		}
		if err := f.db.trimSummaries(int64(mb) << 20); err != nil {
			log.Printf("[feed] trimming info: %v", err)
		}
		select {
		case <-f.ctx.Done():
			return
		case <-time.After(d):
		}
	}
}

// ---------------------------------------------------------------- The checks of a site

type runner struct {
	f      *Feed
	site   model.SiteID
	ctx    context.Context
	cancel context.CancelFunc
	poke   chan struct{}

	mu sync.Mutex
	// activeUntil: checks go on until then while the site's own checks are off (Favorites was opened)
	activeUntil time.Time
	// allSince: every creator not checked since then is being checked (CheckAll; 0 when not), allDone of them
	allSince int64
	allDone  int

	lastCall time.Time
	// pace is the pace the checks were set by (a new one sets them again)
	pace string
}

func (r *runner) stop() { r.cancel() }

func (r *runner) wake() {
	select {
	case r.poke <- struct{}{}:
	default:
	}
}

// sleep waits d (or until woken); false when the runner stops
func (r *runner) sleep(d time.Duration) bool {
	t := time.NewTimer(max(d, 0))
	defer t.Stop()
	select {
	case <-r.ctx.Done():
		return false
	case <-r.poke:
		return true
	case <-t.C:
		return true
	}
}

func (r *runner) settings() model.FeedSiteSettings {
	if r.f.Settings == nil {
		return model.FeedSiteSettings{}
	}
	return r.f.Settings().Feed[string(r.site)]
}

func (r *runner) run() {
	for r.ctx.Err() == nil {
		src := r.f.Source(r.site)
		if src == nil {
			if !r.sleep(time.Minute) {
				return
			}
			continue
		}
		// the site asked for fewer requests
		if _, until, _, err := r.f.db.siteState(r.site); err == nil && until > now() {
			if !r.sleep(time.Duration(until-now()) * time.Millisecond) {
				return
			}
			continue
		}
		set := r.settings()
		if set.Pace != r.pace {
			r.pace = set.Pace
			if err := r.f.db.reschedule(r.site, func(c creator) time.Duration { return interval(c, set.Pace) }); err != nil {
				log.Printf("[feed] %s: %v", r.site, err)
			}
		}
		r.mu.Lock()
		active := !set.Off || time.Now().Before(r.activeUntil)
		allSince := r.allSince
		r.mu.Unlock()
		if !active {
			if !r.sleep(time.Hour) {
				return
			}
			continue
		}

		var (
			c       creator
			ok, all bool
			nextAt  int64
			err     error
			perMin  = src.FeedPerMinute()
		)
		if perMin <= 0 {
			perMin = defaultPerMinute
		}
		if allSince != 0 {
			c, ok, err = r.f.db.creatorCheckedBefore(r.site, allSince)
			all = ok
			if err == nil && !ok {
				r.mu.Lock()
				r.allSince = 0
				r.mu.Unlock()
				r.f.changed(r.site)
			}
		}
		if err == nil && !ok {
			c, ok, nextAt, err = r.f.db.nextCreator(r.site, now(), true)
		}
		if err != nil {
			log.Printf("[feed] %s: %v", r.site, err)
			if !r.sleep(time.Minute) {
				return
			}
			continue
		}
		if !ok {
			wait := time.Hour
			if nextAt > 0 {
				wait = min(wait, time.Duration(nextAt-now())*time.Millisecond)
			}
			if !r.sleep(wait) {
				return
			}
			continue
		}
		// the site's pace (taking creators in is slower)
		gap := time.Minute / time.Duration(perMin)
		if !c.imported {
			gap = max(gap, time.Minute/importPerMinute)
		}
		if wait := time.Until(r.lastCall.Add(gap)); wait > 0 {
			if !r.sleep(wait) {
				return
			}
			continue // what is due may have changed meanwhile
		}
		r.check(src, c, all, set.Pace)
	}
}

// check asks the site about one creator and keeps what it gave
func (r *runner) check(src site.FeedSource, c creator, all bool, pace string) {
	r.lastCall = time.Now()
	ctx, cancel := context.WithTimeout(r.ctx, 2*time.Minute)
	defer cancel()
	res, err := src.Feed(ctx, c.tag, c.cursor)
	if r.ctx.Err() != nil {
		return
	}
	if err != nil {
		if !src.LimitedAt().Before(r.lastCall) {
			r.paused()
			return
		}
		log.Printf("[feed] %s %s: %v", r.site, c.tag, err)
		if err := r.f.db.saveFailed(r.site, c); err != nil {
			log.Printf("[feed] %s: %v", r.site, err)
		}
		return
	}
	found, err := r.f.db.saveChecked(r.site, c, res, func(c creator) time.Duration { return interval(c, pace) })
	if err != nil {
		log.Printf("[feed] %s %s: keeping: %v", r.site, c.tag, err)
		return
	}
	// a check that went through ends a pause's doubling
	if _, until, backoff, err := r.f.db.siteState(r.site); err == nil && backoff > 0 {
		_ = r.f.db.setPause(r.site, until, 0)
	}
	if all {
		r.mu.Lock()
		r.allDone++
		r.mu.Unlock()
	}
	if found > 0 && c.imported {
		r.readNew(ctx, src)
	}
	if found > 0 || !c.imported || all {
		r.f.changed(r.site)
	}
}

// readNew reads the info of the works found new that have none kept (to tell the versions of works the user has)
func (r *runner) readNew(ctx context.Context, src site.FeedSource) {
	works, err := r.f.db.newWorks(r.site)
	if err != nil {
		return
	}
	var ids []string
	for k, g := range works {
		if g == nil {
			ids = append(ids, k)
		}
	}
	if len(ids) == 0 {
		return
	}
	res, err := src.Summaries(ctx, ids[:min(len(ids), 50)])
	if err != nil {
		log.Printf("[feed] %s: reading new works: %v", r.site, err)
		return
	}
	if err := r.f.db.saveSummaries(r.site, res.Items); err != nil {
		log.Printf("[feed] %s: keeping info: %v", r.site, err)
	}
}

// paused stops the site's checks for a while after it answered 429 (twice as long as the last time)
func (r *runner) paused() {
	_, _, backoff, _ := r.f.db.siteState(r.site)
	wait := min(max(pause, 2*time.Duration(backoff)*time.Millisecond), maxPause)
	log.Printf("[feed] %s: too many requests, pausing %s", r.site, wait)
	if err := r.f.db.setPause(r.site, now()+wait.Milliseconds(), wait.Milliseconds()); err != nil {
		log.Printf("[feed] %s: %v", r.site, err)
	}
	r.f.changed(r.site)
}

// interval is how long until a creator is checked again: by how recent its newest work is (or the last time works of
// it were found), longer at the "low" pace and shorter at "high", or the same for every creator ("every:24h"); give
// or take a tenth so the checks spread out
func interval(c creator, pace string) time.Duration {
	if d, ok := fixedPace(pace); ok {
		return time.Duration(float64(d) * (0.9 + 0.2*rand.Float64()))
	}
	day := 24 * time.Hour
	ref := max(c.newestAt, c.newAt)
	age := time.Duration(now()-ref) * time.Millisecond
	var d time.Duration
	switch {
	case ref <= 0:
		d = day
	case age < 7*day:
		d = 6 * time.Hour
	case age < 30*day:
		d = day
	case age < 180*day:
		d = 3 * day
	default:
		d = 7 * day
	}
	switch pace {
	case "low":
		d *= 2
	case "high":
		d /= 2
	}
	return time.Duration(float64(d) * (0.9 + 0.2*rand.Float64()))
}

// fixedPace is the interval of a fixed pace ("every:<duration>", an hour at least)
func fixedPace(pace string) (time.Duration, bool) {
	s, ok := strings.CutPrefix(pace, "every:")
	if !ok {
		return 0, false
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return 0, false
	}
	return max(d, time.Hour), true
}
