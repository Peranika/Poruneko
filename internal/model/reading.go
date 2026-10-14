package model

// Reading: the history, how far works were read, the marks put in them

// HistoryEntry is a work opened in the viewer
type HistoryEntry struct {
	Key      string         `json:"key"`
	Summary  GallerySummary `json:"summary"`
	OpenedAt int64          `json:"openedAt"`
	// Origin is where it was opened from: browse | favorites | bookmarks ("" if unknown)
	Origin string `json:"origin"`
}

// ReadState is how far a work was read in the viewer
type ReadState struct {
	Key string `json:"key"`
	// Page is the page it was left at (0-based), of Pages
	Page  int `json:"page"`
	Pages int `json:"pages"`
	// Read: read to its last page, or marked read by the user
	Read      bool  `json:"read,omitempty"`
	UpdatedAt int64 `json:"updatedAt"`
	// OpenedAt is when it was last shown in the viewer (marking it read by hand leaves it); a series is read on
	// from the work of it last shown
	OpenedAt int64 `json:"openedAt,omitempty"`
}

// WorkMarks are the marks put in a work in the viewer (by page, with a note each), apart from how far it was read
type WorkMarks struct {
	Key       string `json:"key"`
	Marks     []Mark `json:"marks"`
	UpdatedAt int64  `json:"updatedAt"`
}

// Mark is a page marked, with the user's note ("" for none)
type Mark struct {
	Page int    `json:"page"`
	Note string `json:"note,omitempty"`
	At   int64  `json:"at"`
}
