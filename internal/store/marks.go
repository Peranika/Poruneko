package store

import (
	"cmp"
	"slices"
	"time"

	"poruneko/internal/model"
)

// Marks put in works in the viewer: pages with a note each, for any work opened (bookmarked or not), in the DB like
// how far works were read but apart from it

func (s *Store) loadMarks() {
	rows, err := loadTable[model.WorkMarks](s.db, marksTable)
	if err != nil {
		return
	}
	s.marks = rows
}

func cloneMarks(m *model.WorkMarks) model.WorkMarks {
	c := *m
	c.Marks = slices.Clone(m.Marks)
	return c
}

// AllMarks are the marks of every work with some (key -> marks)
func (s *Store) AllMarks() map[string]model.WorkMarks {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make(map[string]model.WorkMarks, len(s.marks))
	for k, m := range s.marks {
		out[k] = cloneMarks(m)
	}
	return out
}

// SetMark puts a mark on a page of a work, or changes its note; the work's marks are kept in page order
func (s *Store) SetMark(key string, page int, note string) model.WorkMarks {
	return s.updateMarks(key, func(m *model.WorkMarks) {
		if i := slices.IndexFunc(m.Marks, func(x model.Mark) bool { return x.Page == page }); i >= 0 {
			m.Marks[i].Note = note
			return
		}
		m.Marks = append(m.Marks, model.Mark{Page: page, Note: note, At: time.Now().UnixMilli()})
		slices.SortFunc(m.Marks, func(a, b model.Mark) int { return cmp.Compare(a.Page, b.Page) })
	})
}

// RemoveMark takes the mark off a page of a work
func (s *Store) RemoveMark(key string, page int) model.WorkMarks {
	return s.updateMarks(key, func(m *model.WorkMarks) {
		m.Marks = slices.DeleteFunc(m.Marks, func(x model.Mark) bool { return x.Page == page })
	})
}

// updateMarks changes a work's marks (a work left with none has its row deleted)
func (s *Store) updateMarks(key string, fn func(m *model.WorkMarks)) model.WorkMarks {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.marks[key]
	if m == nil {
		m = &model.WorkMarks{Key: key, Marks: []model.Mark{}}
	}
	fn(m)
	m.UpdatedAt = time.Now().UnixMilli()
	if len(m.Marks) == 0 {
		delete(s.marks, key)
	} else {
		s.marks[key] = m
	}
	s.changedM[key] = true
	s.scheduleFlush()
	return cloneMarks(m)
}
