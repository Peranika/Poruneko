package main

import (
	"poruneko/internal/model"
)

// The history: the works opened in the viewer, newest first

// History returns the works opened in the viewer, newest first
func (a *App) History() []model.HistoryEntry { return a.st.History() }

// AddHistory records that a work was opened in the viewer (origin: browse / favorites / bookmarks, "" to keep the one recorded)
func (a *App) AddHistory(s model.GallerySummary, origin string) { a.st.AddHistory(s, origin) }

// RemoveHistory removes a work from the history
func (a *App) RemoveHistory(key string) { a.st.RemoveHistory(key) }

// ClearHistory removes the whole history
func (a *App) ClearHistory() { a.st.ClearHistory() }
