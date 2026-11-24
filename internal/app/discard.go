package app

// discard throws away the changes of files that are not staged, all of
// them when paths is nil, but conflicts. It is a step: undo puts the
// files back, so nothing is asked first.
func (a *App) discard(label string, paths []string) {
	if a.ops == nil {
		return
	}
	if paths == nil {
		for _, e := range a.status {
			if e.Unstaged != 0 && e.Unstaged != 'U' {
				paths = append(paths, e.Path)
			}
		}
	}
	if len(paths) == 0 {
		return
	}
	a.operate("", "", "", func() error { return a.ops.Discard(label, paths) })
}
