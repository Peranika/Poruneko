package main

import (
	"testing"

	"poruneko/internal/model"
)

func TestVersionsShareTitleAndCreator(t *testing.T) {
	g := func(key, title string, artists ...string) *model.GallerySummary {
		return &model.GallerySummary{Key: key, Site: "s", Title: title, Artists: artists}
	}
	ix := versionIndex{}
	for _, b := range []*model.GallerySummary{g("s:1", "Pepe  Collection", "Pepe"), g("s:2", "Fanbox", "A")} {
		k := versionKey(b.Site, b.Title)
		ix[k] = append(ix[k], b)
	}
	cases := []struct {
		w    *model.GallerySummary
		want string
	}{
		{g("s:3", "pepe collection", "pepe"), "s:1"}, // case and spaces aside
		{g("s:1", "Pepe Collection", "Pepe"), ""},    // the work itself
		{g("s:4", "Fanbox", "B"), ""},                // another creator's
		{g("s:5", "Fanbox"), ""},                     // no creator to tell
		{&model.GallerySummary{Key: "t:6", Site: "t", Title: "Fanbox", Artists: []string{"A"}}, ""}, // another site's
	}
	for _, c := range cases {
		if got := ix.of(c.w); got != c.want {
			t.Errorf("%s %q: got %q, want %q", c.w.Key, c.w.Title, got, c.want)
		}
	}
}
