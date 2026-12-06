// Package bundled finds the git that ships with the app, an unpacked
// dugite-native, and says how the app runs it. Only the app's own commands
// run it: nothing of it is in the environment of the app, so the terminal
// in it is the user's shell as it is anywhere, with the git it finds. Only
// where the computer has no git is the one that ships given to that shell:
// a terminal in a git client that knows no git is of little use.
package bundled

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// Env is the variable that names the directory of a git to use, for the
// tests and for the app as it runs from the sources.
const Env = "CATREE_GIT"

var (
	bin  = "git"  // the git to run: that of the computer, until Use finds one
	vars []string // what the git that ships needs to find its own
)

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

// Git is the git the app runs.
func Git() string { return bin }

// Environ is the environment the app runs git in: that of the app, and
// what the git that ships needs.
func Environ() []string { return append(os.Environ(), vars...) }

// Shell is what the app adds to the environment of a shell it starts, so
// that git is found there: the directory of the git that ships after
// those the shell looks in, and what that git needs to find its own. It
// is nothing where the computer has a git, which the shell then finds as
// it does anywhere, in the version it has there, and nothing where no git
// ships. After the others, a git the shell learns of by itself comes
// first too.
func Shell() []string {
	if bin == "git" {
		return nil
	}
	if _, err := exec.LookPath("git"); err == nil {
		return nil
	}
	path := filepath.Dir(bin)
	if has := os.Getenv("PATH"); has != "" {
		path = has + string(os.PathListSeparator) + path
	}
	return append([]string{pathName(os.Environ(), runtime.GOOS == "windows") + "=" + path}, vars...)
}

// pathName is what the directories a shell looks in are called in an
// environment. On Windows that is Path as often as PATH, and the two are
// one there: given under the other, it would be a second beside the
// first, which is the one heard.
func pathName(env []string, windows bool) string {
	if windows {
		for _, kv := range env {
			if name, _, _ := strings.Cut(kv, "="); strings.EqualFold(name, "PATH") {
				return name
			}
		}
	}
	return "PATH"
}

func exists(path string) bool { _, err := os.Stat(path); return err == nil }

func use(dir string) bool {
	if runtime.GOOS == "windows" {
		git := filepath.Join(dir, "cmd", "git.exe")
		if !exists(git) {
			return false
		}
		bin, vars = git, nil
		// The x64 build keeps git under ucrt64, the arm64 one under
		// clangarm64, and older ones under mingw64.
		for _, name := range []string{"ucrt64", "clangarm64", "mingw64"} {
			if root := filepath.Join(dir, name); exists(root) {
				vars = append(vars, "GIT_EXEC_PATH="+filepath.Join(root, "libexec", "git-core"))
				break
			}
		}
		return true
	}
	git := filepath.Join(dir, "bin", "git")
	if !exists(git) {
		return false
	}
	bin = git
	vars = []string{
		"GIT_EXEC_PATH=" + filepath.Join(dir, "libexec", "git-core"),
		"GIT_TEMPLATE_DIR=" + filepath.Join(dir, "share", "git-core", "templates"),
	}
	// Its own configuration stands for that of the system, which it
	// includes: so dugite-native means it to run.
	if config := filepath.Join(dir, "etc", "gitconfig"); exists(config) {
		vars = append(vars, "GIT_CONFIG_SYSTEM="+config)
	}
	// The one built for Linux brings the certificates it trusts.
	if ca := filepath.Join(dir, "ssl", "cacert.pem"); exists(ca) {
		vars = append(vars, "GIT_SSL_CAINFO="+ca)
	}
	return true
}
