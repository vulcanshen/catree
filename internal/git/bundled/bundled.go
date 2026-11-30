// Package bundled finds the git that ships with the app, an unpacked
// dugite-native, and makes it the git of this process and of every
// program it starts: the commands of the app, and the terminal in it.
package bundled

import (
	"os"
	"path/filepath"
	"runtime"
)

// Env is the variable that names the directory of a git to use, for the
// tests and for the app as it runs from the sources.
const Env = "CATREE_GIT"

// Use takes the first of the directories that holds a git, and returns
// it, or "" when none does: the git of the computer is then the one that
// runs, as it is for whoever builds the app without one.
func Use(dirs ...string) string {
	for _, dir := range dirs {
		if dir == "" {
			continue
		}
		if abs, err := filepath.Abs(dir); err == nil && use(abs) {
			return abs
		}
	}
	return ""
}

func exists(path string) bool { _, err := os.Stat(path); return err == nil }

// first puts a directory before the others programs are looked for in.
func first(dir string) {
	os.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func use(dir string) bool {
	if runtime.GOOS == "windows" {
		if !exists(filepath.Join(dir, "cmd", "git.exe")) {
			return false
		}
		// The x64 build keeps git under ucrt64, the arm64 one under
		// clangarm64, and older ones under mingw64.
		for _, name := range []string{"ucrt64", "clangarm64", "mingw64"} {
			if root := filepath.Join(dir, name); exists(root) {
				os.Setenv("GIT_EXEC_PATH", filepath.Join(root, "libexec", "git-core"))
				break
			}
		}
		first(filepath.Join(dir, "cmd"))
		return true
	}
	if !exists(filepath.Join(dir, "bin", "git")) {
		return false
	}
	os.Setenv("GIT_EXEC_PATH", filepath.Join(dir, "libexec", "git-core"))
	os.Setenv("GIT_TEMPLATE_DIR", filepath.Join(dir, "share", "git-core", "templates"))
	// Its own configuration stands for that of the system, which it
	// includes: so dugite-native means it to run.
	if config := filepath.Join(dir, "etc", "gitconfig"); exists(config) {
		os.Setenv("GIT_CONFIG_SYSTEM", config)
	}
	// The one built for Linux brings the certificates it trusts.
	if ca := filepath.Join(dir, "ssl", "cacert.pem"); exists(ca) {
		os.Setenv("GIT_SSL_CAINFO", ca)
	}
	first(filepath.Join(dir, "bin"))
	return true
}
