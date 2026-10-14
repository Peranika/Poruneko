package model

// Sites: what a site plugin offers the screens (lists, filters, its own screens) and its state

import (
	"math"
	"strconv"
)

// FavoritesQuery is the query for listing works by the artists (and groups) of bookmarked works
// SiteInfo is an available site (from a site plugin)
type SiteInfo struct {
	ID   SiteID `json:"id"`
	Name string `json:"name"`
	// Favorites reports whether the site can list works by several artists (the Favorites screen)
	Favorites bool `json:"favorites"`
	// Icon is the site's icon from its plugin (a data URL; "" for none)
	Icon string `json:"icon"`
	// Dir is where the site's works are saved
	Dir string `json:"dir"`
	// Browse is what the site's list screen offers (from its plugin; nil for none)
	Browse *BrowseSpec `json:"browse"`
	// FromURL: works can be added from their URL on the site (the plugin reads the URL)
	FromURL bool `json:"fromURL"`
	// OwnFavorites: Favorites lists the plugin's own choice of works, not works by the bookmarked artists
	OwnFavorites bool `json:"ownFavorites"`
	// Feed: the app keeps the site's Favorites as a feed (checking its creators for new works now and then)
	Feed bool `json:"feed,omitempty"`
	// FavoriteNames: with OwnFavorites, the plugin gives the names Favorites can be narrowed by (its lists and
	// users...)
	FavoriteNames bool `json:"favoriteNames"`
	// FileNameFormat is the file name format the plugin suggests for its works ("" to use the common one)
	FileNameFormat string `json:"fileNameFormat"`
	// Status: the plugin tells its state (SiteStatus), shown on the site's tab
	Status bool `json:"status"`
	// Login: the user can sign in to the site in a window of the app (SiteLogin), which fills the plugin's login
	// settings
	Login bool `json:"login"`
	// Version and Hosts are the plugin's version and the hosts it connects to (shown on the site's tab)
	Version string   `json:"version"`
	Hosts   []string `json:"hosts"`
	// LoadMore is when the plugin suggests loading the next page while scrolling ("" for LoadMoreNear)
	LoadMore string `json:"loadMore"`
}

// when a list loads its next page while scrolling (Settings.SiteLoadMore, SiteInfo.LoadMore)
const (
	LoadMoreNear   = "near"   // when the end of the list comes near
	LoadMoreBottom = "bottom" // when scrolling on at the bottom of the list
	LoadMoreButton = "button" // only with the button at the bottom
)

// IsLoadMore reports whether s is one of the LoadMore* values
func IsLoadMore(s string) bool {
	return s == LoadMoreNear || s == LoadMoreBottom || s == LoadMoreButton
}

// Text is a text in each UI language ({"ja": ..., "en": ...})
type Text map[string]string

// BrowseSpec is what a site plugin's list screen offers: the search box's hint and the filters above the list.
// The app draws them; their values go to the plugin as ListQuery.Filters (FavoritesQuery.Filters for Favorites)
type BrowseSpec struct {
	Placeholder Text         `json:"placeholder,omitempty"`
	Filters     []FilterSpec `json:"filters"`
	// Namespaces are the kinds of the site's tags ("female", "artist"...): how the app names and colors them
	Namespaces []Namespace `json:"namespaces,omitempty"`
	// Stats are the numbers the site's works have (GallerySummary.Stats), shown on the works
	Stats []StatSpec `json:"stats,omitempty"`
	// CreatorLabels are what the site calls the creators the app calls circle ("group") and artist ("artist"),
	// such as an account's display name and id
	CreatorLabels map[string]Text `json:"creatorLabels,omitempty"`
	// Views are the plugin's own screens, added to the site's tab: a list of works for what is entered on it (such
	// as a user's posts for a user)
	Views []ViewSpec `json:"views,omitempty"`
	// FavoritesLabel / FavoritesIcon name the Favorites screen when it shows the plugin's own choice (such as the
	// user's lists; "Favorites" and its heart if empty)
	FavoritesLabel Text   `json:"favoritesLabel,omitempty"`
	FavoritesIcon  string `json:"favoritesIcon,omitempty"`
	// FavoritesScoped: one of the names above (FavoriteName.Parent / Parents) is always chosen on Favorites, the
	// first at first: there is no "all" above, as they are different lists (such as new works and bookmarks)
	FavoritesScoped bool `json:"favoritesScoped,omitempty"`
}

