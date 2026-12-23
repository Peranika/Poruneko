package main

import (
	"context"
	"encoding/base64"
	"fmt"
	"log"
	"poruneko/internal/apperr"
	"poruneko/internal/library"
	"poruneko/internal/model"
	"slices"
	"strings"
	"time"
)

// API for bookmarks: adding and removing them, page ranges, their tags, titles and thumbnails (creator info:
// app_creators.go, downloads: app_downloads.go)

func (a *App) Bookmarks() []model.Bookmark { return a.st.Bookmarks() }

func errNotBookmarked() error { return apperr.New("bookmark.notBookmarked", "not bookmarked") }

// updateBookmark changes a bookmark and notifies the frontend (an error if it is not bookmarked)
func (a *App) updateBookmark(key string, fn func(b *model.Bookmark)) (model.Bookmark, error) {
	b, ok := a.st.Update(key, fn)
	if !ok {
		return b, errNotBookmarked()
	}
	a.notifyBookmarks()
	return b, nil
}

// Works in the local folders have records like bookmarks (for their tags, series and creator info) but are not
// bookmarks: they are listed in their folder's tab only and cannot be bookmarked

func (a *App) IsBookmarked(key string) bool { return a.st.Has(key) && !model.IsFileKey(key) }

func (a *App) AddBookmark(s model.GallerySummary) model.Bookmark {
	if b, ok := a.st.Bookmark(s.Key); ok || model.IsFileKey(s.Key) {
		return b
	}
	// how it came into the list it was bookmarked from is not the work's
	s.Via, s.ViaIcon = "", ""
	b := model.Bookmark{
		Key:      s.Key,
		AddedAt:  time.Now().UnixMilli(),
		Summary:  s,
		Creator:  model.CreatorInfo{Status: model.CreatorPending, Artists: []string{}},
		Download: model.DownloadState{Status: model.DownloadNone, Total: s.PageCount},
	}
	a.st.Put(b)
	a.notifyBookmarks()
	go a.resolve(b.Key)
	if a.st.Settings().AutoDownload {
		a.dl.Enqueue(b.Key)
	}
	return b
}

func (a *App) RemoveBookmark(key string) error {
	if !a.st.Has(key) || model.IsFileKey(key) {
		return nil
	}
	a.dl.Pause(key)
	defer a.notifyBookmarks()
	// leaving its series changes the numbers of the remaining works
	if x, _, ok := a.st.SeriesOf(key); ok {
		defer a.seriesChanged(slices.DeleteFunc(x.Keys, func(k string) bool { return k == key }))
	}
	// a local work made from a page range exists only as its cbz, so delete it with the bookmark
	if model.IsLocalKey(key) || a.st.Settings().DeleteFilesOnUnbookmark {
		err := a.lib.DeleteAll(key)
		a.st.Remove(key)
		return err
	}
	// the cbz is kept or not per the settings, but in-progress pages (.parts) and a chosen thumbnail are useless afterwards, so delete them
	a.lib.DeleteWork(key)
	a.lib.DeleteCustomThumb(key)
	a.st.Remove(key)
	return nil
}

// BookmarkRange cuts out the given page range of a gallery and bookmarks it as a local work.
// The user gives the creator, circle and title. The cbz is built in the background and progress is reported like downloads.
// If req.Download is false no cbz is made and the source gallery's pages are shown (StartDownload can make it later).
func (a *App) BookmarkRange(req model.RangeRequest) (model.Bookmark, error) {
	src, err := a.lib.Detail(a.ctx, req.SourceKey)
	if err != nil {
		return model.Bookmark{}, err
	}
	if req.From > req.To {
		req.From, req.To = req.To, req.From
	}
	if req.From < 1 || req.To > len(src.Pages) {
		return model.Bookmark{}, apperr.New("range.invalid", fmt.Sprintf("invalid page range (1-%d)", len(src.Pages)), "max", len(src.Pages))
	}
	req.Artists = slices.DeleteFunc(req.Artists, func(s string) bool { return strings.TrimSpace(s) == "" })
	if len(req.Artists) == 0 {
		return model.Bookmark{}, apperr.New("range.noArtist", "artist name is required")
	}
	req.Title, req.Circle = strings.TrimSpace(req.Title), strings.TrimSpace(req.Circle)
	if req.Title == "" {
		return model.Bookmark{}, apperr.New("range.noTitle", "title is required")
	}

	dst := library.RangeDetail(src, req)
	if a.st.Has(dst.Key) {
		return model.Bookmark{}, apperr.New("range.duplicate", "the same page range is already bookmarked")
	}
	status := model.DownloadNone
	if req.Download {
		status = model.DownloadDownloading
	}
	b := model.Bookmark{
		Key:      dst.Key,
		AddedAt:  time.Now().UnixMilli(),
		Summary:  dst.GallerySummary,
		Creator:  model.CreatorInfo{Status: model.CreatorManual, Circle: req.Circle, Artists: req.Artists, Source: "local", ResolvedAt: time.Now().UnixMilli()},
		Download: model.DownloadState{Status: status, Total: len(dst.Pages)},
	}
	a.st.Put(b)
	a.notifyBookmarks()

	if req.Download {
		a.startRangeBuild(src, dst)
	}
	return b, nil
}

