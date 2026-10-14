package store

import "testing"

func TestMarksAreKeptInPageOrderAndGoWithTheLast(t *testing.T) {
	t.Setenv("PORUNEKO_DATA_DIR", t.TempDir())
	s := Open()
	s.SetMark("x:1", 7, "")
	s.SetMark("x:1", 2, "start")
	m := s.SetMark("x:1", 7, "the good part")
	if len(m.Marks) != 2 || m.Marks[0].Page != 2 || m.Marks[1].Note != "the good part" {
		t.Fatalf("marks: %+v", m.Marks)
	}
	s.Flush()
	if got := Open().AllMarks()["x:1"]; len(got.Marks) != 2 || got.Marks[0].Note != "start" {
		t.Fatalf("after reopening: %+v", got)
	}
	s.RemoveMark("x:1", 2)
	s.RemoveMark("x:1", 7)
	s.Flush()
	if _, ok := Open().AllMarks()["x:1"]; ok {
		t.Fatal("a work with no marks left keeps a row")
	}
}
