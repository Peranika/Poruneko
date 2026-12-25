package plugin

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"github.com/tetratelabs/wazero"
)

// The runtime (wazero) keeps the compiled form of each plugin in a folder, about 23 MB a file, and never removes any:
// every version of a plugin ever loaded leaves one. CleanCache removes those of plugins that are not there any more

// compiledCodes are the codes compiled since the app started (their module ids)
var (
	compiledMu    sync.Mutex
	compiledCodes = map[[32]byte]bool{}
)

// noteCompiled remembers a code as being in use
func noteCompiled(code []byte) {
	compiledMu.Lock()
	compiledCodes[moduleID(code)] = true
	compiledMu.Unlock()
}

// moduleID is wazero's id of a module (wasm.Module.AssignModuleID, for one without listeners or termination checks)
func moduleID(code []byte) [32]byte {
	h := sha256.New()
	h.Write(code)
	h.Write([]byte{0})
	return [32]byte(h.Sum(nil))
}

// cpuFlags is more than the combinations of CPU features wazero tells apart (3 flags in v1.12)
const cpuFlags = 256

// cacheNames are the names a module's file can have in wazero's cache (wazevo's fileCacheKey): one for each
// combination of CPU features, as which of them wazero found is not told
func cacheNames(id [32]byte) []string {
	out := make([]string, cpuFlags)
	for i := range out {
		h := sha256.New()
		h.Write(id[:])
		h.Write([]byte("WAZEVO"))
		h.Write(binary.LittleEndian.AppendUint64(nil, uint64(i)))
		out[i] = hex.EncodeToString(h.Sum(nil))
	}
	return out
}

// cacheFile matches the files of the cache: compiled modules, and temporary ones left when the app ended while
// writing one
var cacheFile = regexp.MustCompile(`^[0-9a-f]{64}(\.[0-9]+\.tmp)?$`)

// CleanCache removes the files in cacheDir of plugins not loaded since the app started, and those of other versions of
// wazero. To be called once all plugins are loaded
func CleanCache(cacheDir string) {
	compiledMu.Lock()
	ids := make([][32]byte, 0, len(compiledCodes))
	for id := range compiledCodes {
		ids = append(ids, id)
	}
	compiledMu.Unlock()
	n, size, err := cleanCache(cacheDir, ids)
	if err != nil {
		log.Printf("[plugin] cleaning the cache: %v", err)
	}
	if n > 0 {
		log.Printf("[plugin] removed %d unused files from the cache (%d MB)", n, size>>20)
	}
}

// cleanCache removes all but the files of the modules in use. Nothing is removed unless the file of each of them is
// found: a wazero that names its files in another way must not lose them at every start
func cleanCache(cacheDir string, inUse [][32]byte) (n int, size int64, err error) {
	if len(inUse) == 0 {
		return 0, 0, nil
	}
	current, err := versionDir()
	if err != nil {
		return 0, 0, err
	}
	files, err := os.ReadDir(filepath.Join(cacheDir, current))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			err = nil
		}
		return 0, 0, err
	}
	there := map[string]bool{}
	for _, f := range files {
		there[f.Name()] = true
	}
	keep := map[string]bool{}
	for _, id := range inUse {
		found := false
		for _, name := range cacheNames(id) {
			if there[name] {
				keep[name], found = true, true
			}
		}
		if !found {
			return 0, 0, errors.New("the file of a loaded plugin was not found; nothing is removed")
		}
	}
	var errs []error
	remove := func(dir string, files []os.DirEntry) {
		for _, f := range files {
			if !f.Type().IsRegular() || !cacheFile.MatchString(f.Name()) || (dir == current && keep[f.Name()]) {
				continue
			}
			info, err := f.Info()
			if err == nil {
				err = os.Remove(filepath.Join(cacheDir, dir, f.Name()))
			}
			if err != nil {
				errs = append(errs, err)
				continue
			}
			n++
			size += info.Size()
		}
	}
	remove(current, files)
	dirs, err := os.ReadDir(cacheDir)
	if err != nil {
		errs = append(errs, err)
	}
	for _, d := range dirs {
		if !d.IsDir() || d.Name() == current || !strings.HasPrefix(d.Name(), "wazero-") {
			continue
		}
		files, err := os.ReadDir(filepath.Join(cacheDir, d.Name()))
		if err != nil {
			errs = append(errs, err)
			continue
		}
		remove(d.Name(), files)
		os.Remove(filepath.Join(cacheDir, d.Name())) // (only if it is empty now)
	}
	return n, size, errors.Join(errs...)
}

// versionDir is the name of the folder this version of wazero keeps its files in: the one it makes in an empty folder
func versionDir() (string, error) {
	tmp, err := os.MkdirTemp("", "poruneko-cache")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	c, err := wazero.NewCompilationCacheWithDir(tmp)
	if err != nil {
		return "", err
	}
	defer c.Close(context.Background())
	dirs, err := os.ReadDir(tmp)
	if err != nil {
		return "", err
	}
	if len(dirs) != 1 {
		return "", errors.New("the cache's folder is not known")
	}
	return dirs[0].Name(), nil
}
