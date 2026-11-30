package main

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
)

// watch tells of changes to the files of a repository, those of git too:
// a commit made in a terminal moves a branch under .git. It calls changed
// with true after files changed, on a goroutine of its own, and with
// false if the watch ends by itself, as when there are more directories
// than the system lets it watch. It returns what stops it, nil if it
// could not start.
func watch(dir string, changed func(still bool)) (stop func()) {
	// The directory may be git's own, away from the files: that of the
	// repository a linked worktree was added to.
	bare := false
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		_, err := os.Stat(filepath.Join(dir, "HEAD"))
		bare = err == nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	w, err := mygo.WatchFiles(ctx, dir, mygo.FileWatchOptions{
		Recursive: true,
		// That something changed is all there is to know: git tells what.
		HintsOnly: true,
		// A checkout writes many files: one look after it, not one each.
		Debounce: 200 * time.Millisecond,
		MaxDelay: time.Second,
		// The objects change with the branches, which are watched.
		Ignore: func(path string, isDir bool) bool {
			if bare {
				path = ".git/" + path
			}
			return path == ".git/objects" || strings.HasPrefix(path, ".git/objects/")
		},
	})
	if err != nil {
		cancel()
		log.Print("watch ", dir, ": ", err)
		return nil
	}
	go func() {
		for {
			if _, err := w.Next(ctx); err != nil {
				if ctx.Err() == nil {
					log.Print("watch ", dir, ": ", err)
					changed(false)
				}
				return
			}
			changed(true)
		}
	}()
	return cancel
}
