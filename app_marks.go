package main

import "poruneko/internal/model"

// Marks put in works in the viewer (pages with a note each), apart from how far they were read. Changes are told with
// "marks:changed" (a WorkMarks; no marks left when its list is empty)

// AllMarks are the marks of every work with some (key -> marks)
func (a *App) AllMarks() map[string]model.WorkMarks { return a.st.AllMarks() }

// SetMark puts a mark on a page of a work, or changes its note
func (a *App) SetMark(key string, page int, note string) {
	a.sh.emit("marks:changed", a.st.SetMark(key, page, note))
}

// RemoveMark takes the mark off a page of a work
func (a *App) RemoveMark(key string, page int) {
	a.sh.emit("marks:changed", a.st.RemoveMark(key, page))
}
