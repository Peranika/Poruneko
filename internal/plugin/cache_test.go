package plugin

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/tetratelabs/wazero"
)

// the file wazero itself writes for a module in use is known by its name and kept; the others go. This also tells
// when a new version of wazero names its files in another way
func TestCleanCache(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	cache, err := wazero.NewCompilationCacheWithDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer cache.Close(ctx)
	rt := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfigCompiler().WithCompilationCache(cache))
	defer rt.Close(ctx)
	// modules with one empty function each, told apart by a custom section
	module := func(name byte) []byte {
		return []byte{0, 'a', 's', 'm', 1, 0, 0, 0, 1, 4, 1, 0x60, 0, 0, 3, 2, 1, 0, 10, 4, 1, 2, 0, 0x0b, 0, 3, 1, name, 0}
	}
	used, old := module('u'), module('o')
	for _, code := range [][]byte{used, old} {
		if _, err := rt.CompileModule(ctx, code); err != nil {
			t.Fatal(err)
		}
	}
	current, err := versionDir()
	if err != nil {
		t.Fatal(err)
	}
	list := func(sub string) []string {
		var out []string
		files, _ := os.ReadDir(filepath.Join(dir, sub))
		for _, f := range files {
			out = append(out, f.Name())
		}
		return out
	}
	compiled := list(current)
	if len(compiled) != 2 {
		t.Fatalf("wazero wrote %v", compiled)
	}
	i := slices.IndexFunc(compiled, func(f string) bool { return slices.Contains(cacheNames(moduleID(used)), f) })
	if i < 0 {
		t.Fatal("the file of the module in use is not known by its name")
	}
	usedFile := compiled[i]

	hash := strings.Repeat("a", 64)
	for _, f := range []string{current + "/" + hash + ".123.tmp", current + "/notes.txt", "wazero-v0-old/" + usedFile, "other/" + hash} {
		p := filepath.Join(dir, f)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// a module in use whose file is not there, or none in use: nothing is removed
	if n, _, err := cleanCache(dir, [][32]byte{moduleID(used), moduleID(module('?'))}); n != 0 || err == nil {
		t.Fatalf("removed %d, %v", n, err)
	}
	if n, _, err := cleanCache(dir, nil); n != 0 || err != nil {
		t.Fatalf("removed %d, %v", n, err)
	}

	if n, _, err := cleanCache(dir, [][32]byte{moduleID(used)}); n != 3 || err != nil {
		t.Fatalf("removed %d, %v", n, err)
	}
	if got, want := list(current), []string{usedFile, "notes.txt"}; !slices.Equal(got, want) {
		t.Errorf("left %v, want %v", got, want)
	}
	if got := list(""); !slices.Equal(got, []string{"other", current}) {
		t.Errorf("folders left: %v", got)
	}
}
