package store

import (
	"cmp"
	"maps"
	"slices"
	"time"

	"poruneko/internal/model"
)

// Backups: everything the user made (bookmarks, series, how far works were read, marks, settings kept per owner,
// the settings, the history) as one value, and putting one back. What can be read again (thumbnails, the feed,
// videos) and the files of works are not in it

// SnapshotVersion is the version of what Snapshot holds
const SnapshotVersion = 1

// Snapshot is a backup's content
type Snapshot struct {
	Version   int                            `json:"version"`
	At        int64                          `json:"at"`
	Bookmarks []model.Bookmark               `json:"bookmarks"`
	Series    []model.Series                 `json:"series"`
	Reads     map[string]model.ReadState     `json:"reads"`
	Marks     map[string]model.WorkMarks     `json:"marks"`
	Owners    map[string]model.OwnerSettings `json:"owners"`
	Settings  model.Settings                 `json:"settings"`
	History   []model.HistoryEntry           `json:"history"`
}

// Snapshot is everything the user made, now
func (s *Store) Snapshot() Snapshot {
	sn := Snapshot{
		Version: SnapshotVersion, At: time.Now().UnixMilli(),
		Bookmarks: s.Bookmarks(), Series: s.SeriesList(), Reads: s.ReadStates(), Marks: s.AllMarks(),
		Settings: s.Settings(), History: s.History(),
	}
	s.mu.RLock()
	sn.Owners = make(map[string]model.OwnerSettings, len(s.owners))
	for k, o := range s.owners {
		sn.Owners[k] = *o
	}
	s.mu.RUnlock()
	return sn
}

// Restore puts a backup back. Replacing, what is here goes and the backup's takes its place; merging, the backup's
// works, series, marks and history this one does not have are added, and of how far a work was read and its marks
// the newer is kept (the settings stay). Either way the folders of this machine stay (where the library and each
// site's works are, the local folders)
func (s *Store) Restore(sn Snapshot, replace bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	mark := func(changed map[string]bool, keys ...map[string]bool) {
		for _, ks := range keys {
			for k := range ks {
				changed[k] = true
			}
		}
	}
	keysOf := func(m any) map[string]bool {
		out := map[string]bool{}
		switch x := m.(type) {
		case map[string]*model.Bookmark:
			for k := range x {
				out[k] = true
			}
		case map[string]*model.Series:
			for k := range x {
				out[k] = true
			}
		case map[string]*model.ReadState:
			for k := range x {
				out[k] = true
			}
		case map[string]*model.WorkMarks:
			for k := range x {
				out[k] = true
			}
		case map[string]*model.OwnerSettings:
			for k := range x {
				out[k] = true
			}
		}
		return out
	}
	if replace {
		// what goes is deleted from the DB too
		mark(s.changed, keysOf(s.bookmarks))
		mark(s.changedS, keysOf(s.series))
		mark(s.changedR, keysOf(s.reads))
		mark(s.changedM, keysOf(s.marks))
		mark(s.changedO, keysOf(s.owners))
		s.bookmarks = map[string]*model.Bookmark{}
		s.series = map[string]*model.Series{}
		s.reads = map[string]*model.ReadState{}
		s.marks = map[string]*model.WorkMarks{}
		s.owners = map[string]*model.OwnerSettings{}
	}
	for i := range sn.Bookmarks {
		b := sn.Bookmarks[i]
		if _, ok := s.bookmarks[b.Key]; ok && !replace {
			continue
		}
		s.bookmarks[b.Key] = &b
		s.changed[b.Key] = true
	}
	for i := range sn.Series {
		x := sn.Series[i]
		if _, ok := s.series[x.ID]; ok && !replace {
			continue
		}
		x.Keys = slices.Clone(x.Keys)
		s.series[x.ID] = &x
		s.changedS[x.ID] = true
	}
	for k, r := range sn.Reads {
		if cur, ok := s.reads[k]; ok && cur.UpdatedAt >= r.UpdatedAt {
			continue
		}
		r := r
		s.reads[k] = &r
		s.changedR[k] = true
	}
	for k, m := range sn.Marks {
		if cur, ok := s.marks[k]; ok && cur.UpdatedAt >= m.UpdatedAt {
			continue
		}
		m := m
		m.Marks = slices.Clone(m.Marks)
		s.marks[k] = &m
		s.changedM[k] = true
	}
	for k, o := range sn.Owners {
		if _, ok := s.owners[k]; ok && !replace {
			continue
		}
		o := o
		s.owners[k] = &o
		s.changedO[k] = true
	}
	if replace {
		set := sn.Settings
		cur := s.settings
		set.LibraryDir, set.SiteDirs, set.LocalDirs = cur.LibraryDir, maps.Clone(cur.SiteDirs), slices.Clone(cur.LocalDirs)
		s.settings = set
		s.dirty = true
		s.history = slices.Clone(sn.History)
	} else {
		have := map[string]bool{}
		for _, h := range s.history {
			have[h.Key] = true
		}
		for _, h := range sn.History {
			if !have[h.Key] {
				s.history = append(s.history, h)
			}
		}
		slices.SortStableFunc(s.history, func(a, b model.HistoryEntry) int { return cmp.Compare(b.OpenedAt, a.OpenedAt) })
	}
	if len(s.history) > MaxHistory {
		s.history = s.history[:MaxHistory]
	}
	s.historyDirty = true
	s.scheduleFlush()
}