// ViewSpec is a plugin's own screen: an input (which can be taken from the clipboard) and the works the plugin
// lists for it (ListQuery.View, ListQuery.Query)
type ViewSpec struct {
	ID    string `json:"id"`
	Label Text   `json:"label"`
	// Icon is one of the app's icons for the screen ("user"...)
	Icon        string `json:"icon,omitempty"`
	Placeholder Text   `json:"placeholder,omitempty"`
	// Hint is shown while nothing has been entered
	Hint Text `json:"hint,omitempty"`
	// Namespaces are the kinds of the works' names (such as "artist") whose links open this screen with the name
	Namespaces []string `json:"namespaces,omitempty"`
	// Aliases are kinds of names that stand for a work's name of the first of Namespaces (such as a display name
	// for a user id): their links open this screen with the work's name of that kind
	Aliases []string `json:"aliases,omitempty"`
}

// ViewHeader is what the plugin shows above the works of its own screen for an input (the plugin's "viewHeader")
type ViewHeader struct {
	// Owner is the owner of works the screen is about (such as a user's id): the app offers the values of the
	// filters with a Stat kept for them in the header
	Owner    string `json:"owner,omitempty"`
	Title    string `json:"title"`
	Subtitle string `json:"subtitle,omitempty"`
	Text     string `json:"text,omitempty"`
	// Image is a small picture's URL (an icon)
	Image   string       `json:"image,omitempty"`
	Actions []ViewAction `json:"actions,omitempty"`
}

// ViewAction is a button of a view's header: it asks the plugin to do it ("viewAction"), or with Items opens a menu
// of more actions
type ViewAction struct {
	ID    string `json:"id"`
	Label Text   `json:"label"`
	Icon  string `json:"icon,omitempty"`
	// Active shows it as on (such as following, or being on a list)
	Active bool `json:"active,omitempty"`
	// Confirm is asked before doing it ("" to do it at once)
	Confirm Text         `json:"confirm,omitempty"`
	Items   []ViewAction `json:"items,omitempty"`
	// Open makes it a link to one of the plugin's views with an input, instead of asking the plugin to do it
	Open *ViewLink `json:"open,omitempty"`
}

// OwnerSettings are the values of a site's filters kept for one owner of its works (overriding the common ones).
// A value is kept as a share of the common value when it was set (Scales), so it follows the common value: 100
// set while the common value was 1000 is 0.1, and becomes 1000 once the common value is 10000. A value set while
// the common value was 0 has nothing to be a share of, and is kept as it is (Values)
type OwnerSettings struct {
	Site  SiteID `json:"site"`
	Owner string `json:"owner"`
	// Values are the values kept as they are (filter id -> value)
	Values map[string]string `json:"values"`
	// Scales are the values kept as a share of the common value (filter id -> share)
	Scales    map[string]float64 `json:"scales,omitempty"`
	UpdatedAt int64              `json:"updatedAt"`
}

// Empty reports whether nothing is kept
func (o *OwnerSettings) Empty() bool { return len(o.Values) == 0 && len(o.Scales) == 0 }

// Set keeps a value of a filter, given its common value at the time: as a share of it when it is a number above 0
// and the value a number, else as it is ("" removes the value)
func (o *OwnerSettings) Set(id, value, common string) {
	delete(o.Values, id)
	delete(o.Scales, id)
	if value == "" {
		return
	}
	v, err1 := strconv.Atoi(value)
	c, err2 := strconv.Atoi(common)
	if err1 == nil && err2 == nil && c > 0 {
		if o.Scales == nil {
			o.Scales = map[string]float64{}
		}
		o.Scales[id] = float64(v) / float64(c)
		return
	}
	if o.Values == nil {
		o.Values = map[string]string{}
	}
	o.Values[id] = value
}

