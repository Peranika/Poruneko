package feed

import (
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"poruneko/internal/model"

	_ "modernc.org/sqlite"
)

// The feed's database (feed.db, apart from the bookmarks: it can be deleted and is made again). Creators followed
// on each site, their works (the info of each only once it was needed) and each site's state

const schema = `
CREATE TABLE IF NOT EXISTS creators (
	site      TEXT NOT NULL,
	tag       TEXT NOT NULL,            -- "artist:x" / "group:y"
	cursor    TEXT NOT NULL DEFAULT '', -- what the plugin gave to ask on from
	imported  INTEGER NOT NULL DEFAULT 0, -- its works were taken in once
	added_at  INTEGER NOT NULL,
	checked_at INTEGER NOT NULL DEFAULT 0,
	next_at   INTEGER NOT NULL DEFAULT 0, -- when it is checked next
	newest_at INTEGER NOT NULL DEFAULT 0, -- when its newest work came out (0: not known)
	new_at    INTEGER NOT NULL DEFAULT 0, -- when a check last found works of it
	fails     INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (site, tag)
);
CREATE INDEX IF NOT EXISTS creators_due ON creators(site, imported, next_at);
CREATE TABLE IF NOT EXISTS works (
	site     TEXT NOT NULL,
	id       TEXT NOT NULL,
	ord      INTEGER NOT NULL,          -- the site's order, newer larger
	found_at INTEGER NOT NULL,          -- when a check found it (0: taken in with its creator's works)
	summary  TEXT,                      -- JSON of model.GallerySummary (NULL until needed)
	used_at  INTEGER NOT NULL DEFAULT 0, -- when it was last shown (its info goes first past the limit)
	opened   INTEGER NOT NULL DEFAULT 0, -- the user opened it (a work found by a check is marked new till then)
	PRIMARY KEY (site, id)
);
CREATE INDEX IF NOT EXISTS works_ord ON works(site, ord);
CREATE TABLE IF NOT EXISTS work_creators (
	site TEXT NOT NULL,
	tag  TEXT NOT NULL,
	id   TEXT NOT NULL,
	PRIMARY KEY (site, tag, id)
);
CREATE INDEX IF NOT EXISTS work_creators_work ON work_creators(site, id);
CREATE TABLE IF NOT EXISTS sites (
	site         TEXT PRIMARY KEY,
	seen_at      INTEGER NOT NULL DEFAULT 0, -- when Favorites was last opened (works found after it are new)
	paused_until INTEGER NOT NULL DEFAULT 0, -- the site asked for fewer requests: no checks until then
	backoff      INTEGER NOT NULL DEFAULT 0, -- how long the last pause was (ms; doubled on the next)
	view         TEXT NOT NULL DEFAULT ''    -- what Favorites was last shown by (the app's; the new works counted by it)
);
`

// db is feed.db
type db struct{ *sql.DB }

func openDB(path string) (*db, error) {
	d, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)")
	if err != nil {
		return nil, err
	}
	// one connection: the writes are small and come one at a time
	d.SetMaxOpenConns(1)
	if _, err := d.Exec(schema); err != nil {
		d.Close()
		return nil, err
	}
	// a database made before works were marked new till opened
	var has int
	if err := d.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('works') WHERE name = 'opened'`).Scan(&has); err == nil && has == 0 {
		if _, err := d.Exec(`ALTER TABLE works ADD COLUMN opened INTEGER NOT NULL DEFAULT 0`); err != nil {
			d.Close()
			return nil, err
		}
	}
	// a database made before the new works were counted by what Favorites was last shown by
	if err := d.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('sites') WHERE name = 'view'`).Scan(&has); err == nil && has == 0 {
		if _, err := d.Exec(`ALTER TABLE sites ADD COLUMN view TEXT NOT NULL DEFAULT ''`); err != nil {
			d.Close()
			return nil, err
		}
	}
	return &db{d}, nil
}

func now() int64 { return time.Now().UnixMilli() }

// creator is a creator followed on a site
type creator struct {
	tag                        string
	cursor                     string
	imported                   bool
	checkedAt, newestAt, newAt int64
	fails                      int
}

