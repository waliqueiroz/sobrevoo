// Package fileremover implements the domain.FileRemover port using
// os.Remove.
package fileremover

import (
	"errors"
	"io/fs"
	"os"
)

// OS implements domain.FileRemover using os.Remove.
type OS struct{}

// NewOS creates an OS file remover.
func NewOS() OS {
	return OS{}
}

// Remove deletes the file at path; a file already gone is not an error.
func (OS) Remove(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
