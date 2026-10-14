package main

import (
	"strings"

	"poruneko/internal/model"
)

// Versions of a work: a site may have a work again under another id (uploaded again, or with pages added). Two
// works are versions of one when they are of the same site, have the same title and share a creator (an artist or a
// circle). The frontend tells them the same way (versions.ts)

// versionTitle is a title as versions are compared by (case and runs of spaces left out)
func versionTitle(s string) string { return strings.Join(strings.Fields(strings.ToLower(s)), " ") }

// shareCreator reports whether two works have an artist or a circle in common
func shareCreator(a, b *model.GallerySummary) bool {
	names := map[string]bool{}
	for _, n := range append(append([]string{}, a.Artists...), a.Groups...) {
		names[strings.ToLower(n)] = true
	}
	for _, n := range append(append([]string{}, b.Artists...), b.Groups...) {
		if names[strings.ToLower(n)] {
			return true
		}
	}
	return false
}

// versionIndex is the bookmarked works by site and title
type versionIndex map[string][]*model.GallerySummary

func versionKey(site model.SiteID, title string) string {
	return string(site) + "\x1f" + versionTitle(title)
}

// bookmarkedVersions indexes the bookmarks for finding other versions of works
func (a *App) bookmarkedVersions() versionIndex {
	ix := versionIndex{}
	for _, b := range a.st.Bookmarks() {
		s := b.Summary
		if s.Title == "" {
			continue
		}
		k := versionKey(s.Site, s.Title)
		ix[k] = append(ix[k], &s)
	}
	return ix
}

// of is the key of a bookmarked other version of a work ("" for none)
func (ix versionIndex) of(g *model.GallerySummary) string {
	if g == nil || g.Title == "" {
		return ""
	}
	for _, s := range ix[versionKey(g.Site, g.Title)] {
		if s.Key != g.Key && shareCreator(s, g) {
			return s.Key
		}
	}
	return ""
}

// had reports whether the user has a work: it or another version of it is bookmarked (g: its info, nil when not
// known)
func (a *App) had(ix versionIndex, site model.SiteID, id string, g *model.GallerySummary) bool {
	if _, ok := a.st.Bookmark(model.MakeKey(site, id)); ok {
		return true
	}
	return ix.of(g) != ""
}

// withoutHad leaves out of a list the works the user has
func (a *App) withoutHad(ix versionIndex, items []model.GallerySummary) []model.GallerySummary {
	out := items[:0:0]
	for i := range items {
		if !a.had(ix, items[i].Site, items[i].ID, &items[i]) {
			out = append(out, items[i])
		}
	}
	return out
}
