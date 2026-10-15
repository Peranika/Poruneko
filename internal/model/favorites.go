package model

// Favorites: works by the bookmarked creators, and the feed kept of them

type FavoritesQuery struct {
	// Site is the site searched, with the names from its bookmarks (the first site if empty)
	Site SiteID `json:"site,omitempty"`
	// Filters are the values of the site plugin's filters for Favorites (BrowseSpec)
	Filters map[string]string `json:"filters"`
	Page    int               `json:"page"`
	// Tag narrows it to that artist ("artist:xxx") or group ("group:yyy")
	Tag            string `json:"tag"`
	IncludeGroups  bool   `json:"includeGroups"`
	HideBookmarked bool   `json:"hideBookmarked"`
	// ExcludeCollective leaves out bookmarked anthologies and magazines (works with many artists) as sources of names
	ExcludeCollective bool `json:"excludeCollective"`
	// MinPages / MaxPages filter by page count like the browse list (0 for no limit)
	MinPages int `json:"minPages,omitempty"`
	MaxPages int `json:"maxPages,omitempty"`
	// OnlyFresh lists only the works found new when Favorites was opened (a site whose Favorites is a feed)
	OnlyFresh bool `json:"onlyFresh,omitempty"`
}

// FavoriteName is an artist or group searched by Favorites
type FavoriteName struct {
	Tag       string `json:"tag"` // the site's search tag ("artist:xxx" / "group:yyy")
	Name      string `json:"name"`
	NS        string `json:"ns"`        // artist | group (or a kind of the plugin's own names)
	Bookmarks int    `json:"bookmarks"` // number of bookmarks with that name
	// Note is a small text after the name (the kind of a plugin's own name, such as "list")
	Note string `json:"note,omitempty"`
	// Parents are the tags of the names it belongs to (such as the lists a user is on). Names that are parents are
	// shown apart, above the others; choosing one shows only the names that belong to it
	Parents []string `json:"parents,omitempty"`
	// Parent shows the name above even when no name belongs to it
	Parent bool `json:"parent,omitempty"`
	// Open is one of the plugin's own screens the name can be opened in (such as a user's screen), with its input
	Open *ViewLink `json:"open,omitempty"`
}

// TitleCreators are a work's circle and artists as its title names them (either may be empty)
type TitleCreators struct {
	Circle  string   `json:"circle,omitempty"`
	Artists []string `json:"artists,omitempty"`
}

type FavoritesResult struct {
	ListResult
	Names []FavoriteName `json:"names"`
	// Feed is how the site's feed stands, when the app keeps its Favorites as a feed (nil otherwise)
	Feed *FeedStatus `json:"feed,omitempty"`
	// Fresh are the keys of the works listed that were found new when Favorites was opened (marked till looked at)
	Fresh []string `json:"fresh,omitempty"`
	// FreshTotal is how many of the whole list (not only this page) are fresh
	FreshTotal int `json:"freshTotal,omitempty"`
}

// FeedWork is a work of a creator's feed, as a site plugin gives it
type FeedWork struct {
	ID string `json:"id"`
	// Order puts the site's works in order, newer larger
	Order   int64           `json:"order"`
	Summary *GallerySummary `json:"summary,omitempty"`
}

// FeedResult is a creator's works newer than the cursor asked with (all of them for none)
type FeedResult struct {
	Works    []FeedWork `json:"works"`
	Cursor   string     `json:"cursor"`
	NewestAt int64      `json:"newestAt,omitempty"`
}

// FeedStatus is how a site's feed stands
type FeedStatus struct {
	// Creators are the creators followed; Importing those whose works are being taken in for the first time
	Creators  int `json:"creators"`
	Importing int `json:"importing"`
	// New is how many works were found since Favorites was last opened
	New int `json:"new"`
	// PausedUntil: the site asked for fewer requests, so checking waits until then (Unix ms; 0 when not)
	PausedUntil int64 `json:"pausedUntil,omitempty"`
	// Checking: a check of every creator the user asked for is under way, Checked of Creators done
	Checking bool `json:"checking,omitempty"`
	Checked  int  `json:"checked,omitempty"`
}
