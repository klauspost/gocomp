package db

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// A conflicted index is resolved by rebuilding it from the run files, so the
// rebuild must reproduce exactly what the merges wrote. The corpus and the
// -new-run id both contain '-', which a file name cannot be split back on.
func TestReindexRebuildsConflictedIndex(t *testing.T) {
	dir := t.TempDir()
	if _, err := Merge(dir, runFixture("v1.0.0", 1000, 1), false); err != nil {
		t.Fatal(err)
	}
	other := runFixture("v1.0.0", 1000, 1)
	other.Corpus, other.Env.CPU.Brand = "big-tar", "Other CPU"
	if _, err := Merge(dir, other, true); err != nil {
		t.Fatal(err)
	}
	want, err := LoadIndex(dir)
	if err != nil {
		t.Fatal(err)
	}

	p := filepath.Join(dir, IndexFile)
	if err := os.WriteFile(p, []byte("<<<<<<< HEAD\n{}\n=======\n{}\n>>>>>>> theirs\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	n, err := Reindex(dir)
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Errorf("indexed %d runs, want 2", n)
	}
	got, err := LoadIndex(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Runs, want.Runs) {
		t.Errorf("runs differ:\n got %+v\nwant %+v", got.Runs, want.Runs)
	}
	if !reflect.DeepEqual(got.Machines, want.Machines) {
		t.Errorf("machines differ:\n got %+v\nwant %+v", got.Machines, want.Machines)
	}
	if !reflect.DeepEqual(got.Codecs, want.Codecs) || !reflect.DeepEqual(got.Corpora, want.Corpora) {
		t.Error("dictionaries differ from a fresh merge")
	}
}