// setCreators makes tags the creators followed on a site: new ones wait to be taken in, and the ones gone are
// dropped with what only they had
func (d *db) setCreators(site model.SiteID, tags []string) (changed bool, err error) {
	tx, err := d.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	list, _ := json.Marshal(tags)
	r, err := tx.Exec(`INSERT OR IGNORE INTO creators(site, tag, added_at) SELECT ?, value, ? FROM json_each(?)`, site, now(), string(list))
	if err != nil {
		return false, err
	}
	added, _ := r.RowsAffected()
	r, err = tx.Exec(`DELETE FROM creators WHERE site = ? AND tag NOT IN (SELECT value FROM json_each(?))`, site, string(list))
	if err != nil {
		return false, err
	}
	gone, _ := r.RowsAffected()
	if gone > 0 {
		if _, err := tx.Exec(`DELETE FROM work_creators WHERE site = ? AND tag NOT IN (SELECT tag FROM creators WHERE site = ?)`, site, site); err != nil {
			return false, err
		}
		if _, err := tx.Exec(`DELETE FROM works WHERE site = ? AND id NOT IN (SELECT id FROM work_creators WHERE site = ?)`, site, site); err != nil {
			return false, err
		}
	}
	return added+gone > 0, tx.Commit()
}

// nextCreator is the creator to ask about next: one whose check is due (by now), else one not taken in yet
// (imports false leaves those out). ok false when none, with when the next check is due (0: none)
func (d *db) nextCreator(site model.SiteID, by int64, imports bool) (c creator, ok bool, nextAt int64, err error) {
	row := d.QueryRow(`SELECT tag, cursor, imported, checked_at, newest_at, new_at, fails FROM creators
		WHERE site = ? AND imported = 1 AND next_at <= ? ORDER BY next_at LIMIT 1`, site, by)
	if c, err = scanCreator(row); err == nil {
		return c, true, 0, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return c, false, 0, err
	}
	if imports {
		row = d.QueryRow(`SELECT tag, cursor, imported, checked_at, newest_at, new_at, fails FROM creators
			WHERE site = ? AND imported = 0 ORDER BY added_at, tag LIMIT 1`, site)
		if c, err = scanCreator(row); err == nil {
			return c, true, 0, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return c, false, 0, err
		}
	}
	var at sql.NullInt64
	err = d.QueryRow(`SELECT MIN(next_at) FROM creators WHERE site = ? AND imported = 1`, site).Scan(&at)
	return c, false, at.Int64, err
}

// creatorCheckedBefore is a creator taken in whose last check was before t (for checking every creator)
func (d *db) creatorCheckedBefore(site model.SiteID, t int64) (creator, bool, error) {
	row := d.QueryRow(`SELECT tag, cursor, imported, checked_at, newest_at, new_at, fails FROM creators
		WHERE site = ? AND imported = 1 AND checked_at < ? ORDER BY next_at LIMIT 1`, site, t)
	c, err := scanCreator(row)
	if errors.Is(err, sql.ErrNoRows) {
		return c, false, nil
	}
	return c, err == nil, err
}

func scanCreator(row *sql.Row) (creator, error) {
	var c creator
	err := row.Scan(&c.tag, &c.cursor, &c.imported, &c.checkedAt, &c.newestAt, &c.newAt, &c.fails)
	return c, err
}

// saveChecked keeps what a check of a creator gave: its works (found now unless it was being taken in), the cursor
// and when it is checked next. found is how many works are new to the site's feed
func (d *db) saveChecked(site model.SiteID, c creator, res *model.FeedResult, interval func(creator) time.Duration) (found int, err error) {
	tx, err := d.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	t := now()
	foundAt := t
	if !c.imported {
		foundAt = 0
	}
	for _, w := range res.Works {
		var summary any
		if w.Summary != nil {
			b, _ := json.Marshal(w.Summary)
			summary = string(b)
		}
		r, err := tx.Exec(`INSERT INTO works(site, id, ord, found_at, summary, used_at) VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT(site, id) DO NOTHING`, site, w.ID, w.Order, foundAt, summary, t)
		if err != nil {
			return 0, err
		}
		if n, _ := r.RowsAffected(); n > 0 {
			if c.imported {
				found++
			}
		} else if summary != nil {
			if _, err := tx.Exec(`UPDATE works SET summary = ? WHERE site = ? AND id = ?`, summary, site, w.ID); err != nil {
				return 0, err
			}
		}
		if _, err := tx.Exec(`INSERT OR IGNORE INTO work_creators(site, tag, id) VALUES (?, ?, ?)`, site, c.tag, w.ID); err != nil {
			return 0, err
		}
	}
	c.imported = true
	c.checkedAt = t
	c.fails = 0
	if res.NewestAt > c.newestAt {
		c.newestAt = res.NewestAt
	}
	if found > 0 {
		c.newAt = t
	}
	_, err = tx.Exec(`UPDATE creators SET cursor = ?, imported = 1, checked_at = ?, next_at = ?, newest_at = ?, new_at = ?,
		fails = 0 WHERE site = ? AND tag = ?`, res.Cursor, t, t+interval(c).Milliseconds(), c.newestAt, c.newAt, site, c.tag)
	if err != nil {
		return 0, err
	}
	return found, tx.Commit()
}

