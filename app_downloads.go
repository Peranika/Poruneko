package main

import (
	"context"
	"log"
	"poruneko/internal/apperr"
	"poruneko/internal/library"
	"poruneko/internal/model"
	"poruneko/internal/store"
	"time"
)

// Downloads of bookmarks: starting, choosing what of a work is saved, pausing, deleting, checking what is on disk,
// and the temporary files of pages

// notDownloaded is the download state of a work with nothing saved
func notDownloaded(b *model.Bookmark) model.DownloadState {
	return model.DownloadState{Status: model.DownloadNone, Total: b.Summary.PageCount}
}

// resetDownload makes a work one with nothing saved (what was chosen of its attachments goes too: its pages are the
// site's again)
func resetDownload(b *model.Bookmark) {
	b.Download = notDownloaded(b)
	b.DownloadChoice = nil
}

// StartDownload starts a download (page range bookmarks resume their build)
func (a *App) StartDownload(key string) error {
	if model.IsFileKey(key) {
		return nil // the user's own archive is already on disk
	}
	if model.IsLocalKey(key) {
		return a.retryRange(key)
	}
	a.dl.Enqueue(key)
	return nil
}

// DownloadOptions is what can be chosen to download of a work: its pages, and the archives among its attachments
// (their images and videos are added after the pages)
type DownloadOptions struct {
	Pages       int                `json:"pages"`
	Attachments []model.Attachment `json:"attachments"`
}

// DownloadOptions lists what of a work can be downloaded (no attachments: only its pages, nothing to choose)
func (a *App) DownloadOptions(key string) (DownloadOptions, error) {
	d, err := a.lib.Detail(a.ctx, key)
	if err != nil {
		return DownloadOptions{}, err
	}
	o := DownloadOptions{Pages: len(d.Pages), Attachments: []model.Attachment{}}
	// a saved work's pages include those of the attachments it was downloaded with: count the post's own files
	if b, ok := a.st.Bookmark(key); ok && b.DownloadChoice != nil && b.DownloadChoice.Planned {
		if b.DownloadChoice.Pages {
			o.Pages = b.DownloadChoice.SitePages
		} else if n, err := a.sitePageCount(key); err == nil {
			o.Pages = n // none of them were kept: only the site knows
		} else {
			return DownloadOptions{}, err
		}
	}
	for _, at := range d.Attachments {
		if library.CanOpenArchive(at.Name) {
			o.Attachments = append(o.Attachments, at)
		}
	}
	return o, nil
}

// sitePageCount is how many pages a work has on its site
func (a *App) sitePageCount(key string) (int, error) {
	p, id, err := workSite(key)
	if err != nil {
		return 0, err
	}
	ctx, cancel := context.WithTimeout(a.ctx, time.Minute)
	defer cancel()
	d, err := p.Gallery(ctx, id)
	if err != nil {
		return 0, err
	}
	return len(d.Pages), nil
}

// StartDownloadWith starts a download of what was chosen: the work's pages (pages) and archives among its
// attachments (by Attachment.Index)
func (a *App) StartDownloadWith(key string, pages bool, attachments []int) error {
	c, err := downloadChoice(pages, attachments)
	if err != nil {
		return err
	}
	if _, ok := a.st.Update(key, func(b *model.Bookmark) { b.DownloadChoice = c }); !ok {
		return errNotBookmarked()
	}
	return a.StartDownload(key)
}

// ChangeDownloadChoice chooses again what to keep of a downloaded work with attachments: its cbz is built again
// with the pages and archives now chosen. What it keeps is taken from the saved work; only what was added is
// downloaded
func (a *App) ChangeDownloadChoice(key string, pages bool, attachments []int) error {
	next, err := downloadChoice(pages, attachments)
	if err != nil {
		return err
	}
	b, ok := a.st.Bookmark(key)
	if !ok {
		return errNotBookmarked()
	}
	if b.Download.Status != model.DownloadDone || model.IsFileKey(key) || model.IsLocalKey(key) {
		return apperr.New("download.notDownloaded", "not downloaded yet")
	}
	if b.DownloadChoice.Same(next) {
		return nil
	}
	if err := a.lib.Rechoose(key, b.DownloadChoice, next); err != nil {
		return err
	}
	a.st.Update(key, func(b *model.Bookmark) {
		b.DownloadChoice = next
		b.Download = notDownloaded(b)
	})
	a.dl.Enqueue(key)
	a.notifyBookmarks()
	return nil
}

