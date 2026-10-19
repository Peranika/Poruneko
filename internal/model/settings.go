package model

// The settings: the app's and the viewer's

import (
	"encoding/json"
)

type ViewerSettings struct {
	Mode        string `json:"mode"`      // single | spread | scroll
	Direction   string `json:"direction"` // rtl | ltr
	CoverSingle bool   `json:"coverSingle"`
	Fit         string `json:"fit"` // contain | width | height | original
	// Predecode is how many pages ahead to decode in advance (0 disables it)
	Predecode int `json:"predecode"`
	// AutoFullscreen goes full screen automatically when a work is opened
	AutoFullscreen bool `json:"autoFullscreen"`
	// SpreadForManga opens manga and doujinshi in spreads when the work has no mode of its own
	SpreadForManga bool `json:"spreadForManga"`
	// SlideSeconds is the slideshow interval in seconds
	SlideSeconds int `json:"slideSeconds"`
	// SlideNextWork makes the slideshow go on to the next work after the last page
	SlideNextWork bool `json:"slideNextWork"`
	// SlideAuto lengthens or shortens the interval by how much there is on the shown pages (SlideSeconds is for a typical view)
	SlideAuto bool `json:"slideAuto"`
	// SlideClock is the corner where the time left until the next page is shown while the toolbar is hidden
	// ("" off | tl | tr | bl | br)
	SlideClock string `json:"slideClock"`
	// SlideEdge is the edge of the viewer along which a bar shows the time left ("" off | top | bottom | left | right)
	SlideEdge string `json:"slideEdge"`
	// SlideEdgeReverse fills the progress bar from the other end (right to left, bottom to top)
	SlideEdgeReverse bool `json:"slideEdgeReverse"`
	// SlideEdgeShrink starts the progress bar full and shrinks it (what is left is the time left)
	SlideEdgeShrink bool `json:"slideEdgeShrink"`
	// VideoClock is the corner where the time left of the video shown is shown while the toolbar is hidden, out of
	// the slideshow (off | tl | tr | bl | br; "" is the default, bl)
	VideoClock string `json:"videoClock"`
	// VideoClockFormat is how that time is written ("" seconds | mmss: minutes and seconds)
	VideoClockFormat string `json:"videoClockFormat"`
	// VideoEdge, VideoEdgeReverse and VideoEdgeShrink are a bar along an edge showing how far the video shown has
	// played, as the slideshow's (SlideEdge...)
	VideoEdge        string `json:"videoEdge"`
	VideoEdgeReverse bool   `json:"videoEdgeReverse"`
	VideoEdgeShrink  bool   `json:"videoEdgeShrink"`
	// VideoSeekForward / VideoSeekBack are how many seconds a video goes on or back by its keys (0: 10)
	VideoSeekForward int `json:"videoSeekForward"`
	VideoSeekBack    int `json:"videoSeekBack"`
	// VideoPageKeys: while a video is shown the keys that turn pages go on and back in it (Space plays / pauses);
	// at its end or start they turn the page
	VideoPageKeys bool `json:"videoPageKeys"`
	// VideoRate is how fast videos play (0: 1)
	VideoRate float64 `json:"videoRate"`
	// SlideTimeLeft is the older on / off setting for the clock (bottom left); read once and moved to SlideClock
	SlideTimeLeft bool `json:"slideTimeLeft,omitempty"`
	// BarLocked keeps the bottom toolbar shown, with the pages above it (otherwise it hides over the pages)
	BarLocked bool `json:"barLocked"`
	// Moire is how strongly pages shown smaller than their size are smoothed against moire ("" off | weak | strong)
	Moire string `json:"moire"`
	// Sharpen is how strongly the pages' edges are sharpened at the size they are shown ("" off | weak | strong)
	Sharpen string `json:"sharpen"`
}

