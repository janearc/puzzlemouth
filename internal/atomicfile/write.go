// Package atomicfile publishes complete owner-only files by rename.
package atomicfile

import (
	"errors"
	"io"
	"os"
	"path/filepath"
)

// Write replaces path only after a temporary file in the same directory
// has been written and closed. A failed write leaves the previous file intact.
func Write(path string, content io.Reader) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".pzm-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, writeErr := io.Copy(file, content)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}
