package main

import (
	"context"
	"encoding/json"
	"log"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"poruneko/internal/feed"
	"poruneko/internal/model"
	"poruneko/internal/site"
	"poruneko/internal/store"
)

// The Favorites feed: for a site whose plugin answers "feed", the app keeps the works of the bookmarked creators
// itself (internal/feed) and checks them now and then, so Favorites shows them from there. Changes of a site's feed
// are told with "feed:changed" ({site, status})

// feedPerPage is how many works a page of Favorites read from the feed has
const feedPerPage = 25

// startFeed opens the feed and follows the creators of each site with one
func (a *App) startFeed() {
	f, err := feed.Open(a.ctx, filepath.Join(store.DataDir(), "feed.db"))
	if err != nil {
		log.Printf("[feed] %v", err)
		return
	}
	f.Source = feedSourceOf
	f.Settings = a.st.Settings
	f.OnChange = func(id model.SiteID, s model.FeedStatus) {
		a.sh.emit("feed:changed", map[string]any{"site": id, "status": s})
	}
	f.Had = func(id model.SiteID, work string, g *model.GallerySummary) bool {
		return a.had(a.bookmarkedVersions(), id, work, g)
	}
	f.Shown = a.feedShown
	a.feed = f
	a.followFeeds()
}

// feedSourceOf is the site's feed (nil when its Favorites is not kept as one)
func feedSourceOf(id model.SiteID) site.FeedSource {
	p, err := site.Get(id)
	if err != nil || pluginInfoOf(string(id)).Favorites.Own {
		return nil
	}
	if fs, ok := p.(site.FeedSource); ok && fs.HasFeed() {
		return fs
	}
	return nil
}

// followFeeds makes the creators followed on each site with a feed those of its bookmarks (artists and groups,
// anthologies too: what Favorites shows is chosen when it is read)
func (a *App) followFeeds() {
	if a.feed == nil {
		return
	}
	for _, p := range site.All() {
		if feedSourceOf(p.ID()) == nil {
			a.feed.Stop(p.ID())
			continue
		}
		var tags []string
		for _, n := range a.favoriteNames(p.ID(), false) {
			tags = append(tags, n.Tag)
		}
		a.feed.Follow(p.ID(), tags)
	}
}

var (
	feedFollowMu    sync.Mutex
	feedFollowTimer *time.Timer
)

// bookmarksChangedForFeed follows the creators again a little after the bookmarks change (once for many changes)
func (a *App) bookmarksChangedForFeed() {
	feedFollowMu.Lock()
	defer feedFollowMu.Unlock()
	if feedFollowTimer != nil {
		feedFollowTimer.Stop()
	}
	feedFollowTimer = time.AfterFunc(3*time.Second, func() {
		a.followFeeds()
		// the works counted new leave out those bookmarked now
		if a.feed != nil {
			a.feed.Recount()
		}
	})
}

// FeedStatuses is how the feed of each site with one stands (site -> status), for the new works on its tab
func (a *App) FeedStatuses() map[string]model.FeedStatus {
	out := map[string]model.FeedStatus{}
	if a.feed == nil {
		return out
	}
	for _, p := range site.All() {
		if feedSourceOf(p.ID()) != nil {
			out[string(p.ID())] = a.feed.Status(p.ID())
		}
	}
	return out
}

// FeedCheckAll asks every creator of a site about new works now (at the site's pace)
func (a *App) FeedCheckAll(siteID string) {
	if a.feed != nil && feedSourceOf(model.SiteID(siteID)) != nil {
		a.feed.CheckAll(model.SiteID(siteID))
	}
}

// FeedWorkOpened takes the new mark off a work of a site's feed (it was opened from Favorites)
func (a *App) FeedWorkOpened(key string) {
	if id, work, err := model.ParseKey(key); err == nil && a.feed != nil && feedSourceOf(id) != nil {
		a.feed.WorkOpened(id, work)
	}
}

// FeedAllOpened takes the new mark off every work of a site's feed
func (a *App) FeedAllOpened(siteID string) {
	if a.feed != nil && feedSourceOf(model.SiteID(siteID)) != nil {
		a.feed.AllOpened(model.SiteID(siteID))
	}
}

// feedFavorites is a page of Favorites read from the site's feed: the works of the names chosen, newest first, by
// the plugin's filters; the info of works shown for the first time is read from the site
func (a *App) feedFavorites(ctx context.Context, p site.Provider, src site.FeedSource, q model.FavoritesQuery, names []model.FavoriteName, tags []string) (*model.FavoritesResult, error) {
	id := p.ID()
	page := max(q.Page, 1)
	// the new works on the site's tab are counted by what the list is shown by
	view, _ := json.Marshal(feedView{Filters: q.Filters, IncludeGroups: q.IncludeGroups, ExcludeCollective: q.ExcludeCollective,
		MinPages: q.MinPages, MaxPages: q.MaxPages})
	a.feed.SetView(id, string(view))
	a.feed.Opened(id, page == 1)
	ids, err := a.feed.Works(id, tags)
	if err != nil {
		return nil, err
	}
	var versions versionIndex
	if q.HideBookmarked {
		// the works bookmarked, and those another version of which is (by the info kept of them)
		versions = a.bookmarkedVersions()
		works, err := a.feed.Candidates(id, ids)
		if err != nil {
			return nil, err
		}
		kept := ids[:0:0]
		for _, w := range works {
			if !a.had(versions, id, w.ID, w.Summary) {
				kept = append(kept, w.ID)
			}
		}
		ids = kept
	}
	if ids, err = a.feedFiltered(ctx, id, src, q.Filters, ids); err != nil {
		return nil, err
	}
	// the works found new, in the whole list: counted, and the only ones listed when asked
	fresh := a.feed.Fresh(id, ids)
	if q.OnlyFresh {
		kept := ids[:0:0]
		for _, k := range ids {
			if fresh[k] {
				kept = append(kept, k)
			}
		}
		ids = kept
	}
	from := min((page-1)*feedPerPage, len(ids))
	shown := ids[from:min(from+feedPerPage, len(ids))]
	items, failed, err := a.feed.Summaries(ctx, id, src, shown)
	if err != nil {
		log.Printf("[favorites] %s (page %d): %v", id, page, err)
		return nil, err
	}
	if versions != nil {
		// the info of works read only now may tell other versions
		items = a.withoutHad(versions, items)
	}
	res := &model.ListResult{Items: items, Failed: failed, Total: len(ids), Page: page, PerPage: feedPerPage}
	if res.Failed == nil {
		res.Failed = []string{}
	}
	res.FilterPages(q.MinPages, q.MaxPages)
	res.FilterStats(browseSpec(id), q.Filters, a.ownerValues(id, q.Filters, res.Items))
	status := a.feed.Status(id)
	out := &model.FavoritesResult{ListResult: *res, Names: names, Feed: &status, FreshTotal: len(fresh)}
	for _, g := range res.Items {
		if fresh[g.ID] {
			out.Fresh = append(out.Fresh, model.MakeKey(id, g.ID))
		}
	}
	return out, nil
}