// startRangeBuild builds a page range cbz in the background (fetched pages are skipped, so it can resume)
func (a *App) startRangeBuild(src, dst *model.GalleryDetail) {
	if !a.mark(a.building, dst.Key, true) {
		return
	}
	setState := func(fn func(s *model.DownloadState)) {
		if nb, ok := a.st.Update(dst.Key, func(x *model.Bookmark) { fn(&x.Download) }); ok {
			a.emitProgress(dst.Key, nb.Download)
		}
	}
	setState(func(s *model.DownloadState) {
		s.Status, s.Total = model.DownloadDownloading, len(dst.Pages)
		s.ClearError()
	})
	go func() {
		defer a.mark(a.building, dst.Key, false)
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		defer cancel()
		err := a.lib.BuildRange(ctx, src, dst, func(done, total int) {
			setState(func(s *model.DownloadState) { s.Done = done })
		})
		if err != nil {
			log.Printf("[range] %s: %v", dst.Key, err)
			setState(func(s *model.DownloadState) { s.Fail(err) })
			return
		}
		setState(func(s *model.DownloadState) {
			s.Status, s.Done = model.DownloadDone, len(dst.Pages)
			s.ClearError()
		})
		a.notifyBookmarks()
	}()
}

// retryRange builds the cbz of a page range bookmark (resuming one stopped by an error or interruption)
func (a *App) retryRange(key string) error {
	b, ok := a.st.Bookmark(key)
	if !ok || b.Summary.Origin == nil {
		return apperr.New("range.noOrigin", "page range information is missing")
	}
	if b.Download.Status == model.DownloadDone && a.lib.ArchivePath(key) != "" {
		return nil
	}
	o := b.Summary.Origin
	src, err := a.lib.Detail(a.ctx, o.Key)
	if err != nil {
		return apperr.Wrap(err, "range.sourceUnavailable", "cannot load the source gallery")
	}
	dst := library.RangeDetail(src, model.RangeRequest{
		SourceKey: o.Key, From: o.From, To: o.To, Title: b.Summary.DisplayTitle(), Artists: b.Creator.Artists, Circle: b.Creator.Circle,
		SiteArtists: b.Summary.Artists, SiteGroups: b.Summary.Groups,
	})
	dst.Origin.Tags = o.Tags // keep older ones (which contain the creator name) as they are
	a.startRangeBuild(src, dst)
	return nil
}

// SetRangeTags sets the artists and groups of a page range bookmark as written on the source site.
// Used by Favorites and the like (separate from the creator display name). Also written to the info in the cbz.
func (a *App) SetRangeTags(key string, artists, groups []string) (model.Bookmark, error) {
	if !model.IsLocalKey(key) {
		return model.Bookmark{}, apperr.New("range.notRange", "not a page range bookmark")
	}
	clean := func(ss []string) []string {
		out := []string{}
		for _, s := range ss {
			s = strings.ToLower(strings.TrimSpace(s))
			if s != "" && !slices.Contains(out, s) {
				out = append(out, s)
			}
		}
		return out
	}
	artists, groups = clean(artists), clean(groups)
	b, err := a.updateBookmark(key, func(b *model.Bookmark) {
		b.Summary.Artists, b.Summary.Groups = artists, groups
		if b.Summary.Origin != nil {
			b.Summary.Origin.Tags = true
		}
	})
	if err != nil {
		return b, err
	}
	if err := a.lib.UpdateInfo(key, func(d *model.GalleryDetail) {
		d.Artists, d.Groups = artists, groups
		if d.Origin != nil {
			d.Origin.Tags = true
		}
	}); err != nil {
		log.Printf("[range] %s: update info: %v", key, err)
	}
	return b, nil
}

// lookupCreator reports whether to look up the creator on DLsite / FANZA: only for Japanese works, and works without
// a language (mostly CG sets). For translated works the site's romanized names are the familiar ones, so they are used as they are.
func lookupCreator(s *model.GallerySummary) bool {
	return s.Language == "japanese" || s.Language == ""
}

// cleanTags trims spaces around tags and merges duplicates that differ only in case
func cleanTags(tags []string) []string {
	clean := []string{}
	for _, t := range tags {
		t = strings.Join(strings.Fields(t), " ")
		if t != "" && !slices.ContainsFunc(clean, func(c string) bool { return strings.EqualFold(c, t) }) {
			clean = append(clean, t)
		}
	}
	return clean
}

