package app

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/applog"
	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/locales"
)

// A search is that of the graph: the commits whose message, author or
// hash have what was typed.
type search struct {
	query string
	focus bool // the field takes the focus, in the frame to come
	// The commit the search went to shows it: what it found there swells
	// for a moment, from popAt, which the frame after pop sets.
	pop   bool
	popAt time.Time
	// The commits found, in the graph's order, and whether each commit
	// is one, for what was typed over so many commits.
	hits  []int
	match []bool
	of    string
	among int
	key   string // what the hits were found for: the words, and where
	// inside looks for the words in what the commits change, not in
	// what is said of them: asked of git when the user asks, as it reads
	// every change. insideOf are the words git was last asked for, and
	// insideHas the commits it found, each with the files in which it
	// changes them; insideBusy while it looks.
	inside bool
	// filter leaves out of the graph what the search did not find, where
	// it otherwise stands back among what it found.
	filter bool
	// last are the commits it last showed alone: they stay, faint, while
	// what is typed waits to be looked for in the changes, or is.
	last []int
	// kept is whether each commit was one it found last, for keptOf: what
	// it did not find stands back still while the changes are looked in,
	// and the rows do not all come forward between two searches.
	kept       []bool
	keptOf     string
	insideOf   string
	insideHas  map[string][]string
	insideBusy bool
}

// matches reports whether a commit has the words, which are in lower
// case: in its subject or its author, at the start of its hash, or in the
// name of a branch or tag on it.
func matches(c *git.Commit, refs []git.Ref, query string) bool {
	for _, ref := range refs {
		if strings.Contains(strings.ToLower(ref.Name), query) {
			return true
		}
	}
	return strings.Contains(strings.ToLower(c.Subject), query) ||
		strings.Contains(strings.ToLower(c.Author), query) ||
		strings.Contains(strings.ToLower(c.Email), query) ||
		strings.HasPrefix(c.Hash, query)
}

// found returns the commits the search finds, looking again when what is
// typed, or the commits, changed. It is nil while nothing is typed.
func (a *App) found() []int {
	s := &a.search
	query := strings.ToLower(strings.TrimSpace(s.query))
	key := query
	if s.inside {
		// Of what git found, for the words it was asked: none until then.
		key = "inside " + s.insideOf + "\x00" + strings.TrimSpace(s.query)
	}
	if key == s.key && len(a.commits) == s.among {
		return s.hits
	}
	s.of, s.key, s.among, s.hits, s.match = query, key, len(a.commits), nil, nil
	if query == "" {
		return nil
	}
	s.match = make([]bool, len(a.commits))
	for i := range a.commits {
		is := false
		if s.inside {
			_, is = s.insideHas[a.commits[i].Hash]
			is = is && s.insideOf == strings.TrimSpace(s.query)
		} else {
			is = matches(&a.commits[i], a.refsAt[a.commits[i].Hash], query)
		}
		if is {
			s.match[i] = true
			s.hits = append(s.hits, i)
		}
	}
	return s.hits
}

// searching reports whether the graph shows what a search found: of
// what the commits change, once git was asked.
func (a *App) searching() bool {
	s := &a.search
	words := strings.TrimSpace(s.query)
	return words != "" && (!s.inside || s.insideOf == words)
}

// filtering reports whether the graph shows the commits found alone.
func (a *App) filtering() bool {
	_, alone := a.shown()
	return alone
}

// awaited reports whether the search is to leave out what it does not
// find in the changes, of words git was not yet asked for, or is being.
func (a *App) awaited() bool {
	s := &a.search
	return s.filter && s.inside && strings.TrimSpace(s.query) != "" && !a.searching()
}

// shown are the commits the graph shows alone, and whether it shows any
// so: those found, or, while the search of the changes waits or is under
// way, those it showed before, which the new ones take the place of
// without the graph coming back between them.
func (a *App) shown() ([]int, bool) {
	s := &a.search
	switch {
	case !s.filter:
	case a.searching():
		return a.found(), true
	case a.awaited() && len(s.last) > 0 && s.last[len(s.last)-1] < len(a.commits):
		return s.last, true
	}
	return nil, false
}

