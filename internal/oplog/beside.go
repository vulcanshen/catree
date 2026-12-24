package oplog

import (
	"os"
	"path/filepath"
)

// Get reads a file kept beside the log, in the directory git ignores.
func (l *Log) Get(name string) ([]byte, error) {
	return os.ReadFile(filepath.Join(filepath.Dir(l.path), name))
}

// Put keeps a file beside the log, whole or not at all.
func (l *Log) Put(name string, data []byte) error {
	dir := filepath.Dir(l.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	// The directory ignores all it holds, itself included.
	if ignore := filepath.Join(dir, ".gitignore"); !exists(ignore) {
		if err := os.WriteFile(ignore, []byte("*\n"), 0o644); err != nil {
			return err
		}
	}
	tmp := filepath.Join(dir, name+".tmp")
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, name))
}
