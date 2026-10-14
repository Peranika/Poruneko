package main

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"poruneko/internal/apperr"
	"poruneko/internal/model"
	"poruneko/internal/store"
)

// Backups: everything the user made in one file (a zip holding snapshot.json), made when the user asks or by
// themselves (at each start, or every n days) into the backups folder, and put back from such a file

const (
	backupExt      = ".poruneko-backup"
	backupEntry    = "snapshot.json"
	backupPrefix   = "poruneko-"
	backupTimeForm = "20060102-150405"
)

func backupDir() string { return filepath.Join(store.DataDir(), "backups") }

// BackupInfo is a backup in the backups folder
type BackupInfo struct {
	Path string `json:"path"`
	Name string `json:"name"`
	At   int64  `json:"at"`
	Size int64  `json:"size"`
}

// Backups are the backups in the backups folder, newest first
func (a *App) Backups() []BackupInfo {
	out := []BackupInfo{}
	entries, err := os.ReadDir(backupDir())
	if err != nil {
		return out
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), backupExt) {
			continue
		}
		fi, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, BackupInfo{Path: filepath.Join(backupDir(), e.Name()), Name: e.Name(), At: fi.ModTime().UnixMilli(), Size: fi.Size()})
	}
	slices.SortFunc(out, func(x, y BackupInfo) int { return strings.Compare(y.Name, x.Name) })
	return out
}

// BackupNow makes a backup in the backups folder now
func (a *App) BackupNow() (BackupInfo, error) {
	info, err := a.writeBackup()
	if err != nil {
		return info, apperr.Wrap(err, "backup.failed", "the backup could not be made")
	}
	return info, nil
}

// OpenBackupFolder shows the backups folder in the file manager
func (a *App) OpenBackupFolder() error {
	if err := os.MkdirAll(backupDir(), 0o755); err != nil {
		return err
	}
	return a.sh.reveal(backupDir(), false)
}

// ChooseBackup asks for a backup file to put back ("" when the user cancelled)
func (a *App) ChooseBackup(title string) (string, error) {
	return a.sh.chooseFile(title, strings.TrimPrefix(backupExt, "."))
}

// RestoreBackup puts a backup back: replace takes the place of what is here, else what is missing is added. The
// screens read everything again afterwards
func (a *App) RestoreBackup(path string, replace bool) error {
	sn, err := readBackup(path)
	if err != nil {
		return apperr.Wrap(err, "backup.unreadable", "the file is not a backup that can be read")
	}
	// what this machine has of the plugins' secret settings stays where the backup holds none
	keepSecrets(&sn.Settings, a.st.Settings())
	a.st.Restore(sn, replace)
	a.st.Flush()
	log.Printf("[backup] put back %s (%s, %d works)", filepath.Base(path), map[bool]string{true: "replaced", false: "added"}[replace], len(sn.Bookmarks))
	a.notifyBookmarks()
	a.sh.emit("series:changed", nil)
	return nil
}

// writeBackup writes a backup into the backups folder and keeps as many as the settings say
func (a *App) writeBackup() (BackupInfo, error) {
	if err := os.MkdirAll(backupDir(), 0o755); err != nil {
		return BackupInfo{}, err
	}
	sn := a.st.Snapshot()
	set := a.st.Settings()
	if !set.BackupSecrets {
		dropSecrets(&sn.Settings)
	}
	name := backupPrefix + time.Now().Format(backupTimeForm) + backupExt
	path := filepath.Join(backupDir(), name)
	tmp := path + ".tmp"
	if err := writeBackupFile(tmp, sn); err != nil {
		os.Remove(tmp)
		return BackupInfo{}, err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return BackupInfo{}, err
	}
	a.trimBackups(set.BackupKeep)
	fi, _ := os.Stat(path)
	info := BackupInfo{Path: path, Name: name, At: time.Now().UnixMilli()}
	if fi != nil {
		info.Size = fi.Size()
	}
	log.Printf("[backup] made %s (%d works)", name, len(sn.Bookmarks))
	return info, nil
}

func writeBackupFile(path string, sn store.Snapshot) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(f)
	w, err := zw.Create(backupEntry)
	if err == nil {
		err = json.NewEncoder(w).Encode(sn)
	}
	if cerr := zw.Close(); err == nil {
		err = cerr
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

func readBackup(path string) (store.Snapshot, error) {
	var sn store.Snapshot
	zr, err := zip.OpenReader(path)
	if err != nil {
		return sn, err
	}
	defer zr.Close()
	for _, f := range zr.File {
		if f.Name != backupEntry {
			continue
		}
		r, err := f.Open()
		if err != nil {
			return sn, err
		}
		defer r.Close()
		if err := json.NewDecoder(io.LimitReader(r, 1<<30)).Decode(&sn); err != nil {
			return sn, err
		}
		if sn.Version < 1 || sn.Version > store.SnapshotVersion {
			return sn, fmt.Errorf("backup version %d", sn.Version)
		}
		return sn, nil
	}
	return sn, fmt.Errorf("no %s in it", backupEntry)
}

// trimBackups keeps the newest keep backups made in the backups folder
func (a *App) trimBackups(keep int) {
	list := a.Backups()
	for _, b := range list[min(max(keep, 1), len(list)):] {
		if err := os.Remove(b.Path); err != nil {
			log.Printf("[backup] %v", err)
		}
	}
}

// secretSettings are the plugins' settings that are secret (site -> setting ids), such as login cookies
func secretSettings() map[string][]string {
	out := map[string][]string{}
	for _, p := range loaded {
		if p.Info.Browse == nil {
			continue
		}
		for _, f := range p.Info.Browse.Filters {
			if f.Kind == "secret" {
				out[string(p.Info.ID)] = append(out[string(p.Info.ID)], f.ID)
			}
		}
	}
	return out
}

// dropSecrets takes the plugins' secret settings out of settings
func dropSecrets(s *model.Settings) {
	all := map[string]map[string]string{}
	for site, vals := range s.PluginSettings {
		all[site] = map[string]string{}
		for k, v := range vals {
			if !slices.Contains(secretSettings()[site], k) {
				all[site][k] = v
			}
		}
	}
	s.PluginSettings = all
}

// keepSecrets puts this machine's secret settings into settings put back without them
func keepSecrets(s *model.Settings, cur model.Settings) {
	if s.PluginSettings == nil {
		s.PluginSettings = map[string]map[string]string{}
	}
	for site, ids := range secretSettings() {
		for _, id := range ids {
			v := cur.PluginSettings[site][id]
			if v == "" || s.PluginSettings[site][id] != "" {
				continue
			}
			if s.PluginSettings[site] == nil {
				s.PluginSettings[site] = map[string]string{}
			}
			s.PluginSettings[site][id] = v
		}
	}
}

// autoBackup makes the backups the settings ask for: one at start, or one whenever the newest is days old (checked
// every hour while the app runs)
func (a *App) autoBackup() {
	due := func(first bool) bool {
		set := a.st.Settings()
		switch set.BackupAuto {
		case "start":
			return first
		case "days":
			list := a.Backups()
			return len(list) == 0 || time.Since(time.UnixMilli(list[0].At)) >= time.Duration(set.BackupDays)*24*time.Hour
		}
		return false
	}
	for first := true; ; first = false {
		if due(first) {
			if _, err := a.writeBackup(); err != nil {
				log.Printf("[backup] %v", err)
			}
		}
		select {
		case <-a.ctx.Done():
			return
		case <-time.After(time.Hour):
		}
	}
}
