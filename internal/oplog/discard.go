package oplog

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"github.com/vulcanshen/catree/internal/git"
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

// writeFile writes what a discard leaves of a file.
var writeFile = os.WriteFile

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
	l.op.Lock()
	defer l.op.Unlock()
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
		_, lsErr := l.repo.Git("ls-files", "--error-unmatch", "--", ":(literal)"+path)
		f.Untracked = lsErr != nil
		data, mode, hash, err := content(l.abs(path))
		switch {
		case errors.Is(err, os.ErrNotExist):
			// Deleted: nothing to keep.
		case err != nil:
			return err
		default:
			f.Blob, f.Mode = hash, mode
			if err := l.copy(hash, data); err != nil {
				return err
			}
		}
		files = append(files, f)
	}
	// The step first: were the discard to stop halfway, the copies are
	// still known.
	// Those undone are kept, with their copies, until git has not
	// refused: refused, nothing took their place.
	l.mu.Lock()
	was, done := append([]Step(nil), l.Steps...), l.Done
	l.kept = was
	l.mu.Unlock()
	l.add(Step{Kind: "discard", Label: label, When: time.Now(), Before: snap, After: snap, Files: files})
	err = l.save()
	nothing := err != nil // not kept, the step is not begun
	if err == nil {
		err = l.discard(files)
		nothing = errors.As(err, new(untouched)) && l.asTaken(files)
	}
	if nothing {
		// Nothing was thrown away: there is nothing to undo, and a step
		// that could not be undone would hold those before it.
		l.mu.Lock()
		l.Steps, l.Done = was, done
		l.mu.Unlock()
	}
	l.mu.Lock()
	l.kept = nil
	l.mu.Unlock()
	l.save()
	return err
}

// asTaken reports whether every file holds what it held as its copy was
// taken: git may refuse a discard having thrown away a part of it.
func (l *Log) asTaken(files []File) bool {
	for _, f := range files {
		if !l.holds(f) {
			return false
		}
	}
	return true
}

// holds reports whether a file is as it was before its discard.
func (l *Log) holds(f File) bool {
	_, _, hash, err := content(l.abs(f.Path))
	if f.Blob == "" {
		return errors.Is(err, os.ErrNotExist)
	}
	return err == nil && hash == f.Blob
}

// untouched is why a discard did nothing at all.
type untouched struct{ error }

func (u untouched) Unwrap() error { return u.error }

// DiscardText throws away a part of the changes of a file that are not
// staged: the file is left with text. It is a step as Discard is.
func (l *Log) DiscardText(label, path, text string) error {
	l.op.Lock()
	defer l.op.Unlock()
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
		if err := l.copy(name, data); err != nil {
			return err
		}
	}
	// As for whole files: those undone are kept, with their copies,
	// until the part is thrown away.
	files := []File{f}
	l.mu.Lock()
	was, done := append([]Step(nil), l.Steps...), l.Done
	l.kept = was
	l.mu.Unlock()
	l.add(Step{Kind: "discard", Label: label, When: time.Now(), Before: snap, After: snap, Files: files})
	err = l.save()
	nothing := err != nil
	if err == nil {
		err = l.discard(files)
		nothing = err != nil && l.asTaken(files)
	}
	if nothing {
		l.mu.Lock()
		l.Steps, l.Done = was, done
		l.mu.Unlock()
	}
	l.mu.Lock()
	l.kept = nil
	l.mu.Unlock()
	l.save()
	return err
}

