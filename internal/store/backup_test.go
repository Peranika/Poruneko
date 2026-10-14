package store

import (
	"testing"

	"poruneko/internal/model"
)

func TestBackupsReplaceOrAddToWhatIsHere(t *testing.T) {
	t.Setenv("PORUNEKO_DATA_DIR", t.TempDir())
	st := Open()
	st.Put(model.Bookmark{Key: "x:1", AddedAt: 1, Summary: model.GallerySummary{Key: "x:1", Title: "one"}})
	st.SetReadPage("x:1", 3, 10, false)
	st.SetMark("x:1", 2, "here")
	sn := st.Snapshot()
	if len(sn.Bookmarks) != 1 || sn.Reads["x:1"].Page != 3 || len(sn.Marks["x:1"].Marks) != 1 {
		t.Fatalf("snapshot: %+v", sn)
	}

	// another machine: a work of its own, and the library elsewhere
	t.Setenv("PORUNEKO_DATA_DIR", t.TempDir())
	other := Open()
	other.Put(model.Bookmark{Key: "x:2", AddedAt: 2})
	set := other.Settings()
	set.LibraryDir = "D:/elsewhere"
	other.SetSettings(set)

	other.Restore(sn, false)
	if len(other.Bookmarks()) != 2 || other.AllMarks()["x:1"].Marks[0].Note != "here" {
		t.Fatalf("merged: %d works, marks %+v", len(other.Bookmarks()), other.AllMarks())
	}
	other.Restore(sn, true)
	if bs := other.Bookmarks(); len(bs) != 1 || bs[0].Key != "x:1" {
		t.Fatalf("replaced: %+v", bs)
	}
	if other.Settings().LibraryDir != "D:/elsewhere" {
		t.Errorf("the library folder of this machine went: %q", other.Settings().LibraryDir)
	}
	other.Flush()
	if bs := Open().Bookmarks(); len(bs) != 1 || bs[0].Key != "x:1" {
		t.Fatalf("after reopening: %+v", bs)
	}
}