// Resolve is what the owner's values are with the common values (filter id -> value): the ones kept as they are,
// and the shares of the common ones worked out (rounded)
func (o *OwnerSettings) Resolve(common map[string]string) map[string]string {
	out := map[string]string{}
	for id, v := range o.Values {
		out[id] = v
	}
	for id, share := range o.Scales {
		c, _ := strconv.Atoi(common[id])
		out[id] = strconv.Itoa(int(math.Round(share * float64(c))))
	}
	return out
}

// StatusLine is a line of a site's state shown on its tab (such as the API calls left). The lines are shown as a
// table, each part in a column of its own so the numbers line up
type StatusLine struct {
	Label Text   `json:"label"`
	Value string `json:"value"`
	// Max is what Value is out of ("" for none), shown after it as "/ Max"
	Max string `json:"max,omitempty"`
	// Note is a small text at the end (such as the time until it resets)
	Note string `json:"note,omitempty"`
	// Warn shows the line as a warning
	Warn bool `json:"warn,omitempty"`
}

// StatSpec is a number the site's works have (likes, views...)
type StatSpec struct {
	ID    string `json:"id"`
	Label Text   `json:"label"`
	// Icon is the name of one of the app's icons shown before the number ("heart", "repeat"...; the label if none)
	Icon string `json:"icon,omitempty"`
}

// Namespace is a kind of the site's tags
type Namespace struct {
	ID    string `json:"id"`
	Label Text   `json:"label"`
	// Suffix is added after its tags' names ("♀")
	Suffix string `json:"suffix,omitempty"`
	// Color is its tags' color (CSS)
	Color string `json:"color,omitempty"`
	// Translated: its tags have names in the plugin's tagNamesJa
	Translated bool `json:"translated,omitempty"`
}

// FilterSpec is one filter: a choice of options
type FilterSpec struct {
	ID      string         `json:"id"`
	Label   Text           `json:"label"`
	Options []FilterOption `json:"options"`
	// Default is the value until the user chooses another (the user's choice is kept as the plugin's setting)
	Default string `json:"default"`
	// In are the screens it is on: "browse" and / or "favorites" (browse only if empty), or "settings" for a setting
	// of the plugin that is not a filter (the plugin reads it with pluginsdk.Setting)
	In []string `json:"in,omitempty"`
	// Multi lets several options be chosen (the value is them joined with ","; none chosen means all)
	Multi bool `json:"multi,omitempty"`
	// OnSearch is the value used while there is a search query (the setting comes back when it is cleared)
	OnSearch string `json:"onSearch,omitempty"`
	// Stat makes it a minimum of one of the works' stats (BrowseSpec.Stats): its values are numbers ("" or "0" for
	// none) and the app hides the works below the chosen one
	Stat string `json:"stat,omitempty"`
	// Kind of a setting ("in": settings): "" a choice of Options, "text" a line of text, "secret" a line of text
	// shown hidden (such as a login cookie)
	Kind string `json:"kind,omitempty"`
	// Hint is shown under a setting (how to fill it in)
	Hint Text `json:"hint,omitempty"`
}

type FilterOption struct {
	Value string `json:"value"`
	Label Text   `json:"label"`
	// Color is the option's color where works show it (their type, for the "type" filter)
	Color string `json:"color,omitempty"`
	// Spread: works of this type are manga, opened in spreads when the viewer setting asks for it
	Spread bool `json:"spread,omitempty"`
}

// ViewLink opens one of a plugin's own screens (ViewSpec) with an input
type ViewLink struct {
	View  string `json:"view"`
	Query string `json:"query"`
}
