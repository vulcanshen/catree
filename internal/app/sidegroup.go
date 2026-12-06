package app

import (
	"slices"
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
// feature, each of which shuts too. While a name is looked for, what holds
// a ref that has it shows whatever is shut, and sideHits are the rows of
// those refs.
func (a *App) layoutSide() {
	a.side, a.sideHits = a.side[:0], a.sideHits[:0]
	find := strings.ToLower(strings.TrimSpace(a.sideFinder.query))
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
	// They shut and are looked for as the refs are: a directory by its
	// name and the branch it is on, a repository by its path.
	places := func(place string, n int, row func(i int) (sideRow, []string)) {
		rows, any := make([]sideRow, n), false
		for i := range rows {
			r, texts := row(i)
			r.place, r.hit = place, find != "" && has(find, texts...)
			rows[i], any = r, any || r.hit
		}
		key := "p:" + place
		shut := a.sideFold[key] && !any
		a.side = append(a.side, sideRow{place: place, fold: key, count: n, shut: shut, hit: any})
		for _, r := range rows {
			if shut {
				break
			}
			if r.hit {
				a.sideHits = append(a.sideHits, len(a.side))
			}
			a.side = append(a.side, r)
		}
	}
	if len(a.trees) > 1 {
		places(placeTrees, len(a.trees), func(i int) (sideRow, []string) {
			w := &a.trees[i]
			return sideRow{tree: w}, []string{treeName(w), w.Branch}
		})
	}
	if len(a.subs) > 0 {
		places(placeSubs, len(a.subs), func(i int) (sideRow, []string) {
			return sideRow{sub: &a.subs[i]}, []string{a.subs[i].Path}
		})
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
	count, holdsHead, hits, any := map[string]int{}, map[string]bool{}, map[string]bool{}, false
	hit := func(ref *git.Ref) bool { return find != "" && has(find, ref.Name, ref.Note) }
	for i := range refs {
		ref := &refs[i]
		shown = append(shown, ref)
		keys, _, _, _ := chain(ref)
		any = any || hit(ref)
		for _, key := range keys {
			count[key]++
			if hit(ref) {
				hits[key] = true
			}
			if ref.Head {
				holdsHead[key] = true
			}
		}
	}
	if len(shown) == 0 {
		return
	}
	section := "s:" + strconv.Itoa(int(kind))
	hits[section] = any
	shut := func(key string, otherwise bool) bool {
		if hits[key] {
			return false // what is looked for is in it
		}
		if v, ok := a.sideFold[key]; ok {
			return v
		}
		return otherwise
	}
	a.side = append(a.side, sideRow{kind: kind, fold: section, count: len(shown), shut: shut(section, false), hit: any})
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
			row := sideRow{kind: kind, remote: remote, dir: names[d], fold: key, depth: d, count: count[key], shut: isShut, hit: hits[key]}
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
		if hit(ref) {
			a.sideHits = append(a.sideHits, len(a.side))
		}
		a.side = append(a.side, sideRow{ref: ref, remote: remote, depth: len(keys), leaf: leaf, hit: hit(ref)})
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
func (a *App) sideFindOpen() { a.sideFinding, a.sideFinder.focus, a.sideFocus = true, true, true }

func (a *App) sideFindClose() {
	a.sideFinding, a.sideFindHeld, a.sideFinder.query, a.sideFound = false, false, "", ""
	a.layoutSide()
}

// sideFindStep goes to the ref found next after the row chosen, or before
// it, around the ends: the chosen one itself if it is found and stay is set.
func (a *App) sideFindStep(forward, stay bool) {
	hits := a.sideHits
	if len(hits) == 0 {
		return
	}
	k, on := slices.BinarySearch(hits, a.sideRow)
	switch {
	case on && stay:
	case forward && on:
		k++
	case !forward:
		k--
	}
	row := hits[(k+len(hits))%len(hits)]
	a.sideRow = row
	a.sideUI.Choose(row)
	a.sideUI.ScrollTo(row, ui.Center)
	a.sideFinder.pop = true
}

// sideFindField is that field, over the rows, while a name is looked for:
// as the other searches, it marks what it finds and goes from one to the
// next, and leaves the rows where they are.
func (a *App) sideFindField(c *ui.Context) {
	if !a.sideFinding {
		return
	}
	t := c.Theme()
	f := &a.sideFinder
	if f.query != a.sideFound {
		a.sideFound = f.query
		a.layoutSide()
		a.sideFindStep(true, true)
	}
	// In the colors of the widgets: the lists tone theirs down, and the
	// field would not show that it has the keys.
	box := ui.Themed(c.Key("side-find"), a.look.ui).Padding(8, 8, 2, 8).Gap(4).FillWidth().Background(a.look.sidebar)
	box.Children(func() {
		field := ui.SearchField(c.Key("field"), &f.query).Placeholder(locales.SidebarFind()).Label(locales.SidebarFind()).FillWidth()
		if f.focus {
			f.focus = false
			field.Focus()
		}
		if field.Submitted() {
			// Shift+Enter submits as Enter does: Shift, held, goes back.
			forward := c.Modifiers()&ui.Shift == 0
			a.later(func() { a.sideFindStep(forward, false) })
		}
		if f.words() == "" {
			return
		}
		hits := a.sideHits
		count := locales.FindNone()
		if k, on := slices.BinarySearch(hits, a.sideRow); on {
			count = locales.SearchCount(strconv.Itoa(k+1), strconv.Itoa(len(hits)))
		} else if len(hits) > 0 {
			count = locales.SearchFound(len(hits))
		}
		ui.Row(c).Gap(4).AlignItems(ui.Center).FillWidth().Children(func() {
			ui.Text(c, count).FontSize(fs(12)).TextColor(t.TextMuted).SingleLine().Shrink(1)
			ui.Spacer(c)
			if unlessTip(c, ui.Button(c, "↑").Label(locales.SearchPrevious()).Shrink(0), locales.SearchPrevious(), why(len(hits) == 0, locales.OffNoMatch())).Clicked() {
				a.later(func() { a.sideFindStep(false, false) })
			}
			if unlessTip(c, ui.Button(c, "↓").Label(locales.SearchNext()).Shrink(0), locales.SearchNext(), why(len(hits) == 0, locales.OffNoMatch())).Clicked() {
				a.later(func() { a.sideFindStep(true, false) })
			}
		})
	})
	// Left empty for something else, the field goes.
	held := box.FocusWithin()
	if f.query == "" && a.sideFindHeld && !held {
		a.sideFindClose()
		return
	}
	a.sideFindHeld = held
}

// sideAway makes a row the search did not find stand back, as the graph
// does its commits.
func (a *App) sideAway(line ui.Element, r sideRow) {
	if a.sideFinding && a.sideFinder.words() != "" && !r.hit {
		line.Opacity(0.35)
	}
}

// foldMark is the mark before a title or a folder that tells whether what
// is under it shows.
func foldMark(c *ui.Context, shut bool, color ui.Color) {
	mark := iconDown
	if shut {
		mark = iconRight
	}
	ui.Icon(c, mark).FontSize(fs(12)).Shrink(0).TextColor(color)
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
	a.sideAway(line, r)
	if line.Clicked() {
		key, shut := r.fold, !r.shut
		a.later(func() { a.sideSet(key, shut) })
	}
}
