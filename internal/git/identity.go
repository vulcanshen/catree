package git

// An Identity is who git says made a commit: a name and an address.
type Identity struct {
	Name, Email string
}

// Set tells whether there is anything of it.
func (id Identity) Set() bool { return id.Name != "" || id.Email != "" }

// identity reads the two values at a level of git's configuration: one
// of "--local", "--global", or "" for what a commit made now would get,
// whichever level says it.
func (r *Repo) identity(level string) Identity {
	get := func(key string) string {
		args := []string{"config"}
		if level != "" {
			args = append(args, level)
		}
		out, _ := r.Git(append(args, "--get", key)...)
		return out
	}
	return Identity{Name: get("user.name"), Email: get("user.email")}
}

// Identity returns who a commit made in the repository now is by, and
// whether the repository says so itself, in its own configuration,
// rather than leave it to that of the user.
func (r *Repo) Identity() (id Identity, own bool) {
	return r.identity(""), r.identity("--local").Set()
}

// GlobalIdentity returns who the user's own configuration, that of
// every repository on the computer, says commits are by.
func (r *Repo) GlobalIdentity() Identity { return r.identity("--global") }

// set writes the two values at a level, and nothing else there. Empty,
// a value is taken away: at the level of the repository, it is then as
// the user's configuration says.
func (r *Repo) set(level string, id Identity) error {
	for key, value := range map[string]string{"user.name": id.Name, "user.email": id.Email} {
		if value == "" {
			// Not there to take away is as good as taken away.
			r.run("config", level, "--unset-all", key)
			continue
		}
		if _, err := r.run("config", level, key, value); err != nil {
			return err
		}
	}
	return nil
}

// SetIdentity makes the repository say who its commits are by, in its
// own configuration; with nobody, it says nothing again.
func (r *Repo) SetIdentity(id Identity) error { return r.set("--local", id) }

// SetGlobalIdentity makes the user's own configuration say who commits
// are by: in every repository that does not say otherwise, whatever
// makes them.
func (r *Repo) SetGlobalIdentity(id Identity) error { return r.set("--global", id) }
