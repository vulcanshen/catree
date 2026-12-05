package main

import (
	"os/exec"
	"runtime"
	"strings"

	"github.com/vulcanshen/catree/internal/git/bundled"
)

// knownSecrets are the keys and the tokens the app holds, which the log
// never writes. Those the system keeps are not read for it: a secret
// the app has not read yet is in nothing it could write.
func knownSecrets() []string {
	var all []string
	aiKeys.Lock()
	for _, key := range aiKeys.of {
		all = append(all, key)
	}
	aiKeys.Unlock()
	tokens.Lock()
	for _, t := range tokens.of {
		all = append(all, t.Access, t.Refresh)
	}
	tokens.Unlock()
	return all
}

// aboutSystem says what the app runs on, over a log written to a file: the
// system and its version, and the git it runs.
func aboutSystem() []string {
	said := func(name string, args ...string) string {
		cmd := exec.Command(name, args...)
		bundled.Quiet(cmd)
		out, err := cmd.Output()
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(out))
	}
	var about []string
	system := ""
	switch runtime.GOOS {
	case "darwin":
		system = "macOS " + said("sw_vers", "-productVersion")
	case "windows":
		system = said("cmd", "/c", "ver")
	default:
		system = said("uname", "-sr")
	}
	if strings.TrimSpace(system) != "" {
		about = append(about, "Version of the system: "+strings.TrimSpace(system))
	}
	if version := said(bundled.Git(), "--version"); version != "" {
		about = append(about, version)
	}
	return about
}
