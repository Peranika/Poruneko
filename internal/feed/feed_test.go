package feed

import (
	"context"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"poruneko/internal/model"
	"poruneko/internal/site"
)

// fakeSite has works by creator (ids that grow: newer larger) and answers the feed from a cursor (the largest id seen)
type fakeSite struct {
	mu      sync.Mutex
	works   map[string][]int
	asked   []string
	limited time.Time
}

func (s *fakeSite) HasFeed() bool { return true }

func (s *fakeSite) Feed(_ context.Context, tag, cursor string) (*model.FeedResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.asked = append(s.asked, tag)
	from, _ := strconv.Atoi(cursor)
	res := &model.FeedResult{Cursor: cursor}
	top := from
	for _, id := range s.works[tag] {
		if id > from {
			res.Works = append(res.Works, model.FeedWork{ID: strconv.Itoa(id), Order: int64(id)})
			top = max(top, id)
		}
	}
	res.Cursor = strconv.Itoa(top)
	return res, nil
}

func (s *fakeSite) Summaries(_ context.Context, ids []string) (*model.ListResult, error) {
	r := &model.ListResult{}
	for _, id := range ids {
		r.Items = append(r.Items, model.GallerySummary{ID: id, Title: "work " + id})
	}
	return r, nil
}

func (s *fakeSite) FeedFilter(context.Context, map[string]string, []model.FeedWork) ([]string, bool, error) {
	return nil, false, nil
}
func (s *fakeSite) FeedPerMinute() int { return 6000 }
func (s *fakeSite) LimitedAt() time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.limited
}

func open(t *testing.T, src site.FeedSource) (*Feed, chan model.FeedStatus) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	f, err := Open(ctx, filepath.Join(t.TempDir(), "feed.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cancel()
		f.Close()
	})
	changes := make(chan model.FeedStatus, 100)
	f.Source = func(model.SiteID) site.FeedSource { return src }
	f.Settings = func() model.Settings { return model.Settings{} }
	f.OnChange = func(_ model.SiteID, s model.FeedStatus) { changes <- s }
	return f, changes
}

// waitFor waits until the status says ok
func waitFor(t *testing.T, changes chan model.FeedStatus, ok func(model.FeedStatus) bool) model.FeedStatus {
	t.Helper()
	deadline := time.After(10 * time.Second)
	for {
		select {
		case s := <-changes:
			if ok(s) {
				return s
			}
		case <-deadline:
			t.Fatal("timed out")
		}
	}
}

func TestCreatorsAreTakenInThenNewWorksCountUntilSeen(t *testing.T) {
	src := &fakeSite{works: map[string][]int{"artist:a": {1, 5}, "artist:b": {3, 5}}}
	f, changes := open(t, src)
	f.Follow("x", []string{"artist:a", "artist:b"})
	s := waitFor(t, changes, func(s model.FeedStatus) bool { return s.Importing == 0 })
	if s.Creators != 2 || s.New != 0 {
		t.Fatalf("after taking in: %+v", s)
	}
	ids, _ := f.Works("x", []string{"artist:a", "artist:b"})
	if !slices.Equal(ids, []string{"5", "3", "1"}) {
		t.Fatalf("works: %v", ids)
	}
	if ids, _ := f.Works("x", []string{"artist:b"}); !slices.Equal(ids, []string{"5", "3"}) {
		t.Fatalf("works of b: %v", ids)
	}

	// a new work of a is found by checking everyone
	src.mu.Lock()
	src.works["artist:a"] = append(src.works["artist:a"], 8)
	src.mu.Unlock()
	f.CheckAll("x")
	s = waitFor(t, changes, func(s model.FeedStatus) bool { return !s.Checking && s.New > 0 })
	if s.New != 1 {
		t.Fatalf("new: %+v", s)
	}
	f.Opened("x", true)
	if s := f.Status("x"); s.New != 0 {
		t.Fatalf("seen: %+v", s)
	}

	// the info of works shown is read once and kept
	items, failed, err := f.Summaries(context.Background(), "x", src, []string{"8", "5"})
	if err != nil || len(failed) > 0 || len(items) != 2 || items[0].Title != "work 8" {
		t.Fatalf("summaries: %v %v %v", items, failed, err)
	}
	if kept, _ := f.db.summaries("x", []string{"8"}, false); kept["8"] == nil {
		t.Fatal("info not kept")
	}

	// a creator no longer followed goes with the works only it had
	f.Follow("x", []string{"artist:b"})
	if ids, _ := f.Works("x", []string{"artist:a", "artist:b"}); !slices.Equal(ids, []string{"5", "3"}) {
		t.Fatalf("after unfollowing a: %v", ids)
	}
}

func TestIntervalsFollowHowRecentTheNewestWorkIs(t *testing.T) {
	day := 24 * time.Hour
	at := func(ago time.Duration) creator { return creator{newestAt: now() - ago.Milliseconds()} }
	for _, c := range []struct {
		c    creator
		pace string
		want time.Duration
	}{
		{at(day), "", 6 * time.Hour},
		{at(10 * day), "", day},
		{at(100 * day), "", 3 * day},
		{at(400 * day), "", 7 * day},
		{creator{}, "", day},
		{at(day), "low", 12 * time.Hour},
		{at(400 * day), "high", 84 * time.Hour},
		{at(400 * day), "every:24h", day},
		{at(day), "every:168h", 7 * day},
		{at(day), "every:5m", time.Hour},
	} {
		got := interval(c.c, c.pace)
		if got < c.want*9/10 || got > c.want*11/10 {
			t.Errorf("%+v %q: %s, want about %s", c.c, c.pace, got, c.want)
		}
	}
}

func TestTrimmingDropsTheInfoShownLongestAgo(t *testing.T) {
	f, _ := open(t, &fakeSite{})
	if _, err := f.db.setCreators("x", []string{"artist:a"}); err != nil {
		t.Fatal(err)
	}
	works := make([]model.FeedWork, 20)
	for i := range works {
		works[i] = model.FeedWork{ID: strconv.Itoa(i), Order: int64(i), Summary: &model.GallerySummary{ID: strconv.Itoa(i), Title: "a long enough title for the test"}}
	}
	if _, err := f.db.saveChecked("x", creator{tag: "artist:a"}, &model.FeedResult{Works: works}, func(creator) time.Duration { return time.Hour }); err != nil {
		t.Fatal(err)
	}
	if err := f.db.trimSummaries(200); err != nil {
		t.Fatal(err)
	}
	var size int64
	_ = f.db.QueryRow(`SELECT COALESCE(SUM(LENGTH(summary)), 0) FROM works`).Scan(&size)
	if size > 200 {
		t.Fatalf("kept %d bytes", size)
	}
}