func (a *App) PauseDownload(key string) { a.dl.Pause(key) }

func (a *App) DeleteDownload(key string) error {
	if model.IsFileKey(key) {
		return nil // the user's own archive is never deleted
	}
	if model.IsLocalKey(key) {
		// deleting the cbz turns it back into a bookmark that shows the source gallery's pages
		if a.isBuilding(key) {
			return apperr.New("download.deleteWhileBuilding", "cannot delete while the cbz is being built")
		}
	} else {
		a.dl.Pause(key)
	}
	if err := a.lib.Delete(key); err != nil {
		return err
	}
	a.st.Update(key, func(b *model.Bookmark) { resetDownload(b) })
	a.notifyBookmarks()
	return nil
}

// VerifyDownloads checks that the cbz of each downloaded bookmark exists and resets those deleted
// outside the app to unsaved (page range bookmarks go back to showing the source gallery's pages).
// Called at startup and when the Bookmarks screen opens.
func (a *App) VerifyDownloads() {
	var keys []string
	for _, b := range a.st.Bookmarks() {
		// the user's own archives are checked by the library scan (a missing one is marked, not reset)
		if b.Download.Status == model.DownloadDone && !model.IsFileKey(b.Key) {
			keys = append(keys, b.Key)
		}
	}
	a.resetMissing(keys)
}

// resetMissing resets the download state of the keys whose cbz is missing to unsaved
func (a *App) resetMissing(keys []string) {
	missing := a.lib.FindMissing(keys)
	for _, k := range missing {
		a.st.Update(k, func(b *model.Bookmark) {
			resetDownload(b)
			b.ArchiveFile = ""
		})
	}
	if len(missing) > 0 {
		log.Printf("[library] reset %d bookmarks whose cbz is missing: %v", len(missing), missing)
		a.notifyBookmarks()
	}
}

// isViewCache reports whether a work dir only holds pages saved while viewing
// (works downloading, queued, paused or failed need them to resume, so they are excluded)
func (a *App) isViewCache(key string) bool {
	b, ok := a.st.Bookmark(key)
	return ok && b.Download.Status == model.DownloadNone && !a.isBuilding(key)
}

// cleanTempFiles cleans up temporary files at startup. Work dirs of non-bookmarked works are always deleted;
// pages saved while viewing are deleted when the setting is "Delete at startup" or "Delete when the viewer closes"
// (with "Make a cbz when all pages are saved", complete works are made into cbz files)
func (a *App) cleanTempFiles() {
	policy := a.st.Settings().TempFiles
	n := 0
	for _, k := range a.lib.WorkKeys() {
		orphan := !a.st.Has(k)
		if orphan || (policy != store.TempFilesPack && a.isViewCache(k)) {
			a.lib.DeleteWork(k)
			n++
			continue
		}
		// also make cbz files of works whose pages were all saved by the last run
		a.pageCached(k)
	}
	if n > 0 {
		log.Printf("[library] deleted %d temporary work dirs", n)
	}
}

// pageCached is called when a page is saved while viewing.
// With "Make a cbz when all pages are saved", once all pages are there it is queued as a download and packed into a cbz
// (the pages are already there, so nothing is fetched; it only adds the work info and thumbnail)
func (a *App) pageCached(key string) {
	if a.st.Settings().TempFiles != store.TempFilesPack || !a.isViewCache(key) {
		return
	}
	b, _ := a.st.Bookmark(key)
	if n := b.Summary.PageCount; n > 0 && a.lib.CountLocalPages(key, n) >= n {
		log.Printf("[library] %s: all pages cached, building the cbz", key)
		a.dl.Enqueue(key)
	}
}

// OpenFolder opens the save location in Explorer (with the cbz selected if it exists)
func (a *App) OpenFolder(key string) error {
	path, isFile := a.lib.RevealPath(key)
	if path == "" {
		return apperr.New("download.notDownloaded", "not downloaded yet")
	}
	return a.sh.reveal(path, isFile)
}