// listRow is the row of the list that a row of the graph is: itself, but
// its place among the commits found while they show alone, and -1 for one
// left out.
func (a *App) listRow(row int) int {
	if !a.filtering() {
		return row
	}
	hits, _ := a.shown()
	if k, on := slices.BinarySearch(hits, row-a.offset()); on {
		return k
	}
	return -1
}

// scrollTo brings a row of the graph into view, when the list has it.
func (a *App) scrollTo(row int, align ui.Align) {
	if a.sideways {
		a.wide.to = row // laid across, it is brought to the middle
		return
	}
	if r := a.listRow(row); r >= 0 {
		a.list.ScrollTo(r, align)
	}
}

// findInside asks git for the commits that changed how often the words
// are in the files, then goes to the first of them.
func (a *App) findInside() {
	s := &a.search
	words := strings.TrimSpace(s.query)
	if words == "" || s.insideBusy {
		return
	}
	s.insideBusy = true
	a.Go(func() {
		in, err := a.repo.Changing(words)
		// And the commits that changed a file with the words in its path:
		// what a file went through is asked by its name.
		if err == nil {
			var touched map[string][]string
			if touched, err = a.repo.Touching(words); err == nil {
				for hash, files := range touched {
					for _, f := range files {
						if !slices.Contains(in[hash], f) {
							in[hash] = append(in[hash], f)
						}
					}
					if _, ok := in[hash]; !ok {
						in[hash] = nil
					}
				}
			}
		}
		a.Post(func() {
			s.insideBusy = false
			if err != nil {
				a.notice = a.saying(applog.Git, err)
				return
			}
			s.insideOf, s.insideHas = words, in
			a.findFrom(true, true)
		})
	})
}

// insideIn returns the words looked for in what the commits change, when
// the commit changes them in the file: what its row says, and what its
// diff shows found.
func (a *App) insideIn(hash, path string) string {
	s := &a.search
	if !s.inside || s.insideOf == "" || s.insideOf != strings.TrimSpace(s.query) || !slices.Contains(s.insideHas[hash], path) {
		return ""
	}
	return s.insideOf
}

// isFound reports whether the commit of a row is one the search found.
func (a *App) isFound(row int) bool {
	i := row - a.offset()
	return i >= 0 && i < len(a.search.match) && a.search.match[i]
}

// findFrom selects the commit found next after the one selected, or
// before it, around the ends; the selected one itself if it is found and
// stay is set, as when the words change.
func (a *App) findFrom(forward, stay bool) {
	hits := a.found()
	if len(hits) == 0 {
		return
	}
	at := a.chosen - a.offset()
	k, on := slices.BinarySearch(hits, at)
	switch {
	case on && stay:
	case forward && on:
		k++
	case !forward:
		k--
	}
	k = (k + len(hits)) % len(hits)
	a.reveal(a.commits[hits[k]].Hash)
	a.search.pop = true
}

// popTime is how long what the search went to swells for.
const popTime = 320 * time.Millisecond

// swell is how much what was found in a row swells now, from 0 to 1 and
// back: in the row the search went to, for a moment.
func (a *App) swell(c *ui.Context, row int) float32 {
	s := &a.search
	if row != a.chosen || !a.isFound(row) {
		return 0
	}
	if s.pop {
		s.pop, s.popAt = false, c.Now()
	}
	at := float64(c.Now().Sub(s.popAt)) / float64(popTime)
	if at < 0 || at >= 1 {
		return 0
	}
	c.AnimationFrame()
	return float32(math.Sin(math.Pi * at))
}

