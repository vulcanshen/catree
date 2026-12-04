package update

import "strings"

// The commands that bring a newer version, where a tool installed the app.
const (
	Brew  = "brew upgrade --cask catree"
	Scoop = "scoop update catree"
)

// casks are where Homebrew keeps what it knows of the app it installed:
// on Apple silicon, and on Intel.
var casks = []string{"/opt/homebrew/Caskroom/catree", "/usr/local/Caskroom/catree"}

// Command is what the user types in a terminal to have a newer version,
// "" where they fetch it themselves: told from where the app runs, exe,
// and from what exists beside it. Nothing of the tools is read.
//
// Homebrew moves the app into the applications and keeps a directory of
// its own for it: both are asked for, so that a build run from elsewhere
// on a computer that also has the cask is not taken for it. Scoop runs
// the app from under its own directory.
func Command(goos, exe string, exists func(path string) bool) string {
	switch goos {
	case "darwin":
		if !strings.Contains(exe, "/Applications/") {
			return ""
		}
		for _, cask := range casks {
			if exists(cask) {
				return Brew
			}
		}
	case "windows":
		if strings.Contains(strings.ToLower(exe), `\scoop\apps\catree\`) {
			return Scoop
		}
	}
	return ""
}
