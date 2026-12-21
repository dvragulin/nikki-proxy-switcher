// Package storage publishes private files without replacing existing paths.
package storage

import (
	"fmt"
	"os"
	"path/filepath"
)

func Create(path string, data []byte) error {
	return publish(path, data, false)
}

// Replace is reserved for application-owned caches and state.
func Replace(path string, data []byte) error { return publish(path, data, true) }

func publish(path string, data []byte, replace bool) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("create directory: %w", err)
	}
	f, err := os.CreateTemp(dir, ".nikki-*")
	if err != nil {
		return fmt.Errorf("create temporary file: %w", err)
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return fmt.Errorf("write temporary file: %w", err)
	}
	if closeErr != nil {
		return fmt.Errorf("close temporary file: %w", closeErr)
	}
	if replace {
		return os.Rename(f.Name(), path)
	}
	// Rename would overwrite a concurrent writer. Link fails atomically on EEXIST.
	if err = os.Link(f.Name(), path); err != nil {
		return fmt.Errorf("publish file: %w", err)
	}
	return nil
}