// found is a text of a commit the search found, with the words marked
// wherever it has them: only at its start, for a hash. The words are in
// lower case; without any it is the text as it is. The marks are black on
// yellow in every theme, as what is found is, and swell by so much.
func found(c *ui.Context, text, query string, start bool, swell float32) ui.Element {
	lower := strings.ToLower(text)
	if query == "" || len(lower) != len(text) || !strings.Contains(lower, query) || start && !strings.HasPrefix(lower, query) {
		return ui.Text(c, text)
	}
	mark := ui.Span{Background: ui.Hex("#ffd60a"), Color: ui.Hex("#000000"), Weight: 700, Radius: 4, PaddingX: 2 + 4*swell, PaddingY: 1 + 3*swell}
	var spans []ui.Span
	for at := 0; at < len(text); {
		i := strings.Index(lower[at:], query)
		if i < 0 || start && at+i > 0 {
			spans = append(spans, ui.Span{Text: text[at:]})
			break
		}
		if i > 0 {
			spans = append(spans, ui.Span{Text: text[at : at+i]})
		}
		at += i + len(query)
		mark.Text = text[at-len(query) : at]
		spans = append(spans, mark)
	}
	return ui.RichText(c, spans...)
}

// searchField is the search, at the end of the bar over the graph.
func (a *App) searchField(c *ui.Context) {
	t := c.Theme()
	s := &a.search
	if !a.sideFocus && c.Shortcut(ui.Cmd, ui.KeyF) {
		s.focus = true
	}
	hits := a.found()
	// While git looks in the changes, the button that asked for it says
	// so, where the eye is.
	if s.insideBusy {
	} else if a.searching() {
		at := 0
		if k, on := slices.BinarySearch(hits, a.chosen-a.offset()); on {
			at = k + 1
		}
		count := locales.SearchNone()
		switch {
		case at > 0:
			count = locales.SearchCount(strconv.Itoa(at), strconv.Itoa(len(hits)))
		case len(hits) > 0:
			count = locales.SearchFound(len(hits))
		}
		ui.Text(c, count).FontSize(fs(12)).TextColor(t.TextMuted).SingleLine()
		if unlessTip(c, ui.Button(c, "↑").Label(locales.SearchPrevious()), locales.SearchPrevious(), why(len(hits) == 0, locales.OffNoMatch())).Clicked() {
			a.later(func() { a.findFrom(false, false) })
		}
		if unlessTip(c, ui.Button(c, "↓").Label(locales.SearchNext()), locales.SearchNext(), why(len(hits) == 0, locales.OffNoMatch())).Clicked() {
			a.later(func() { a.findFrom(true, false) })
		}
	}
	// What becomes of what it did not find: it stands back, or is left
	// out. Two ways, side by side, as the graph's own two are.
	if twoWays(c.Key("search-mode"), &s.filter, false) {
		s.focus = true // the field keeps the keys: Escape is its own
		// The commit chosen stays in view, where the list has it.
		a.later(func() {
			a.list.Choose(a.listRow(a.chosen))
			a.scrollTo(a.chosen, ui.Center)
		})
	}
	// Where it looks: in what is said of the commits, or in what they
	// change, which git is asked for with Enter. A button that stays
	// down: on or off is plain to see.
	was := s.inside
	whereButton(c, &s.inside, s.insideBusy, true, locales.SearchOutside(), locales.SearchOutsideTooltip(), locales.SearchInsideTooltip())
	if s.inside != was {
		s.focus = true
		// Turned on with words typed, it looks for them: the user asked.
		if s.inside && strings.TrimSpace(s.query) != "" && s.insideOf != strings.TrimSpace(s.query) {
			a.later(a.findInside)
		}
	}
	hint, label := locales.SearchPlaceholder(), locales.SearchLabel()
	if s.inside {
		hint, label = locales.SearchInsidePlaceholder(), locales.SearchInsideTooltip()
	}
	// With a key: what shows before it comes and goes, and it keeps the focus.
	field := ui.SearchField(c.Key("search"), &s.query).Placeholder(hint).Label(label).
		Tooltip(label).Width(fs(240)).Shrink(1).MinWidth(fs(80))
	if s.focus {
		s.focus = false
		field.Focus()
	}
	switch {
	case s.inside && field.Submitted() && s.insideOf != strings.TrimSpace(s.query):
		a.later(a.findInside)
	case s.inside && field.Changed():
		// Nothing is found of what git was not asked.
	case field.Changed():
		a.later(func() { a.findFrom(true, true) })
	case field.Submitted():
		// Shift+Enter submits as Enter does: Shift, held, goes back.
		forward := c.Modifiers()&ui.Shift == 0
		a.later(func() { a.findFrom(forward, false) })
	}
}

