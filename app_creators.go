package main

import (
	"context"
	"log"
	"poruneko/internal/apperr"
	"poruneko/internal/meta"
	"poruneko/internal/model"
	"slices"
	"time"
)

// Creator info of bookmarks: looked up on DLsite / FANZA (or from the site), chosen among candidates, or set by hand

// resolve fetches creator info from DLsite / FANZA (or takes the work's own for non-Japanese works) and applies it to the bookmark
func (a *App) resolve(key string) {
	if model.IsLocalKey(key) {
		return // local works use the creator info entered when they were made
	}
	if !a.mark(a.resolving, key, true) {
		return
	}
	defer a.mark(a.resolving, key, false)

	b, ok := a.st.Bookmark(key)
	if !ok {
		return
	}
	var info model.CreatorInfo
	if tc := b.Summary.TitleCreators; tc != nil && (tc.Circle != "" || len(tc.Artists) > 0) {
		// the title names them (a site that writes "[Circle (Artist)] Title")
		info = meta.FromTitle(&b.Summary)
	} else if pluginInfoOf(b.Summary.Site).Creators.FromSite || !lookupCreator(&b.Summary) {
		info = meta.FromSite(&b.Summary)
	} else {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		set := a.st.Settings()
		info = meta.Resolve(ctx, &b.Summary, set.MetaSources, set.FallbackSources)
	}
	a.st.Update(key, func(x *model.Bookmark) {
		// do not overwrite if it was set manually while resolving
		if x.Creator.Status != model.CreatorManual {
			x.Creator = info
		}
	})
	a.notifyBookmarks()
	a.refreshArchiveMeta(key)
}

// refreshArchiveMeta updates ComicInfo.xml of a work with a built cbz to the latest creator info
func (a *App) refreshArchiveMeta(key string) {
	if err := a.lib.RefreshMeta(key); err != nil {
		log.Printf("[library] refresh meta %s: %v", key, err)
	}
}

func (a *App) ResolveCreator(key string) (model.Bookmark, error) {
	if model.IsLocalKey(key) {
		return model.Bookmark{}, apperr.New("creator.autoNotForRange", "creator info cannot be resolved automatically for page range bookmarks")
	}
	if _, err := a.updateBookmark(key, func(b *model.Bookmark) { b.Creator.Status = model.CreatorPending }); err != nil {
		return model.Bookmark{}, err
	}
	a.resolve(key)
	b, _ := a.st.Bookmark(key)
	return b, nil
}

// CandidateFromURL reads creator info from a product page the user found (DLsite / FANZA Doujin only)
func (a *App) CandidateFromURL(rawURL string) (model.CreatorCandidate, error) {
	ctx, cancel := context.WithTimeout(a.ctx, time.Minute)
	defer cancel()
	return meta.CandidateFromURL(ctx, rawURL)
}

// UnlinkCreatorSource removes the link to the product page that creator info came from, keeping the names
// (when the linked page was the wrong work). The info counts as set manually afterwards.
func (a *App) UnlinkCreatorSource(key string) (model.Bookmark, error) {
	b, err := a.updateBookmark(key, func(b *model.Bookmark) {
		c := &b.Creator
		c.Status, c.Source = model.CreatorManual, "manual"
		c.ProductID, c.ProductTitle, c.URL, c.Score = "", "", "", 0
	})
	if err == nil {
		go a.refreshArchiveMeta(key)
	}
	return b, err
}

func (a *App) SearchCreatorCandidates(term string) []model.CreatorCandidate {
	ctx, cancel := context.WithTimeout(a.ctx, time.Minute)
	defer cancel()
	set := a.st.Settings()
	return meta.SearchCandidates(ctx, term, append(slices.Clone(set.MetaSources), set.FallbackSources...))
}

// SetCreator sets the creator and circle manually. Passing candidate also records its work info.
func (a *App) SetCreator(key string, circle string, artists []string, candidate *model.CreatorCandidate) (model.Bookmark, error) {
	if artists == nil {
		artists = []string{}
	}
	b, err := a.updateBookmark(key, func(b *model.Bookmark) {
		c := b.Creator
		c.Status, c.Circle, c.Artists, c.Source = model.CreatorManual, circle, artists, "manual"
		c.ResolvedAt = time.Now().UnixMilli()
		if candidate != nil {
			c.Source, c.ProductID, c.ProductTitle, c.URL, c.Score =
				candidate.Source, candidate.ProductID, candidate.ProductTitle, candidate.URL, candidate.Score
		}
		b.Creator = c
	})
	if err != nil {
		return b, err
	}
	go a.refreshArchiveMeta(key)
	return b, nil
}
