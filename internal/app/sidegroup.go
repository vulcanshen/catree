package app

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/locales"
)

// sideMany is how many refs a section of the sidebar holds before its
// folders start shut: with fewer, all show as they did before folders.
const sideMany = 30

// layoutSide lays the rows of the sidebar: a title for each kind of ref,
// which a click shuts with all under it, then its refs, those named with
// slashes in folders by what comes before each, as feature/login in
// feature, each of which shuts too. While names are looked for, only the
// refs that have what is typed show, whatever is shut.
func (a *App) layoutSide() {
	a.side = a.side[:0]
	find := strings.ToLower(strings.TrimSpace(a.sideFind))
	for i := 0; i < len(a.refs); {
		j := i
		for j < len(a.refs) && a.refs[j].Kind == a.refs[i].Kind {
			j++
		}
		a.sideSection(a.refs[i:j], find)
		i = j
	}
	// Where else the repository is checked out, when it is anywhere but
	// here, and the repositories it keeps in directories of its own.
	if find != "" {
		return
	}
	if len(a.trees) > 1 {
		a.side = append(a.side, sideRow{place: placeTrees})
		for i := range a.trees {
			a.side = append(a.side, sideRow{place: placeTrees, tree: &a.trees[i]})
		}
	}
	if len(a.subs) > 0 {
		a.side = append(a.side, sideRow{place: placeSubs})
		for i := range a.subs {
			a.side = append(a.side, sideRow{place: placeSubs, sub: &a.subs[i]})
		}
	}
}

// sidePlace is where a ref is in the sidebar: the folders it is in, the
// outermost first, and the name it has in the last. A branch of a remote
// is under its remote first.
func (a *App) sidePlace(ref *git.Ref) (remote string, dirs []string, leaf string) {
	name := ref.Name
	if ref.Kind == git.Stash {
		return "", nil, name
	}
	if ref.Kind == git.Remote {
		remote = a.remoteOf(name)
		name = strings.TrimPrefix(name, remote+"/")
	}
	parts := strings.Split(name, "/")
	if slicesHasEmpty(parts) {
		return remote, nil, name // not a name of folders: as it is
	}
	return remote, parts[:len(parts)-1], parts[len(parts)-1]
}

func slicesHasEmpty(parts []string) bool {
	for _, p := range parts {
		if p == "" {
			return true
		}
	}
	return false
}

func (a *App) sideSection(refs []git.Ref, find string) {
	kind := refs[0].Kind
	prefix := "d:" + strconv.Itoa(int(kind)) + ":"
	// The folders of a ref, by their keys: each the path to it.
	chain := func(ref *git.Ref) (keys, names []string, remote, leaf string) {
		remote, dirs, leaf := a.sidePlace(ref)
		path := ""
		if kind == git.Remote {
			path = remote
			keys, names = append(keys, prefix+path), append(names, remote)
		}
		for _, dir := range dirs {
			if path != "" {
				path += "/"
			}
			path += dir
			keys, names = append(keys, prefix+path), append(names, dir)
		}
		return keys, names, remote, leaf
	}
	var shown []*git.Ref
	count, holdsHead := map[string]int{}, map[string]bool{}
	for i := range refs {
		ref := &refs[i]
		if find != "" && !strings.Contains(strings.ToLower(ref.Name+" "+ref.Note), find) {
			continue
		}
		shown = append(shown, ref)
		keys, _, _, _ := chain(ref)
		for _, key := range keys {
			count[key]++
			if ref.Head {
				holdsHead[key] = true
			}
		}
	}
	if len(shown) == 0 {
		return
	}
	shut := func(key string, otherwise bool) bool {
		if find != "" {
			return false
		}
		if v, ok := a.sideFold[key]; ok {
			return v
		}
		return otherwise
	}
	section := "s:" + strconv.Itoa(int(kind))
	a.side = append(a.side, sideRow{kind: kind, fold: section, count: len(shown), shut: shut(section, false)})
	if shut(section, false) {
		return
	}
	many := len(shown) > sideMany
	var open []string // the folders the rows are in now, by their keys
	hidden := -1      // which of them is shut, -1 for none
	for _, ref := range shown {
		keys, names, remote, leaf := chain(ref)
		same := 0
		for same < len(open) && same < len(keys) && open[same] == keys[same] {
			same++
		}
		if hidden >= 0 && same > hidden {
			continue // under a folder that is shut
		}
		open, hidden = open[:same], -1
		for d := same; d < len(keys); d++ {
			key := keys[d]
			// Shut when there are many, but for the one the branch
			// checked out is in.
			isShut := shut(key, many && !holdsHead[key])
			row := sideRow{kind: kind, remote: remote, dir: names[d], fold: key, depth: d, count: count[key], shut: isShut}
			if kind == git.Remote && d == 0 {
				row.dir, row.host = "", a.hostOf(remote)
			}
			a.side = append(a.side, row)
			open = append(open, key)
			if isShut {
				hidden = d
				break
			}
		}
		if hidden >= 0 {
			continue
		}
		a.side = append(a.side, sideRow{ref: ref, remote: remote, depth: len(keys), leaf: leaf})
	}
}

