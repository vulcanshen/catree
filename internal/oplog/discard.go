package oplog

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"time"
)

// A File is a file as it was before a discard threw its changes away.
// Its content is kept beside the log, in backup, under the hash of the
// content and no extension: nothing that reads the work tree takes it
// for a source file.
type File struct {
	Path string `json:"path"` // from the top of the work tree, with slashes
	// Blob is the name of the copy; "" for a file that was deleted, whose
	// discard brought it back.
	Blob string      `json:"blob,omitempty"`
	Mode os.FileMode `json:"mode,omitempty"`
	// Untracked: git did not know the file, so the discard deleted it.
	Untracked bool `json:"untracked,omitempty"`
	// After is the name of the copy of what the discard left, when it
	// threw away a part of the changes only; "" when it left what the
	// index has.
	After string `json:"after,omitempty"`
}

func (l *Log) backups() string { return filepath.Join(filepath.Dir(l.path), "backup") }

func (l *Log) abs(path string) string { return filepath.Join(l.repo.Dir, filepath.FromSlash(path)) }

// content is a file's content, a link's target for a symbolic link, and
// its hash. The file is missing when the error is os.ErrNotExist.
func content(path string) (data []byte, mode os.FileMode, hash string, err error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, 0, "", err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		target, err := os.Readlink(path)
		data = []byte(target)
		if err != nil {
			return nil, 0, "", err
		}
	} else if data, err = os.ReadFile(path); err != nil {
		return nil, 0, "", err
	}
	sum := sha256.Sum256(data)
	return data, info.Mode(), hex.EncodeToString(sum[:]), nil
}

// Discard throws away the changes of files that are not staged: a file
// goes back to what the index has, and one git does not know is deleted.
// What they held is copied first, and the discard is a step: undoing it
// puts the files back.
func (l *Log) Discard(label string, paths []string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	snap, err := Take(l.repo)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(l.backups(), 0o755); err != nil {
		return err
	}
	files := make([]File, 0, len(paths))
	for _, path := range paths {
		f := File{Path: path}
		_, lsErr := l.repo.Git("ls-files", "--error-unmatch", "--", path)
		f.Untracked = lsErr != nil
		data, mode, hash, err := content(l.abs(path))
		switch {
		case errors.Is(err, os.ErrNotExist):
			// Deleted: nothing to keep.
		case err != nil:
			return err
		default:
			f.Blob, f.Mode = hash, mode
			if blob := filepath.Join(l.backups(), hash); !exists(blob) {
				if err := os.WriteFile(blob, data, 0o644); err != nil {
					return err
				}
			}
		}
		files = append(files, f)
	}
	// The step first: were the discard to stop halfway, the copies are
	// still known.
	l.Steps = append(l.Steps[:l.Done], Step{Kind: "discard", Label: label, When: time.Now(), Before: snap, After: snap, Files: files})
	l.Done = len(l.Steps)
	l.prune(time.Now())
	if err := l.save(); err != nil {
		return err
	}
	return l.discard(files)
}

// DiscardText throws away a part of the changes of a file that are not
// staged: the file is left with text. It is a step as Discard is.
func (l *Log) DiscardText(label, path, text string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	snap, err := Take(l.repo)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(l.backups(), 0o755); err != nil {
		return err
	}
	data, mode, hash, err := content(l.abs(path))
	if err != nil {
		return err
	}
	sum := sha256.Sum256([]byte(text))
	f := File{Path: path, Blob: hash, Mode: mode, After: hex.EncodeToString(sum[:])}
	for name, data := range map[string][]byte{f.Blob: data, f.After: []byte(text)} {
		if blob := filepath.Join(l.backups(), name); !exists(blob) {
			if err := os.WriteFile(blob, data, 0o644); err != nil {
				return err
			}
		}
	}
	l.Steps = append(l.Steps[:l.Done], Step{Kind: "discard", Label: label, When: time.Now(), Before: snap, After: snap, Files: []File{f}})
	l.Done = len(l.Steps)
	l.prune(time.Now())
	if err := l.save(); err != nil {
		return err
	}
	return l.discard(l.Steps[l.Done-1].Files)
}

func (l *Log) discard(files []File) error {
	var tracked []string
	for _, f := range files {
		if f.After != "" {
			data, err := os.ReadFile(filepath.Join(l.backups(), f.After))
			if err != nil {
				return err
			}
			if err := os.WriteFile(l.abs(f.Path), data, f.Mode.Perm()); err != nil {
				return err
			}
			continue
		}
		if !f.Untracked {
			tracked = append(tracked, f.Path)
			continue
		}
		if err := os.Remove(l.abs(f.Path)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		// The directories it leaves empty go with it, as git keeps none.
		for dir := filepath.Dir(l.abs(f.Path)); dir != l.repo.Dir && os.Remove(dir) == nil; dir = filepath.Dir(dir) {
		}
	}
	if len(tracked) > 0 {
		if _, err := l.repo.Git(append([]string{"checkout", "--"}, tracked...)...); err != nil {
			return err
		}
	}
	return nil
}

// undiscard puts back the files a discard changed, when they are still
// as it left them.
func (l *Log) undiscard(step *Step) error {
	if err := l.unmoved(step); err != nil {
		return err
	}
	for _, f := range step.Files {
		if f.After != "" {
			if _, _, hash, err := content(l.abs(f.Path)); err != nil || hash != f.After {
				return ErrLocalChanges
			}
		} else if f.Untracked {
			if exists(l.abs(f.Path)) {
				return ErrLocalChanges
			}
		} else if _, err := l.repo.Git("diff", "--quiet", "--", f.Path); err != nil {
			return ErrLocalChanges
		}
		if f.Blob != "" && !exists(filepath.Join(l.backups(), f.Blob)) {
			return ErrGone
		}
	}
	for _, f := range step.Files {
		path := l.abs(f.Path)
		if f.Blob == "" {
			if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
			continue
		}
		data, err := os.ReadFile(filepath.Join(l.backups(), f.Blob))
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		os.Remove(path) // a link is replaced, not followed
		if f.Mode&os.ModeSymlink != 0 {
			err = os.Symlink(string(data), path)
		} else if err = os.WriteFile(path, data, f.Mode.Perm()); err == nil {
			err = os.Chmod(path, f.Mode.Perm())
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// rediscard discards again the files of a discard undone, when they
// still hold what was put back.
func (l *Log) rediscard(step *Step) error {
	if err := l.unmoved(step); err != nil {
		return err
	}
	for _, f := range step.Files {
		_, _, hash, err := content(l.abs(f.Path))
		if errors.Is(err, os.ErrNotExist) {
			hash, err = "", nil
		}
		if err != nil {
			return err
		}
		if hash != f.Blob {
			return ErrLocalChanges
		}
	}
	return l.discard(step.Files)
}

// unmoved checks that HEAD and the refs are where a discard had them.
func (l *Log) unmoved(step *Step) error {
	now, err := Take(l.repo)
	if err != nil {
		return err
	}
	if !now.Equal(step.After) {
		return ErrChangedOutside
	}
	return nil
}

// sweep deletes the copies that no step needs any more.
func (l *Log) sweep() {
	entries, err := os.ReadDir(l.backups())
	if err != nil {
		return
	}
	used := map[string]bool{}
	for _, step := range l.Steps {
		for _, f := range step.Files {
			used[f.Blob], used[f.After] = true, true
		}
	}
	for _, e := range entries {
		if !used[e.Name()] {
			os.Remove(filepath.Join(l.backups(), e.Name()))
		}
	}
}
