// Package model defines the data types shared by the backend and the frontend.
// Wails generates the TypeScript types from them.
package model

// Works and pages: what lists, works and their pages are, and the keys of works

import (
	"fmt"
	"strconv"
	"strings"
)

// SiteID identifies a supported site (add new ones here)
type SiteID = string

// SiteLocal is a local work cut out from a page range (the cbz is the work; without a cbz the source gallery's pages are shown)
const SiteLocal SiteID = "local"

// SiteFile is an archive of the user's own in a local folder (the id is "@<folder id>/<path relative to the folder>")
const SiteFile SiteID = "file"

// IsFileKey reports whether the key is of an archive of the user's own in a local folder
func IsFileKey(key string) bool {
	s, _, err := ParseKey(key)
	return err == nil && s == SiteFile
}

// MakeKey makes the cross-site unique work key "site:id"
func MakeKey(site SiteID, id string) string { return site + ":" + id }

// ParseKey splits a work key
func ParseKey(key string) (site SiteID, id string, err error) {
	i := strings.IndexByte(key, ':')
	if i <= 0 {
		return "", "", fmt.Errorf("invalid key: %q", key)
	}
	return key[:i], key[i+1:], nil
}

// IsLocalKey reports whether the key is of a work made from a page range
func IsLocalKey(key string) bool {
	s, _, err := ParseKey(key)
	return err == nil && s == SiteLocal
}