// saveFailed puts a creator whose check failed off for a while (longer each time it fails again)
func (d *db) saveFailed(site model.SiteID, c creator) error {
	c.fails++
	wait := min(30*time.Minute<<min(c.fails-1, 6), 24*time.Hour)
	_, err := d.Exec(`UPDATE creators SET fails = ?, next_at = ? WHERE site = ? AND tag = ?`,
		c.fails, now()+wait.Milliseconds(), site, c.tag)
	if err == nil && !c.imported && c.fails >= 3 {
		// a creator that cannot be taken in goes to the back of the line
		_, err = d.Exec(`UPDATE creators SET added_at = ? WHERE site = ? AND tag = ?`, now(), site, c.tag)
	}
	return err
}

// reschedule sets when each creator taken in is checked next by a new pace (from its last check)
func (d *db) reschedule(site model.SiteID, interval func(creator) time.Duration) error {
	rows, err := d.Query(`SELECT tag, cursor, imported, checked_at, newest_at, new_at, fails FROM creators
		WHERE site = ? AND imported = 1 AND fails = 0`, site)
	if err != nil {
		return err
	}
	var list []creator
	for rows.Next() {
		var c creator
		if err := rows.Scan(&c.tag, &c.cursor, &c.imported, &c.checkedAt, &c.newestAt, &c.newAt, &c.fails); err != nil {
			rows.Close()
			return err
		}
		list = append(list, c)
	}
	rows.Close()
	tx, err := d.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, c := range list {
		if _, err := tx.Exec(`UPDATE creators SET next_at = ? WHERE site = ? AND tag = ?`, c.checkedAt+interval(c).Milliseconds(), site, c.tag); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ---------------------------------------------------------------- Sites

func (d *db) siteState(site model.SiteID) (seenAt, pausedUntil, backoff int64, err error) {
	err = d.QueryRow(`SELECT seen_at, paused_until, backoff FROM sites WHERE site = ?`, site).Scan(&seenAt, &pausedUntil, &backoff)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return
}

func (d *db) setSeen(site model.SiteID, at int64) error {
	_, err := d.Exec(`INSERT INTO sites(site, seen_at) VALUES (?, ?) ON CONFLICT(site) DO UPDATE SET seen_at = excluded.seen_at`, site, at)
	return err
}

// view is what Favorites of a site was last shown by ("" when not yet)
func (d *db) view(site model.SiteID) (string, error) {
	var v string
	err := d.QueryRow(`SELECT view FROM sites WHERE site = ?`, site).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return v, err
}

// setView keeps what Favorites of a site is shown by (changed: it was not the same)
func (d *db) setView(site model.SiteID, v string) (changed bool, err error) {
	r, err := d.Exec(`INSERT INTO sites(site, view) VALUES (?, ?) ON CONFLICT(site) DO UPDATE SET view = excluded.view
		WHERE view != excluded.view`, site, v)
	if err != nil {
		return false, err
	}
	n, _ := r.RowsAffected()
	return n > 0, nil
}

func (d *db) setPause(site model.SiteID, until, backoff int64) error {
	_, err := d.Exec(`INSERT INTO sites(site, paused_until, backoff) VALUES (?, ?, ?)
		ON CONFLICT(site) DO UPDATE SET paused_until = excluded.paused_until, backoff = excluded.backoff`, site, until, backoff)
	return err
}

// status counts a site's creators and the works found since Favorites was last opened (and not opened since)
func (d *db) status(site model.SiteID) (model.FeedStatus, error) {
	var s model.FeedStatus
	seenAt, pausedUntil, _, err := d.siteState(site)
	if err != nil {
		return s, err
	}
	if pausedUntil > now() {
		s.PausedUntil = pausedUntil
	}
	err = d.QueryRow(`SELECT COUNT(*), COALESCE(SUM(imported = 0), 0) FROM creators WHERE site = ?`, site).Scan(&s.Creators, &s.Importing)
	if err != nil {
		return s, err
	}
	err = d.QueryRow(`SELECT COUNT(*) FROM works WHERE site = ? AND found_at > ? AND opened = 0`, site, seenAt).Scan(&s.New)
	return s, err
}

// fresh are those of ids found by a check and not opened since
func (d *db) fresh(site model.SiteID, ids []string) (map[string]bool, error) {
	list, _ := json.Marshal(ids)
	rows, err := d.Query(`SELECT id FROM works WHERE site = ? AND found_at > 0 AND opened = 0 AND id IN (SELECT value FROM json_each(?))`,
		site, string(list))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// setOpened marks a work opened (no longer new)
func (d *db) setOpened(site model.SiteID, id string) error {
	_, err := d.Exec(`UPDATE works SET opened = 1 WHERE site = ? AND id = ? AND opened = 0`, site, id)
	return err
}

// setAllOpened marks every work of a site opened
func (d *db) setAllOpened(site model.SiteID) error {
	_, err := d.Exec(`UPDATE works SET opened = 1 WHERE site = ? AND found_at > 0 AND opened = 0`, site)
	return err
}

// newWorks are the works found since Favorites was last opened and not opened since, with their info when kept (nil when not)
func (d *db) newWorks(site model.SiteID) (map[string]*model.GallerySummary, error) {
	seenAt, _, _, err := d.siteState(site)
	if err != nil {
		return nil, err
	}
	rows, err := d.Query(`SELECT id, summary FROM works WHERE site = ? AND found_at > ? AND opened = 0`, site, seenAt)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]*model.GallerySummary{}
	for rows.Next() {
		var id string
		var s sql.NullString
		if err := rows.Scan(&id, &s); err != nil {
			return nil, err
		}
		out[id] = nil
		var g model.GallerySummary
		if s.Valid && json.Unmarshal([]byte(s.String), &g) == nil {
			out[id] = &g
		}
	}
	return out, rows.Err()
}

// ---------------------------------------------------------------- Works

// entry is a work of the feed in a list
type entry struct {
	id  string
	ord int64
}

// works are the works of any of tags, newest first
func (d *db) works(site model.SiteID, tags []string) ([]entry, error) {
	list, _ := json.Marshal(tags)
	rows, err := d.Query(`SELECT w.id, w.ord FROM works w WHERE w.site = ? AND w.id IN
		(SELECT c.id FROM work_creators c WHERE c.site = ? AND c.tag IN (SELECT value FROM json_each(?)))
		ORDER BY w.ord DESC, w.id DESC`, site, site, string(list))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []entry{}
	for rows.Next() {
		var e entry
		if err := rows.Scan(&e.id, &e.ord); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// summaries are the info kept of works (by id; those without are left out). touch marks them shown now
func (d *db) summaries(site model.SiteID, ids []string, touch bool) (map[string]*model.GallerySummary, error) {
	list, _ := json.Marshal(ids)
	rows, err := d.Query(`SELECT id, summary FROM works WHERE site = ? AND summary IS NOT NULL AND id IN (SELECT value FROM json_each(?))`,
		site, string(list))
	if err != nil {
		return nil, err
	}
	out := map[string]*model.GallerySummary{}
	for rows.Next() {
		var id, s string
		if err := rows.Scan(&id, &s); err != nil {
			rows.Close()
			return nil, err
		}
		var g model.GallerySummary
		if json.Unmarshal([]byte(s), &g) == nil {
			out[id] = &g
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if touch && len(ids) > 0 {
		_, err = d.Exec(`UPDATE works SET used_at = ? WHERE site = ? AND id IN (SELECT value FROM json_each(?))`, now(), site, string(list))
	}
	return out, err
}

// saveSummaries keeps the info read of works
func (d *db) saveSummaries(site model.SiteID, items []model.GallerySummary) error {
	tx, err := d.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	t := now()
	for i := range items {
		b, _ := json.Marshal(&items[i])
		if _, err := tx.Exec(`UPDATE works SET summary = ?, used_at = ? WHERE site = ? AND id = ?`, string(b), t, site, items[i].ID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// trimSummaries drops the info of works shown longest ago until what is kept is under limit bytes (works new since
// Favorites was last opened, and those marked new till opened, keep theirs)
func (d *db) trimSummaries(limit int64) error {
	for {
		var size int64
		if err := d.QueryRow(`SELECT COALESCE(SUM(LENGTH(summary)), 0) FROM works`).Scan(&size); err != nil {
			return err
		}
		if size <= limit {
			return nil
		}
		r, err := d.Exec(`UPDATE works SET summary = NULL WHERE rowid IN (SELECT w.rowid FROM works w
			LEFT JOIN sites s ON s.site = w.site WHERE w.summary IS NOT NULL AND w.found_at <= COALESCE(s.seen_at, 0)
			AND (w.found_at = 0 OR w.opened = 1)
			ORDER BY w.used_at LIMIT 500)`)
		if err != nil {
			return err
		}
		if n, _ := r.RowsAffected(); n == 0 {
			return nil
		}
	}
}