type Settings struct {
	LibraryDir string `json:"libraryDir"`
	// Feed is how often each site's Favorites feed is checked (site -> settings; none: the standard pace)
	Feed map[string]FeedSiteSettings `json:"feed,omitempty"`
	// BackupAuto is when backups are made by themselves: "" never (only when the user asks), "start" at each start,
	// "days" every BackupDays days
	BackupAuto string `json:"backupAuto,omitempty"`
	BackupDays int    `json:"backupDays,omitempty"`
	// BackupKeep is how many backups made by themselves are kept (the oldest go)
	BackupKeep int `json:"backupKeep,omitempty"`
	// BackupSecrets: backups hold the plugins' secret settings too (such as login cookies)
	BackupSecrets bool `json:"backupSecrets,omitempty"`
	// SeriesDismissed are the series works were said not to go on ("<series id>|<work key>"), not suggested again
	SeriesDismissed []string `json:"seriesDismissed,omitempty"`
	// SavedConds are the conditions the user saved on each tab of bookmarks (space -> conditions, as the screens
	// write them: the backend only keeps them)
	SavedConds map[string][]SavedCond `json:"savedConds,omitempty"`
	// FeedInfoMB is how much of the feed's work info is kept (MB; 0: the default, 50): past it the info of works
	// shown longest ago goes (it is read again when they are shown)
	FeedInfoMB int `json:"feedInfoMB,omitempty"`
	// NGCreators are the creators whose works the lists of a site leave out (site id -> names)
	NGCreators map[string][]NGCreator `json:"ngCreators,omitempty"`
	// PluginSettings are the site plugins' settings: plugin id -> filter id -> the value used by default
	PluginSettings map[string]map[string]string `json:"pluginSettings"`
	// SiteDirs are the save locations chosen for site plugins (site id -> folder). A site without one saves in
	// LibraryDir/<site id>
	SiteDirs                map[string]string `json:"siteDirs"`
	AutoDownload            bool              `json:"autoDownload"`
	DeleteFilesOnUnbookmark bool              `json:"deleteFilesOnUnbookmark"`
	DownloadConcurrency     int               `json:"downloadConcurrency"`
	// TempFiles is how pages saved while viewing (.parts) are handled (startup | viewerClose | pack)
	TempFiles string `json:"tempFiles"`
	// FontScale is the UI text size (%; 100 is normal)
	FontScale int `json:"fontScale"`
	// Theme is the color theme ("" dark | light | system: follows the OS)
	Theme string `json:"theme"`
	// Accent is the accent color as #rrggbb ("" for the default pink)
	Accent string `json:"accent"`
	// UpdateCheck is whether to check for a newer version at startup ("" to check | off)
	UpdateCheck string `json:"updateCheck"`
	// UILanguage is the UI language ("" follows the OS | ja | en)
	UILanguage string `json:"uiLanguage"`
	// RangeThumb is the thumbnail of page range bookmarks (page: first page in the range | source: the source gallery's cover)
	RangeThumb  string         `json:"rangeThumb"`
	Viewer      ViewerSettings `json:"viewer"`
	MetaSources []MetaSource   `json:"metaSources"`
	// FallbackSources are the fallbacks used when the title search does not find the creator
	// (pawchive: search posts by title | duckduckgo: match by name)
	FallbackSources []MetaSource `json:"fallbackSources"`
	// SourcesRev is the version of the default sources (so newly added fallbacks are added once to older settings)
	SourcesRev int `json:"sourcesRev"`
	// Keybindings are the key bindings per action ID (unset actions use the frontend defaults)
	Keybindings map[string][]string `json:"keybindings"`
	// Gestures are the actions of the touch gestures ("viewer.swipe2Up" -> action ID, "" for none; unset ones use
	// the frontend defaults)
	Gestures map[string]string `json:"gestures"`
	// InfiniteScroll loads the next page automatically when scrolling a list
	InfiniteScroll bool `json:"infiniteScroll"`
	// SiteOrder is the order of the sites' tabs in the sidebar as the user arranged them (site ids; sites not in it
	// follow in their own order)
	SiteOrder []string `json:"siteOrder"`
	// SiteScreenOrder is the order of each site's screens under its tab (site id -> screen ids: "browse",
	// "bookmarks", "favorites", "view.<id>")
	SiteScreenOrder map[string][]string `json:"siteScreenOrder"`
	// SiteScreens is how the screens of the site being used are laid out under its tab in the sidebar ("" icons with
	// their names, one a row | grid: icons only, two a row)
	SiteScreens string `json:"siteScreens"`
	// SiteScreensOpen shows the screens of every site under its tab, not only of the site in use
	SiteScreensOpen bool `json:"siteScreensOpen"`
	// SiteLoadMore is when a site's list loads its next page while scrolling (site id -> LoadMore*); a site without
	// one uses its plugin's choice, or LoadMoreNear
	SiteLoadMore map[string]string `json:"siteLoadMore"`
	// RememberWindow restores the window position, size and maximized state from the last exit at the next start
	RememberWindow bool `json:"rememberWindow"`
	// RememberScreen opens the screen shown at the last exit at the next start (the tab, its list or the open work)
	RememberScreen bool `json:"rememberScreen"`
	// MouseGestures enables "hold right + left click to go back / hold left + right click to go forward"
	MouseGestures bool `json:"mouseGestures"`
	// Gamepad takes the buttons of a gamepad (bound in Keybindings; off: a gamepad is not read at all)
	Gamepad bool `json:"gamepad"`
	// GamepadID is the gamepad read (its id as the browser tells it); empty: any, the standard ones first
	GamepadID string `json:"gamepadId"`
	// LibraryIgnored are the archives (relative to the library folder) the user removed from the library;
	// scans skip them
	LibraryIgnored []string `json:"libraryIgnored"`
	// LocalDirs are the folders of the user's own archives, each a tab. Their works are keyed
	// "file:@<id>/<path relative to the folder>"
	LocalDirs []LocalDir `json:"localDirs"`
	// FolderSeriesOff are the subfolders whose automatic series the user deleted; they are not made into series again
	FolderSeriesOff []string `json:"folderSeriesOff"`
	// FileNameFormat is the zip file name format ({title} {artist} {group} etc.; / makes folders)
	FileNameFormat string `json:"fileNameFormat"`
	// SiteFileNameFormats are the formats chosen for sites (site id -> format). A site without one uses its
	// plugin's format, or FileNameFormat
	SiteFileNameFormats map[string]string `json:"siteFileNameFormats"`
}

// WindowState is the window position and size at exit (if maximized, the restored position and size)
// NGCreator is a creator whose works are not listed: a work's artist or group name (as the site gives it)
type NGCreator struct {
	NS   string `json:"ns"` // artist | group
	Name string `json:"name"`
}

type WindowState struct {
	X         int  `json:"x"`
	Y         int  `json:"y"`
	Width     int  `json:"width"`
	Height    int  `json:"height"`
	Maximized bool `json:"maximized"`
}

// SavedCond is a named condition shown among the groups of a tab of bookmarks (Cond as the screens write it)
type SavedCond struct {
	ID   string          `json:"id"`
	Name string          `json:"name"`
	Cond json.RawMessage `json:"cond"`
}

// FeedSiteSettings is how often a site's feed is checked
type FeedSiteSettings struct {
	// Off: no checks of their own; only while Favorites is open (and its refresh)
	Off bool `json:"off,omitempty"`
	// Pace: by how recent each creator's works are, "" standard | "low" (half as often) | "high" (twice as often);
	// or every creator at a fixed interval, "every:<duration>" (such as "every:24h" for every day)
	Pace string `json:"pace,omitempty"`
}