type PageInfo struct {
	Index  int    `json:"index"`
	Name   string `json:"name"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	// Video: the page is a video (mp4 / webm), played in the viewer
	Video bool `json:"video,omitempty"`
	// Delay is how long the page is shown (ms) when it is a frame of an animation: a work whose pages all have one
	// (a pixiv ugoira) is played in the viewer as one animation
	Delay int `json:"delay,omitempty"`
}

type TagInfo struct {
	NS   string `json:"ns"` // female | male | tag
	Name string `json:"name"`
}

// GallerySummary is a work summary for lists
type GallerySummary struct {
	Key           string    `json:"key"`
	Site          SiteID    `json:"site"`
	ID            string    `json:"id"`
	Title         string    `json:"title"`
	JapaneseTitle string    `json:"japaneseTitle"`
	Type          string    `json:"type"`
	Language      string    `json:"language"`
	LanguageLocal string    `json:"languageLocal"`
	Date          string    `json:"date"`
	Artists       []string  `json:"artists"`
	Groups        []string  `json:"groups"`
	Parodies      []string  `json:"parodies"`
	Characters    []string  `json:"characters"`
	Tags          []TagInfo `json:"tags"`
	PageCount     int       `json:"pageCount"`
	// Description is the work's own text (such as a post's body; "" for none), shown on the work page and saved
	// in ComicInfo.xml
	Description string `json:"description,omitempty"`
	// Stats are the site's numbers for the work (likes, views...: the ids in the plugin's BrowseSpec.Stats)
	Stats map[string]int `json:"stats,omitempty"`
	// Owner is the account the work belongs to (such as an X user's id), for settings kept per owner ("" for none)
	Owner string `json:"owner,omitempty"`
	// TitleCreators are the circle and artists the work's title names, from a site whose titles carry them
	// ("[Circle (Artist)] Title"; the plugin takes them out of the title). The app takes them as the work's
	// creators as they are, without looking them up
	TitleCreators *TitleCreators `json:"titleCreators,omitempty"`
	// Via is how the work came into the list it is in ("reposted by @x"...; "" for plainly), not kept with a bookmark
	Via string `json:"via,omitempty"`
	// ViaIcon is an icon marking the card for how it came ("repost"; "" for none), with Via as its tooltip
	ViaIcon string `json:"viaIcon,omitempty"`
	// Origin is the source of a work made from a page range (local works only)
	Origin *Origin `json:"origin,omitempty"`
}

// Origin is where a page range bookmark was cut from
type Origin struct {
	Key   string `json:"key"`   // key of the source gallery
	Title string `json:"title"` // title of the source gallery
	From  int    `json:"from"`  // first page (1-based)
	To    int    `json:"to"`    // last page (1-based, inclusive)
	// Tags reports whether the work info's artists and groups are the site's spellings (older ones hold the typed creator name)
	Tags bool `json:"tags,omitempty"`
}

// RangeRequest is what to create for a page range bookmark
type RangeRequest struct {
	SourceKey string   `json:"sourceKey"`
	From      int      `json:"from"` // 1-based
	To        int      `json:"to"`   // 1-based (inclusive)
	Title     string   `json:"title"`
	Artists   []string `json:"artists"`
	Circle    string   `json:"circle"`
	// SiteArtists / SiteGroups are the artists and groups as written on the source site (used by Favorites and the like)
	SiteArtists []string `json:"siteArtists"`
	SiteGroups  []string `json:"siteGroups"`
	// if Download is false no cbz is made; the bookmark just shows the source gallery's pages
	Download bool `json:"download"`
}

// DisplayTitle is the title to display (the Japanese title first, or the site's title with the English UI)
func (s *GallerySummary) DisplayTitle() string {
	if English() && s.Title != "" {
		return s.Title
	}
	if s.JapaneseTitle != "" {
		return s.JapaneseTitle
	}
	return s.Title
}

// AltTitle is the other title shown under the display title ("" if there is none)
func (s *GallerySummary) AltTitle() string {
	if s.JapaneseTitle == "" || s.JapaneseTitle == s.Title {
		return ""
	}
	if English() {
		return s.JapaneseTitle
	}
	return s.Title
}

// GalleryDetail is the work details including pages, for the viewer
type GalleryDetail struct {
	GallerySummary
	Pages []PageInfo `json:"pages"`
	// Attachments are the work's files that are not pages (archives, documents...), in the site's order. They are
	// kept in the work info (also in the cbz), so a saved work still knows them
	Attachments []Attachment `json:"attachments,omitempty"`
}

// Attachment is a file of a work that is not a page. Where it is fetched from is asked of the site when needed
// (the plugin's "attachment", like a page image), so an expiring URL is no problem
type Attachment struct {
	// Index is its place among the work's attachments (0-based; what the site is asked for it by)
	Index int    `json:"index"`
	Name  string `json:"name"`
	// Kind is what it is (AttachmentKind of its name when the site does not say): archive | document | audio | other
	Kind string `json:"kind"`
	// Size in bytes (0 when unknown)
	Size int64 `json:"size,omitempty"`
	// Importable: an archive the app reads, whose images and videos can be added to the work when it is downloaded
	// (set by the app when the work is opened)
	Importable bool `json:"importable,omitempty"`
}

// kinds of attachments, by file extension (an archive can later be opened and its images and videos shown as pages)
var attachmentKinds = map[string]string{
	"zip": "archive", "rar": "archive", "7z": "archive", "cbz": "archive", "cbr": "archive", "lzh": "archive", "tar": "archive", "gz": "archive",
	"pdf": "document", "psd": "document", "clip": "document", "ai": "document", "txt": "document", "doc": "document", "docx": "document",
	"mp3": "audio", "wav": "audio", "flac": "audio", "ogg": "audio", "m4a": "audio",
}

// AttachmentKind is the kind of an attachment by its name: archive, document, audio or other
func AttachmentKind(name string) string {
	i := strings.LastIndexByte(name, '.')
	if i < 0 {
		return "other"
	}
	if k, ok := attachmentKinds[strings.ToLower(name[i+1:])]; ok {
		return k
	}
	return "other"
}

type ListQuery struct {
	// Site is the site listed (the first site if empty)
	Site SiteID `json:"site,omitempty"`
	// View is the plugin's own screen listed (one of its BrowseSpec.Views; "" for its list screen). Query is then
	// what was entered on that screen
	View  string `json:"view,omitempty"`
	Query string `json:"query"`
	// Filters are the values of the site plugin's filters (BrowseSpec), such as its sort order and language
	Filters map[string]string `json:"filters"`
	Page    int               `json:"page"`
	// MinPages / MaxPages filter by page count (0 for no limit).
	// The source list's paging is kept and non-matching works are removed within each page (by the app; a plugin
	// may do it too)
	MinPages int `json:"minPages,omitempty"`
	MaxPages int `json:"maxPages,omitempty"`
	// Refresh: the user asked for the list again (its refresh button): plugins read it afresh, not from what they
	// keep
	Refresh bool `json:"refresh,omitempty"`
}

type ListResult struct {
	Items   []GallerySummary `json:"items"`
	Failed  []string         `json:"failed"`
	Total   int              `json:"total"`
	Page    int              `json:"page"`
	PerPage int              `json:"perPage"`
	// Hidden is the number of works removed from this page by the filters (page count etc.)
	Hidden int `json:"hidden"`
	// More: there is a next page. Used when the total is not known (Total -1), such as a timeline
	More bool `json:"more,omitempty"`
}

// FilterPages removes works not within MinPages / MaxPages and adds the count to Hidden
func (r *ListResult) FilterPages(minPages, maxPages int) {
	if minPages <= 0 && maxPages <= 0 {
		return
	}
	kept := r.Items[:0]
	for _, it := range r.Items {
		if (minPages > 0 && it.PageCount < minPages) || (maxPages > 0 && it.PageCount > maxPages) {
			r.Hidden++
			continue
		}
		kept = append(kept, it)
	}
	r.Items = kept
}

// FilterStats removes works whose stats are below the minimums chosen in the filters with a Stat (filters: the
// filters' values) and adds the count to Hidden. owners are the values kept for owners of works (owner -> filter
// id -> value): a work of such an owner uses them in place of the filters'. A work without the stat is kept
func (r *ListResult) FilterStats(spec *BrowseSpec, filters map[string]string, owners map[string]map[string]string) {
	if spec == nil {
		return
	}
	minsOf := func(values ...map[string]string) map[string]int {
		mins := map[string]int{}
		for _, f := range spec.Filters {
			if f.Stat == "" {
				continue
			}
			v := filters[f.ID]
			for _, over := range values {
				if o, ok := over[f.ID]; ok {
					v = o
				}
			}
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				mins[f.Stat] = n
			}
		}
		return mins
	}
	common := minsOf()
	kept := r.Items[:0]
	for _, it := range r.Items {
		mins := common
		if o := owners[it.Owner]; it.Owner != "" && o != nil {
			mins = minsOf(o)
		}
		low := false
		for stat, min := range mins {
			if v, ok := it.Stats[stat]; ok && v < min {
				low = true
			}
		}
		if low {
			r.Hidden++
			continue
		}
		kept = append(kept, it)
	}
	r.Items = kept
}

// FilterNG removes the works by the creators given (an artist or group name of theirs, in any case) and adds the
// count to Hidden
func (r *ListResult) FilterNG(ng []NGCreator) {
	if len(ng) == 0 {
		return
	}
	has := func(names []string, name string) bool {
		for _, n := range names {
			if strings.EqualFold(n, name) {
				return true
			}
		}
		return false
	}
	kept := r.Items[:0]
	for _, it := range r.Items {
		out := false
		for _, c := range ng {
			if (c.NS == "artist" && has(it.Artists, c.Name)) || (c.NS == "group" && has(it.Groups, c.Name)) {
				out = true
				break
			}
		}
		if out {
			r.Hidden++
			continue
		}
		kept = append(kept, it)
	}
	r.Items = kept
}

type Suggestion struct {
	NS    string `json:"ns"`
	Name  string `json:"name"`
	Count int    `json:"count"`
	// Label is what is shown for it when Name is not how people know it (choosing it still searches ns:Name)
	Label string `json:"label,omitempty"`
}
