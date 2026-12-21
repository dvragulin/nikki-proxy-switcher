package storage

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestAtomicCreate(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "private")
	path := filepath.Join(dir, "profile")
	done := make(chan error, 12)
	for i := range cap(done) {
		go func() { done <- Create(path, bytes.Repeat([]byte{byte(i)}, 8192)) }()
	}
	wins := 0
	for range cap(done) {
		if err := <-done; err == nil {
			wins++
		} else if !errors.Is(err, os.ErrExist) {
			t.Fatal(err)
		}
	}
	data, e := os.ReadFile(path)
	if e != nil || wins != 1 || len(data) != 8192 || !bytes.Equal(data, bytes.Repeat(data[:1], 8192)) {
		t.Fatal("partial/concurrent write", e)
	}
	for p, mode := range map[string]os.FileMode{dir: 0700, path: 0600} {
		info, e := os.Stat(p)
		if e != nil || info.Mode().Perm() != mode {
			t.Fatal(p, e)
		}
	}
	files, _ := os.ReadDir(dir)
	if len(files) != 1 {
		t.Fatal("temporary file left behind")
	}
	if e := os.Symlink(path, path+".link"); e != nil {
		t.Fatal(e)
	}
	if !errors.Is(Create(path+".link", nil), os.ErrExist) {
		t.Fatal("symlink replaced")
	}
}