// sideSet shuts a title or a folder of the sidebar, or opens it, and
// keeps that with the repository.
func (a *App) sideSet(key string, shut bool) {
	if a.sideFold == nil {
		a.sideFold = map[string]bool{}
	}
	a.sideFold[key] = shut
	a.sideFocus = true
	a.layoutSide()
	a.keep()
}

// sideFindOpen shows the field that looks for a name in the sidebar, and
// sideFindClose takes it away with what was typed.
func (a *App) sideFindOpen() { a.sideFinding, a.sideFindFocus, a.sideFocus = true, true, true }

func (a *App) sideFindClose() {
	a.sideFinding, a.sideFindHeld, a.sideFind, a.sideFound = false, false, "", ""
	a.layoutSide()
}

// sideFindField is that field, over the rows, while names are looked for.
func (a *App) sideFindField(c *ui.Context) {
	if !a.sideFinding {
		return
	}
	row := ui.Row(c.Key("side-find")).Padding(8, 8, 2, 8).FillWidth().Background(a.look.sidebar)
	row.Children(func() {
		field := ui.SearchField(c.Key("field"), &a.sideFind).Placeholder(locales.SidebarFind()).Label(locales.SidebarFind()).Grow(1).Shrink(1).MinWidth(fs(60))
		if a.sideFindFocus {
			a.sideFindFocus = false
			field.Focus()
		}
	})
	// Left empty for something else, the field goes.
	held := row.FocusWithin()
	if a.sideFind == "" && a.sideFindHeld && !held {
		a.sideFindClose()
		return
	}
	a.sideFindHeld = held
	if a.sideFind != a.sideFound {
		a.sideFound = a.sideFind
		a.layoutSide()
	}
}

// foldMark is the mark before a title or a folder that tells whether what
// is under it shows.
func foldMark(c *ui.Context, shut bool, color ui.Color) {
	mark := "▾"
	if shut {
		mark = "▸"
	}
	ui.Text(c, mark).FontSize(fs(10)).Width(fs(11)).Shrink(0).TextColor(color).SingleLine()
}

// dirRow is a folder of the sidebar: its mark, its name, and how many
// refs are in it. A click shuts or opens it.
func (a *App) dirRow(c *ui.Context, r sideRow) {
	t := c.Theme()
	line := ui.Row(c).Padding(4, 12, 4, 6).Gap(4).AlignItems(ui.Center).FillWidth().Background(a.look.sidebar).
		Role(ui.RoleButton).Label(locales.SidebarFold(r.dir)).Cursor(ui.CursorPointer)
	line.Children(func() {
		ui.Box(c).Size(fs(13)+fs(10)*float32(r.depth), fs(13)).Shrink(0)
		foldMark(c, r.shut, t.TextMuted)
		ui.Text(c, r.dir).MaxLines(1).Shrink(1).TextColor(t.TextMuted)
		ui.Text(c, strconv.Itoa(r.count)).FontSize(fs(10)).TextColor(t.TextMuted).Shrink(0).SingleLine()
	})
	if line.Clicked() {
		key, shut := r.fold, !r.shut
		a.later(func() { a.sideSet(key, shut) })
	}
}