// feedView is what Favorites of a site was last shown by, apart from the name chosen (the tab counts the whole list)
type feedView struct {
	Filters           map[string]string `json:"filters,omitempty"`
	IncludeGroups     bool              `json:"includeGroups,omitempty"`
	ExcludeCollective bool              `json:"excludeCollective,omitempty"`
	MinPages          int               `json:"minPages,omitempty"`
	MaxPages          int               `json:"maxPages,omitempty"`
}

// feedShown are those of the works found new that Favorites lists by view (nil: all of them). Only the works with
// info kept are filtered (the plugin's filters then need nothing from the site); those without are counted
func (a *App) feedShown(id model.SiteID, view string, works map[string]*model.GallerySummary) map[string]bool {
	var v feedView
	src := feedSourceOf(id)
	if json.Unmarshal([]byte(view), &v) != nil || src == nil {
		return nil
	}
	var listed map[string]bool
	if !pluginInfoOf(id).Favorites.Own {
		// the works of the names listed when none is chosen
		var tags []string
		for _, n := range a.favoriteNames(id, v.ExcludeCollective) {
			if n.NS == "artist" || v.IncludeGroups {
				tags = append(tags, n.Tag)
			}
		}
		ids, err := a.feed.Works(id, tags)
		if err != nil {
			return nil
		}
		listed = make(map[string]bool, len(ids))
		for _, k := range ids {
			listed[k] = true
		}
	}
	out := map[string]bool{}
	res := &model.ListResult{}
	for k, g := range works {
		switch {
		case listed != nil && !listed[k]:
		case g == nil:
			out[k] = true
		default:
			it := *g
			it.ID = k
			res.Items = append(res.Items, it)
		}
	}
	res.FilterPages(v.MinPages, v.MaxPages)
	res.FilterStats(browseSpec(id), v.Filters, a.ownerValues(id, v.Filters, res.Items))
	if len(res.Items) == 0 {
		return out
	}
	known := make([]model.FeedWork, len(res.Items))
	for i := range res.Items {
		known[i] = model.FeedWork{ID: res.Items[i].ID, Summary: &res.Items[i]}
	}
	kept, ok, err := src.FeedFilter(a.ctx, v.Filters, known)
	if err != nil || !ok {
		kept = kept[:0]
		for _, w := range known {
			kept = append(kept, w.ID)
		}
	}
	for _, k := range kept {
		out[k] = true
	}
	return out
}

// feedFilterCache keeps what the plugin's filters kept of the last lists (the same list and filters ask it once)
var feedFilterCache = struct {
	sync.Mutex
	keys []string
	kept map[string]map[string]bool
}{kept: map[string]map[string]bool{}}

// feedFiltered are the ids the plugin's filters keep (all of them when it does not filter)
func (a *App) feedFiltered(ctx context.Context, id model.SiteID, src site.FeedSource, filters map[string]string, ids []string) ([]string, error) {
	if len(ids) == 0 {
		return ids, nil
	}
	fj, _ := json.Marshal(filters)
	key := strings.Join([]string{string(id), string(fj), ids[0], ids[len(ids)-1], strconv.Itoa(len(ids))}, "\x1f")
	feedFilterCache.Lock()
	kept, ok := feedFilterCache.kept[key]
	feedFilterCache.Unlock()
	if !ok {
		works, err := a.feed.Candidates(id, ids)
		if err != nil {
			return nil, err
		}
		list, filters, err := src.FeedFilter(ctx, filters, works)
		if err != nil {
			return nil, err
		}
		if !filters {
			return ids, nil
		}
		kept = make(map[string]bool, len(list))
		for _, k := range list {
			kept[k] = true
		}
		feedFilterCache.Lock()
		feedFilterCache.kept[key] = kept
		feedFilterCache.keys = append(feedFilterCache.keys, key)
		if len(feedFilterCache.keys) > 8 {
			delete(feedFilterCache.kept, feedFilterCache.keys[0])
			feedFilterCache.keys = feedFilterCache.keys[1:]
		}
		feedFilterCache.Unlock()
	}
	out := make([]string, 0, len(kept))
	for _, k := range ids {
		if kept[k] {
			out = append(out, k)
		}
	}
	return out, nil
}
