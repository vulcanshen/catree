package app

import (
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/internal/theme"
	"github.com/vulcanshen/catree/locales"
)

// A search is that of the graph: the commits whose message, author or
// hash have what was typed.
type search struct {
	query string
	focus bool // the field takes the focus, in the frame to come
	back  bool // Shift+Enter was pressed in the field: to the one before
	// The commits found, in the graph's order, and whether each commit
	// is one, for what was typed over so many commits.
	hits  []int
	match []bool
	of    string
	among int
}

// matches reports whether a commit has the words, which are in lower
// case: in its subject or its author, or at the start of its hash.
func matches(c *git.Commit, query string) bool {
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
		if matches(&a.commits[i], query) {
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
}

// found is a text of a commit the search found, with the words marked
// wherever it has them: only at its start, for a hash. The words are in
// lower case; without any it is the text as it is.
func found(c *ui.Context, text, query string, start bool) ui.Element {
	lower := strings.ToLower(text)
	if query == "" || len(lower) != len(text) || !strings.Contains(lower, query) || start && !strings.HasPrefix(lower, query) {
		return ui.Text(c, text)
	}
	t := c.Theme()
	mark := theme.Mix(t.Background, t.Warning, 0.55)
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
		spans = append(spans, ui.Span{Text: text[at-len(query) : at], Background: mark, Color: t.Text})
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
		if ui.Button(c, "↑").Label(locales.SearchPrevious()).Tooltip(locales.SearchPrevious()).Disabled(len(hits) == 0).Clicked() {
			a.later(func() { a.findFrom(false, false) })
		}
		if ui.Button(c, "↓").Label(locales.SearchNext()).Tooltip(locales.SearchNext()).Disabled(len(hits) == 0).Clicked() {
			a.later(func() { a.findFrom(true, false) })
		}
	}
	// With a key: what shows before it comes and goes, and it keeps the focus.
	field := ui.SearchField(c.Key("search"), &s.query).Placeholder(locales.SearchPlaceholder()).Label(locales.SearchLabel()).
		Tooltip(locales.SearchLabel()).Width(fs(240))
	if s.focus {
		s.focus = false
		field.Focus()
	}
	// Shift+Enter comes to the field as an Enter of its own, which goes
	// forward: it is taken before the field has it.
	field.OnTextKey(func(k ui.TextKey) bool {
		s.back = k.Key == ui.KeyEnter && k.Mods == ui.Shift
		return s.back
	})
	back := s.back || field.Shortcut(ui.Shift, ui.KeyEnter)
	s.back = false
	switch {
	case field.Changed():
		a.later(func() { a.findFrom(true, true) })
	case back:
		a.later(func() { a.findFrom(false, false) })
	case field.Submitted():
		a.later(func() { a.findFrom(true, false) })
	}
}