// A finder is the search of a list that shows in place of the graph: as
// the graph's, it marks what it finds and goes from one to the next.
type finder struct {
	query string
	focus bool // the field takes the focus, in the frame to come
	// The row the search went to shows it: what it found there swells
	// for a moment, from popAt, which the frame after pop sets.
	pop   bool
	popAt time.Time
	// filter leaves out of the list the rows the search did not find;
	// shownAt is then the row chosen as the list has it, shownSet what the
	// app last told the list it was, and shownOn whether the list had the
	// rows found alone when last drawn.
	filter            bool
	shownAt, shownSet int
	shownOn           bool
}

// filtering reports whether the list shows the rows found alone.
func (f *finder) filtering() bool { return f.filter && f.words() != "" }

// listRow is the row of the list that a row is: itself, but its place
// among the rows found while they show alone, and -1 for one left out.
func (f *finder) listRow(hits []int, row int) int {
	if !f.filtering() {
		return row
	}
	if k, on := slices.BinarySearch(hits, row); on {
		return k
	}
	return -1
}

// goTo chooses a row in the list and brings it into view, when the list
// has it.
func (f *finder) goTo(list *ui.ListState, hits []int, row int) {
	if r := f.listRow(hits, row); r >= 0 {
		list.Choose(r)
		list.ScrollTo(r, ui.Center)
	}
}

// show has the list show its n rows, or the rows found alone while the
// search leaves the others out, with at the row chosen: it tells how
// many rows the list has, which row each of them is, and, asked once the
// list is built, whether the list chose another of its rows.
func (f *finder) show(list *ui.ListState, at *int, hits []int, n int) (rows int, real func(int) int, took func() bool) {
	list.Selected = at
	if !f.filtering() {
		f.shownOn = false
		return n, func(i int) int { return i }, func() bool { return false }
	}
	moved := false
	take := func() {
		if f.shownAt != f.shownSet && f.shownAt >= 0 && f.shownAt < len(hits) {
			*at, moved = hits[f.shownAt], true
		}
		f.shownSet = f.shownAt
	}
	if f.shownOn {
		take() // what the list chose since it was last drawn
	}
	f.shownAt = f.listRow(hits, *at)
	f.shownSet, f.shownOn = f.shownAt, true
	list.Selected = &f.shownAt
	return len(hits), func(i int) int { return hits[i] }, func() bool { take(); return moved }
}

// swell is how much what was found in a row swells now, from 0 to 1 and
// back: in the row chosen, for a moment after the search went to it.
func (f *finder) swell(c *ui.Context, chosen bool) float32 {
	if !chosen || f.words() == "" {
		return 0
	}
	if f.pop {
		f.pop, f.popAt = false, c.Now()
	}
	at := float64(c.Now().Sub(f.popAt)) / float64(popTime)
	if at < 0 || at >= 1 {
		return 0
	}
	c.AnimationFrame()
	return float32(math.Sin(math.Pi * at))
}

// words are what is typed, as it is looked for: in lower case.
func (f *finder) words() string { return strings.ToLower(strings.TrimSpace(f.query)) }

// has reports whether one of the texts has the words.
func has(words string, texts ...string) bool {
	for _, text := range texts {
		if strings.Contains(strings.ToLower(text), words) {
			return true
		}
	}
	return false
}