// UpdateTags adds the add tags to and removes the remove tags from several bookmarks (e.g. tagging a whole series)
func (a *App) UpdateTags(keys, add, remove []string) {
	add, remove = cleanTags(add), cleanTags(remove)
	for _, k := range keys {
		a.st.Update(k, func(b *model.Bookmark) {
			tags := slices.DeleteFunc(slices.Clone(b.Tags), func(t string) bool {
				return slices.ContainsFunc(remove, func(r string) bool { return strings.EqualFold(r, t) })
			})
			b.Tags = cleanTags(append(tags, add...))
		})
	}
	a.notifyBookmarks()
}

// RenameTag renames a tag (replacing it on every bookmark that has it, merging if the new name is already there).
// Returns the number of bookmarks changed
func (a *App) RenameTag(from, to string) (int, error) {
	to = strings.Join(strings.Fields(to), " ")
	if to == "" {
		return 0, apperr.New("tags.noName", "tag name is required")
	}
	n := 0
	for _, b := range a.st.Bookmarks() {
		if !slices.Contains(b.Tags, from) {
			continue
		}
		a.st.Update(b.Key, func(x *model.Bookmark) {
			tags := slices.Clone(x.Tags)
			tags[slices.Index(tags, from)] = to
			x.Tags = cleanTags(tags)
		})
		n++
	}
	if n > 0 {
		a.notifyBookmarks()
	}
	return n, nil
}

// SetCustomThumb sets a bookmark's thumbnail to an image made from the page and area the user chose.
// The frontend crops the image (WebP) and passes it as base64 (it can decode AVIF and the like)
func (a *App) SetCustomThumb(key string, spec model.ThumbSpec, imageBase64 string) (model.Bookmark, error) {
	if !a.st.Has(key) {
		return model.Bookmark{}, errNotBookmarked()
	}
	data, err := base64.StdEncoding.DecodeString(imageBase64)
	if err != nil || len(data) == 0 {
		return model.Bookmark{}, apperr.New("thumb.invalidImage", "invalid thumbnail image")
	}
	if err := a.lib.SaveCustomThumb(key, data); err != nil {
		return model.Bookmark{}, apperr.Wrap(err, "thumb.saveFailed", "failed to save the thumbnail")
	}
	spec.UpdatedAt = time.Now().UnixMilli()
	return a.updateBookmark(key, func(b *model.Bookmark) { b.CustomThumb = &spec })
}

// ClearCustomThumb resets the thumbnail to the gallery cover
func (a *App) ClearCustomThumb(key string) (model.Bookmark, error) {
	a.lib.DeleteCustomThumb(key)
	return a.updateBookmark(key, func(b *model.Bookmark) { b.CustomThumb = nil })
}

// SetBookmarkTitle gives a bookmark the user's own title ("" or the work's own title goes back to it).
// The cbz is renamed and its ComicInfo.xml updated when the file name format uses the title.
func (a *App) SetBookmarkTitle(key, title string) (model.Bookmark, error) {
	title = strings.Join(strings.Fields(title), " ")
	b, err := a.updateBookmark(key, func(b *model.Bookmark) {
		if title == b.Summary.DisplayTitle() {
			title = ""
		}
		b.CustomTitle = title
	})
	if err == nil {
		go a.refreshArchiveMeta(key)
	}
	return b, err
}

// SetBookmarkTags sets the user's tags on a bookmark (replacing them with tags)
func (a *App) SetBookmarkTags(key string, tags []string) (model.Bookmark, error) {
	clean := cleanTags(tags)
	return a.updateBookmark(key, func(b *model.Bookmark) { b.Tags = clean })
}

// SetBookmarkRating gives a bookmark the user's own rating of 1 to 5 stars (0 clears it)
func (a *App) SetBookmarkRating(key string, rating int) (model.Bookmark, error) {
	rating = max(0, min(5, rating))
	return a.updateBookmark(key, func(b *model.Bookmark) { b.Rating = rating })
}

// SetBookmarkPageOrder keeps the pages the user moved in the viewer (Bookmark.PageOrder; empty: all in their own place)
func (a *App) SetBookmarkPageOrder(key string, moved map[int]int) (model.Bookmark, error) {
	if len(moved) == 0 {
		moved = nil
	}
	return a.updateBookmark(key, func(b *model.Bookmark) { b.PageOrder = moved })
}

// downloadChoice is what the user chose to download (something must be)
func downloadChoice(pages bool, attachments []int) (*model.DownloadChoice, error) {
	if !pages && len(attachments) == 0 {
		return nil, apperr.New("download.nothingChosen", "nothing to download")
	}
	return model.NewDownloadChoice(pages, attachments), nil
}
