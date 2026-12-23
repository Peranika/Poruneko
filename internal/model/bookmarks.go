package model

// Bookmarks: the works kept, their creator info, downloads, series, local folders

import (
	"slices"

	"poruneko/internal/apperr"
)

// MetaSource: dlsite | fanza | site (the work's own info) | manual
type MetaSource = string

type CreatorCandidate struct {
	Source       MetaSource `json:"source"`
	ProductID    string     `json:"productId"`
	ProductTitle string     `json:"productTitle"`
	URL          string     `json:"url"`
	Circle       string     `json:"circle"`
	Artists      []string   `json:"artists"`
	Score        float64    `json:"score"` // title similarity 0..1
}

// values of CreatorInfo.Status
const (
	CreatorPending   = "pending"   // fetching
	CreatorMatched   = "matched"   // decided by a high-confidence candidate
	CreatorUncertain = "uncertain" // needs review
	CreatorNotFound  = "notfound"  // not found; the work's own info is used as a placeholder
	CreatorManual    = "manual"    // set by the user
)

type CreatorInfo struct {
	// pending | matched | uncertain | notfound | manual (Creator* constants)
	Status       string             `json:"status"`
	Circle       string             `json:"circle"`
	Artists      []string           `json:"artists"`
	Source       MetaSource         `json:"source"`
	ProductID    string             `json:"productId,omitempty"`
	ProductTitle string             `json:"productTitle,omitempty"`
	URL          string             `json:"url,omitempty"`
	Score        float64            `json:"score,omitempty"`
	Candidates   []CreatorCandidate `json:"candidates,omitempty"`
	ResolvedAt   int64              `json:"resolvedAt,omitempty"`
}

// Series groups bookmarks (sequels etc.). A work belongs to at most one series
type Series struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	CreatedAt int64  `json:"createdAt"`
	// Keys are the keys of the works in the series (in display order)
	Keys []string `json:"keys"`
	// Folder is the subfolder the series was made from (as in ArchiveFile); new archives in it join
	Folder string `json:"folder,omitempty"`
	// Cover is the URL of the series' own cover (a cover.<image> in its folder of a local folder), worked out when
	// the series are listed and not kept ("" for none: its works' thumbnails stand for it)
	Cover string `json:"cover,omitempty"`
}

// values of DownloadState.Status
const (
	DownloadNone        = "none"
	DownloadQueued      = "queued"
	DownloadDownloading = "downloading"
	DownloadDone        = "done"
	DownloadError       = "error"
	DownloadPaused      = "paused"
)

type DownloadState struct {
	// none | queued | downloading | done | error | paused (Download* constants)
	Status string `json:"status"`
	Done   int    `json:"done"`
	Total  int    `json:"total"`
	// Bytes / BytesTotal are how much of the large files being fetched now (videos) is there, while downloading
	// (BytesTotal 0 when their size is not known)
	Bytes      int64 `json:"bytes,omitempty"`
	BytesTotal int64 `json:"bytesTotal,omitempty"`
	// Error is the English text of the failure reason (shown when there is no ErrorCode; Japanese in older versions)
	Error string `json:"error,omitempty"`
	// ErrorCode / ErrorParams are the failure reason (the UI string table key and the values to insert)
	ErrorCode   string         `json:"errorCode,omitempty"`
	ErrorParams map[string]any `json:"errorParams,omitempty"`
}

// Fail sets the failed state and records the reason
func (s *DownloadState) Fail(err error) {
	p := apperr.ToPayload(err)
	s.Status = DownloadError
	s.Error, s.ErrorCode, s.ErrorParams = p.Message, p.Code, p.Params
}

// ClearError clears the failure reason
func (s *DownloadState) ClearError() {
	s.Error, s.ErrorCode, s.ErrorParams = "", "", nil
}