// finderField is the search of a list, at the end of the bar over it:
// find tells the rows that have the words, at is the row chosen, and to
// chooses another.
func (a *App) finderField(c *ui.Context, f *finder, key, hint string, find func() []int, at int, to func(row int)) {
	t := c.Theme()
	if c.Shortcut(ui.Cmd, ui.KeyF) {
		f.focus = true
	}
	// To the row found next after the one chosen, or before it, around
	// the ends; the chosen one itself if it is found and stay is set.
	step := func(forward, stay bool) {
		hits := find()
		if len(hits) == 0 {
			return
		}
		k, on := slices.BinarySearch(hits, at)
		switch {
		case on && stay:
		case forward && on:
			k++
		case !forward:
			k--
		}
		to(hits[(k+len(hits))%len(hits)])
		f.pop = true
	}
	if f.words() != "" {
		hits := find()
		count := locales.FindNone()
		if k, on := slices.BinarySearch(hits, at); on {
			count = locales.SearchCount(strconv.Itoa(k+1), strconv.Itoa(len(hits)))
		} else if len(hits) > 0 {
			count = locales.SearchFound(len(hits))
		}
		ui.Text(c, count).FontSize(fs(12)).TextColor(t.TextMuted).SingleLine().Shrink(0)
		if unlessTip(c, ui.Button(c, "↑").Label(locales.SearchPrevious()).Shrink(0), locales.SearchPrevious(), why(len(hits) == 0, locales.OffNoMatch())).Clicked() {
			a.later(func() { step(false, false) })
		}
		if unlessTip(c, ui.Button(c, "↓").Label(locales.SearchNext()).Shrink(0), locales.SearchNext(), why(len(hits) == 0, locales.OffNoMatch())).Clicked() {
			a.later(func() { step(true, false) })
		}
	}
	// What becomes of the rows it did not find: they stay, or are left
	// out, as in the graph.
	if twoWays(c.Key(key+"-mode"), &f.filter, false) {
		f.focus = true
		a.later(func() { to(at) })
	}
	field := ui.SearchField(c.Key(key), &f.query).Placeholder(hint).Label(hint).Width(fs(240)).Shrink(1).MinWidth(fs(80))
	if f.focus {
		f.focus = false
		field.Focus()
	}
	switch {
	case field.Changed():
		a.later(func() { step(true, true) })
	case field.Submitted():
		forward := c.Modifiers()&ui.Shift == 0
		a.later(func() { step(forward, false) })
	}
}

// twoWays is the choice between the search that leaves all the rows and
// the one that leaves out those it did not find. It reports a change.
func twoWays(c *ui.Context, filter *bool, fill bool) bool {
	mode := 0
	if *filter {
		mode = 1
	}
	// Their pictures, as the two ways the graph runs: a glass to look
	// through, and a funnel that lets through what is found. What each
	// is, and does, is told when the pointer rests on it.
	changed := chooseOf(c, &mode, locales.SearchMode(), fill, func(i int, on bool, ink ui.Color) {
		mark, name, says := iconFind, locales.SearchModeFind(), locales.SearchModeFindTooltip()
		if i == 1 {
			mark, name, says = iconFunnel, locales.SearchModeFilter(), locales.SearchModeFilterTooltip()
		}
		ui.Icon(c, mark).FontSize(fs(15)).TextColor(ink).Label(name).Tooltip(says)
	})
	*filter = mode == 1
	return changed
}

// chooseWords is a choice among ways told by a word each, the one chosen
// filled and its word bold, as in every such choice of the app. It
// reports a change.
func chooseWords(c *ui.Context, mode *int, label string, words ...string) bool {
	return chooseWordsTip(c, mode, label, "", words...)
}

// chooseWordsTip is chooseWords with a tip under the pointer that rests
// on any of the words, when there is one.
func chooseWordsTip(c *ui.Context, mode *int, label, tip string, words ...string) bool {
	return chooseAmongTip(c, mode, len(words), label, tip, false, func(i int, on bool, ink ui.Color) {
		// Each has the room of its word in bold whether it is chosen or
		// not: the others do not move as the choice does.
		ui.Box(c).Children(func() {
			ui.Text(c, words[i]).Bold().SingleLine().Opacity(0).PassThrough()
			word := ui.Text(c.Key("word"), words[i]).TextColor(ink).SingleLine().TextAlign(ui.Center).
				Absolute().Top(0).Bottom(0).Left(0).Right(0)
			if on {
				word.Bold()
			}
		})
	})
}