func (l *Log) discard(files []File) error {
	// What git does first, which it may refuse, as while another git
	// runs: nothing is thrown away then.
	var tracked []string
	for _, f := range files {
		if f.After == "" && !f.Untracked {
			tracked = append(tracked, f.Path)
		}
	}
	if len(tracked) > 0 {
		if _, err := l.repo.Git(append([]string{"checkout", "--"}, git.Literal(tracked...)...)...); err != nil {
			return untouched{err}
		}
	}
	for _, f := range files {
		if f.After != "" {
			data, err := os.ReadFile(filepath.Join(l.backups(), f.After))
			if err != nil {
				return err
			}
			// In the file itself: it stays the one it was, for what
			// else has it under another name and for what is noted on it.
			if err := writeFile(l.abs(f.Path), data, f.Mode.Perm()); err != nil {
				// Not written through, as on a disk that is full: back
				// to what it held, and nothing was thrown away.
				was, back := os.ReadFile(filepath.Join(l.backups(), f.Blob))
				if back == nil {
					back = writeFile(l.abs(f.Path), was, f.Mode.Perm())
				}
				if back != nil {
					return fmt.Errorf("%v; %s could not be put back as it was either (%v): a copy of it is %s", err, f.Path, back, filepath.Join(l.backups(), f.Blob))
				}
				return untouched{err}
			}
			continue
		}
		if !f.Untracked {
			continue
		}
		if err := os.Remove(l.abs(f.Path)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		// The directories it leaves empty go with it, as git keeps none.
		for dir := filepath.Dir(l.abs(f.Path)); dir != l.repo.Dir && os.Remove(dir) == nil; dir = filepath.Dir(dir) {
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
		if l.holds(f) {
			// Never reached by a discard given up halfway: as it was.
		} else if !f.Untracked && gone(l.abs(f.Path)) {
			// Taken away, as by git before it failed to write it: there
			// is nothing there to write over.
		} else if f.After != "" {
			if _, _, hash, err := content(l.abs(f.Path)); err != nil || hash != f.After {
				return ErrLocalChanges
			}
		} else if f.Untracked {
			if !gone(l.abs(f.Path)) {
				return ErrLocalChanges
			}
		} else if _, err := l.repo.Git("diff", "--quiet", "--", ":(literal)"+f.Path); err != nil {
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
	err := l.discard(step.Files)
	if err != nil && !l.asTaken(step.Files) {
		return halfway{err}
	}
	return err
}

// halfway is why a discard done again stopped having thrown away a part:
// it is done, to be undone.
type halfway struct{ error }

func (h halfway) Unwrap() error { return h.error }

// unmoved checks that HEAD and the refs are where a discard had them.
func (l *Log) unmoved(step *Step) error {
	now, err := Take(l.repo)
	if err != nil {
		return err
	}
	// A discard moves no ref: it is of the files of what is checked
	// out, which is to be the same commit on the same branch still.
	if now.Head != step.After.Head || now.Refs[now.Head] != step.After.Refs[step.After.Head] {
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
	for _, steps := range [][]Step{l.Steps, l.kept} {
		for _, step := range steps {
			for _, f := range step.Files {
				used[f.Blob], used[f.After] = true, true
			}
		}
	}
	for _, e := range entries {
		if !used[e.Name()] {
			os.Remove(filepath.Join(l.backups(), e.Name()))
		}
	}
}

// gone reports whether nothing is at a path: a link is something,
// wherever it leads, and so is what cannot be looked at.
func gone(path string) bool {
	_, err := os.Lstat(path)
	return errors.Is(err, os.ErrNotExist)
}

// copy keeps data under its name among the copies, whole or not at
// all: written beside first, then given its name. One that is there is
// the copy when it holds what its name says, not when it was left short
// or empty, as by a disk that was full.
func (l *Log) copy(name string, data []byte) error {
	blob := filepath.Join(l.backups(), name)
	if was, err := os.ReadFile(blob); err == nil {
		if sum := sha256.Sum256(was); hex.EncodeToString(sum[:]) == name {
			return nil
		}
	}
	tmp, err := os.CreateTemp(l.backups(), ".tmp-*")
	if err != nil {
		return err
	}
	_, err = tmp.Write(data)
	if closed := tmp.Close(); err == nil {
		err = closed
	}
	if err == nil {
		err = os.Rename(tmp.Name(), blob)
	}
	if err != nil {
		os.Remove(tmp.Name())
	}
	return err
}
