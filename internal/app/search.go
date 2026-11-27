package app

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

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
	if query == s.of && len(a.commits) == s.among {
		return s.hits
	}
	s.of, s.among, s.hits, s.match = query, len(a.commits), nil, nil
	if query == "" {
		return nil
	}
	s.match = make([]bool, len(a.commits))
	for i := range a.commits {
		if matches(&a.commits[i], a.refsAt[a.commits[i].Hash], query) {
			s.match[i] = true
			s.hits = append(s.hits, i)
		}
	}
	return s.hits
}

// searching reports whether the graph shows what a search found.
func (a *App) searching() bool { return strings.TrimSpace(a.search.query) != "" }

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
	if c.Shortcut(ui.Cmd, ui.KeyF) {
		s.focus = true
	}
	hits := a.found()
	if a.searching() {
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
		if unless(ui.Button(c, "↑").Label(locales.SearchPrevious()).Tooltip(locales.SearchPrevious()), why(len(hits) == 0, locales.OffNoMatch())).Clicked() {
			a.later(func() { a.findFrom(false, false) })
		}
		if unless(ui.Button(c, "↓").Label(locales.SearchNext()).Tooltip(locales.SearchNext()), why(len(hits) == 0, locales.OffNoMatch())).Clicked() {
			a.later(func() { a.findFrom(true, false) })
		}
	}
	// With a key: what shows before it comes and goes, and it keeps the focus.
	field := ui.SearchField(c.Key("search"), &s.query).Placeholder(locales.SearchPlaceholder()).Label(locales.SearchLabel()).
		Tooltip(locales.SearchLabel()).Width(fs(240)).Shrink(1).MinWidth(fs(80))
	if s.focus {
		s.focus = false
		field.Focus()
	}
	switch {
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
		if unless(ui.Button(c, "↑").Label(locales.SearchPrevious()).Tooltip(locales.SearchPrevious()), why(len(hits) == 0, locales.OffNoMatch())).Shrink(0).Clicked() {
			a.later(func() { step(false, false) })
		}
		if unless(ui.Button(c, "↓").Label(locales.SearchNext()).Tooltip(locales.SearchNext()), why(len(hits) == 0, locales.OffNoMatch())).Shrink(0).Clicked() {
			a.later(func() { step(true, false) })
		}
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