// chooseOf is a choice between two ways: chooseAmong, of two.
func chooseOf(c *ui.Context, mode *int, label string, fill bool, seg func(i int, on bool, ink ui.Color)) bool {
	return chooseAmong(c, mode, 2, label, fill, seg)
}

// chooseAmong is a choice among n ways, in a segmented control as the
// toolkit's own, the one chosen filled: seg draws what is in each, in
// the color it is given. fill has them share the room they are given.
// It reports a change.
func chooseAmong(c *ui.Context, mode *int, n int, label string, fill bool, seg func(i int, on bool, ink ui.Color)) bool {
	return chooseAmongTip(c, mode, n, label, "", fill, seg)
}

// chooseAmongTip is chooseAmong with a tip on each of the ways, when
// there is one.
func chooseAmongTip(c *ui.Context, mode *int, n int, label, tip string, fill bool, seg func(i int, on bool, ink ui.Color)) bool {
	t := c.Theme()
	parts := ui.SegmentedBase(c, mode, n)
	track := parts.Track
	if fill {
		track.Grow(1).Basis(0)
	}
	track.AlignItems(ui.Stretch).Padding(t.Space(0.5)).Gap(t.Space(0.5)).Radius(t.Radius).Background(t.Surface).Border(1, t.Border).
		Label(label).Shrink(0)
	track.Children(func() {
		for i := range n {
			on := i == *mode
			part := parts.Segment(i).Padding(t.Space(1), t.Space(2.5)).Radius(max(t.Radius-t.Space(0.5), 0)).Center().Cursor(ui.CursorPointer)
			if fill {
				part.Grow(1).Basis(0) // they share the room they are given
			}
			if tip != "" {
				part.Tooltip(tip)
			}
			ink := t.Text
			switch {
			case on:
				ink = t.AccentText
				part.Background(t.Accent)
			case part.Hovered():
				part.Background(t.SurfaceHover)
			}
			part.Children(func() { seg(i, on, ink) })
		}
	})
	return track.Changed()
}

// whereButton says where a search looks, with a picture of it: what
// things are called, which off is the word for, or, pressed and filled,
// what they change. Its picture turns while git looks, busy. small, it
// is its picture alone, its words told when the pointer rests on it.
func whereButton(c *ui.Context, inside *bool, busy, small bool, off, offTip, onTip string) ui.Element {
	t := c.Theme()
	in := ui.Toggle(c, inside, "").Label(locales.SearchInside()).Gap(5).Shrink(0)
	mark, word, tip, ink := iconMessage, off, offTip, t.Text
	if *inside {
		mark, word, tip, ink = iconChanges, locales.SearchInside(), onTip, t.AccentText
		in.Background(t.Accent).BorderColor(t.Accent)
	}
	if small {
		tip = word + ": " + tip
	}
	if busy {
		tip = locales.SearchInsideBusy()
	}
	in.Tooltip(tip).Children(func() {
		// Its picture turns while git looks: it is what was pressed.
		if busy {
			turning(c, ink)
		} else {
			ui.Icon(c, mark).FontSize(fs(14)).TextColor(ink)
		}
		if small {
			return
		}
		// As wide as the longer of its two words, whichever shows: the
		// button keeps its width, and what is beside it its place.
		ui.Column(c).Shrink(0).Children(func() {
			shown := ui.Text(c, word).TextColor(ink).SingleLine()
			if *inside {
				shown.Bold()
			}
			// Each as it shows when it does: the one of what is on, bold.
			ui.Text(c, off).SingleLine().Height(0).Opacity(0).Clip()
			ui.Text(c, locales.SearchInside()).Bold().SingleLine().Height(0).Opacity(0).Clip()
		})
	})
	return in
}