type Bookmark struct {
	Key      string         `json:"key"`
	AddedAt  int64          `json:"addedAt"`
	Summary  GallerySummary `json:"summary"`
	Creator  CreatorInfo    `json:"creator"`
	Download DownloadState  `json:"download"`
	// ArchiveFile is the archive's path relative to the site's save location, or for a work in a local folder
	// "@<folder id>/<path relative to the folder>" (slash-separated)
	ArchiveFile string `json:"archiveFile,omitempty"`
	// Tags are the user's own tags (separate from the work's own tags)
	Tags []string `json:"tags,omitempty"`
	// Rating is the user's own rating, 1 to 5 stars (0 for none)
	Rating int `json:"rating,omitempty"`
	// PageOrder is the pages the user moved in the viewer (the two of a spread swapped): the page shown at each
	// position that does not show its own (both 0-based). The files keep their order
	PageOrder map[int]int `json:"pageOrder,omitempty"`
	// CustomThumb is the thumbnail chosen by the user (the work's cover if nil)
	CustomThumb *ThumbSpec `json:"customThumb,omitempty"`
	// CustomTitle is the title the user gave the work ("" for the work's own title)
	CustomTitle string `json:"customTitle,omitempty"`
	// DownloadChoice is what of the work is downloaded, when the user chose among its attachments (nil: its pages)
	DownloadChoice *DownloadChoice `json:"downloadChoice,omitempty"`
}

// DownloadChoice is what of a work with attachments is downloaded: its pages, and archives among its attachments
// whose images and videos are added after them as pages (of the saved work, which then shows them)
type DownloadChoice struct {
	Pages       bool  `json:"pages"`
	Attachments []int `json:"attachments,omitempty"`
	// Planned: the download has laid the pages out. Then the first SitePages of them are the site's pages and the
	// rest come from the attachments (they are not on the site)
	Planned   bool `json:"planned,omitempty"`
	SitePages int  `json:"sitePages,omitempty"`
	// Counts are how many pages each of Attachments gave (in its order), so they can be found again in the saved work
	Counts []int `json:"counts,omitempty"`
}

// NewDownloadChoice is the choice of a work's pages and archives among its attachments (by Attachment.Index); nil
// for its pages alone, which is what a work without a choice downloads
func NewDownloadChoice(pages bool, attachments []int) *DownloadChoice {
	if pages && len(attachments) == 0 {
		return nil
	}
	return &DownloadChoice{Pages: pages, Attachments: slices.Clone(attachments)}
}

// WithPages reports whether the work's own pages are chosen (nil: its pages alone)
func (c *DownloadChoice) WithPages() bool { return c == nil || c.Pages }

// Takes reports whether an attachment (by Attachment.Index) is chosen
func (c *DownloadChoice) Takes(index int) bool {
	return c != nil && slices.Contains(c.Attachments, index)
}

// Same reports whether two choices choose the same (nil: the pages alone)
func (c *DownloadChoice) Same(o *DownloadChoice) bool {
	if c == nil || o == nil {
		return c == o
	}
	return c.Pages == o.Pages && slices.Equal(c.Attachments, o.Attachments)
}

// IsSitePage reports whether a page of a work is the site's own page of that index (fetched from it when not saved)
func (b *Bookmark) IsSitePage(index int) bool {
	c := b.DownloadChoice
	return c == nil || !c.Planned || index < c.SitePages
}

// LocalDir is a folder of the user's own archives, shown as a tab of its own. The id stays the same for as long as
// the folder is in the list
type LocalDir struct {
	ID   int    `json:"id"`
	Path string `json:"path"`
	// Name is the tab's name (the folder's name by default)
	Name string `json:"name"`
	// Icon is the tab's icon: a built-in icon's name, or "file:<name>" for an image in the icons folder
	Icon string `json:"icon"`
}

// Title is the title to show for a bookmark: the user's title if set, otherwise the work's
func (b *Bookmark) Title() string {
	if b.CustomTitle != "" {
		return b.CustomTitle
	}
	return b.Summary.DisplayTitle()
}

// ThumbSpec is the page and area used for the thumbnail (kept so it can be adjusted later).
// The area is a fraction of the page width and height (0 to 1)
type ThumbSpec struct {
	Page int     `json:"page"` // 0-based
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	W    float64 `json:"w"`
	H    float64 `json:"h"`
	// Free reports whether the aspect ratio was chosen freely (the card shrinks the whole area to fit)
	Free bool `json:"free"`
	// UpdatedAt is when it was saved (used to bust the image cache)
	UpdatedAt int64 `json:"updatedAt"`
}

type DownloadProgress struct {
	Key   string        `json:"key"`
	State DownloadState `json:"state"`
}
