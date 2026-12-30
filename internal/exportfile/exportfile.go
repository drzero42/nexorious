// Package exportfile holds the files of Export jobs: the directory under
// STORAGE_PATH they are written to, and opening and removing the file a Job
// names.
//
// The column jobs.file_path names an export's file. The export worker writes
// it, but a restore loads rows as the Backup has them, so the column is not
// trusted: a file is opened or removed only through Open and Remove, which
// touch nothing but a file directly in the exports directory. A Backup holds
// no export files, so a restore clears the column (internal/joblifecycle).
package exportfile

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// DirName is the directory under STORAGE_PATH the export files are in.
const DirName = "exports"

// Dir is the directory the export files are in.
func Dir(storagePath string) string { return filepath.Join(storagePath, DirName) }

// Open opens the export file a Job names as path. A path that is not a regular
// file directly in the exports directory finds no file, and the error is
// [fs.ErrNotExist].
func Open(storagePath, path string) (*os.File, error) {
	name, err := nameIn(storagePath, path)
	if err != nil {
		return nil, err
	}
	f, err := os.OpenInRoot(Dir(storagePath), name)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err == nil && !info.Mode().IsRegular() {
		err = notAnExport(path)
	}
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	return f, nil
}

// Remove removes the export file a Job names as path. A path that is not
// directly in the exports directory is left alone, and the error is
// [fs.ErrNotExist], as it is for a file already gone.
func Remove(storagePath, path string) error {
	name, err := nameIn(storagePath, path)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(Dir(storagePath))
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	return root.Remove(name)
}

// nameIn is the name of path within the exports directory, or the error of a
// path that is not directly in it.
func nameIn(storagePath, path string) (string, error) {
	dir, err := filepath.Abs(Dir(storagePath))
	if err != nil {
		return "", err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if path == "" || filepath.Dir(abs) != dir {
		return "", notAnExport(path)
	}
	return filepath.Base(abs), nil
}

func notAnExport(path string) error {
	return fmt.Errorf("%q is not a file in the exports directory: %w", path, fs.ErrNotExist)
}
