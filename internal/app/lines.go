package app

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/vulcanshen/catree/internal/forge"
	"github.com/vulcanshen/catree/internal/theme"
	"github.com/vulcanshen/catree/locales"
)

// A lineAt is where the user writes on what a request changes: a line of
// a file, as the request leaves it or, with old, as it was; and, in
// answer to what was written there, the talk it joins. On several lines,
// from is the first of them and line the last.
type lineAt struct {
	path   string
	line   int // from 1
	from   int // 0 on one line
	old    bool
	thread string
	draft  int // from 1: the one kept that is being written again, 0 for none
}

// A lineDraft is something written on lines of a file of the request,
// kept to be sent with the others: where it shows, and where the host
// is told it is.
type lineDraft struct {
	path string
	line int // from 1: the last of its lines
	from int
	old  bool
	at   forge.Place
	body string
	ai   bool // a model wrote it, and the user has not written it again
	// head is the commit the request was at when it was written, whose
	// lines its numbers are of: it is sent on that one.
	head string
}

// talkIn tells how a talk is in what was written on the lines of a
// request: what is said in it, whether it is settled, whether its lines
// have changed since, and which of what it suggests is made so.
func talkIn(lines []forge.LineComment, thread string) string {
	var as strings.Builder
	bit := func(on bool) {
		if on {
			as.WriteByte('1')
		} else {
			as.WriteByte('0')
		}
	}
	for _, c := range lines {
		if c.Thread != thread {
			continue
		}
		bit(c.Resolved)
		bit(c.Outdated)
		as.WriteString(strconv.Itoa(len(c.Body)))
		for _, s := range c.Suggestions {
			bit(s.Applied)
			bit(s.Able)
		}
		as.WriteByte('|')
	}
	return as.String()
}

// told takes what is written on the lines of the request as the host
// has it now. What the host refused of a talk is said until the talk is
// no more as it was then: read again as it was, it may not have been
// seen yet.
func (v *viewing) told(lines []forge.LineComment) {
	for thread := range v.refused {
		if talkIn(v.lines, thread) != talkIn(lines, thread) {
			delete(v.refused, thread)
		}
	}
	v.lines = lines
	// What was asked about is named by where it was among them: it may
	// be another's place now.
	if !v.applying {
		v.applyAt = ""
	}
}

// loadLines reads what was written on the lines of the request shown.
func (a *App) loadLines(v *viewing) {
	acc := a.Accounts
	if acc == nil || acc.LineComments == nil {
		return
	}
	repo, number := a.forge, v.pull.Number
	a.Go(func() {
		lines, err := acc.LineComments(repo, number)
		a.Post(func() {
			if a.viewing == v && err == nil {
				v.told(lines)
			}
		})
	})
}

// keptOn counts what is kept to be sent on the lines of a file of the
// request.
func (v *viewing) keptOn(path string) int {
	n := 0
	for _, k := range v.drafts {
		if k.path == path {
			n++
		}
	}
	return n
}

// linesOn counts what was written on the lines of a file of the request.
func (v *viewing) linesOn(path string) int {
	n := 0
	for _, c := range v.lines {
		if c.Path == path && c.Line > 0 && !c.Outdated {
			n++
		}
	}
	return n
}

// across tells the line of the other side a line stands for, from 0, and
// whether it has one: a line of a change has none.
func across(hunks []editor.DiffHunk, line int, old bool) (int, bool) {
	by := 0
	for _, h := range hunks {
		start, end := h.NewStart, h.NewEnd
		if old {
			start, end = h.OldStart, h.OldEnd
		}
		if line < start {
			break
		}
		if line < end {
			return 0, false
		}
		grew := (h.NewEnd - h.NewStart) - (h.OldEnd - h.OldStart)
		if old {
			by += grew
		} else {
			by -= grew
		}
	}
	return line + by, true
}

// The sizes of what shows under a line, at the text's own size.
func noteWrite() float32 { return fs(150) } // where an answer is written, with the way to read it over it and its buttons under
func noteTalk() float32  { return fs(220) } // the most of a talk that shows without scrolling

// noteHigh is about how high what somebody wrote shows: its lines are
// counted as they would wrap in a diff of the usual width.
func noteHigh(c forge.LineComment) float32 {
	rows := 0
	for _, line := range strings.Split(strings.TrimSpace(c.Body), "\n") {
		rows += 1 + utf8.RuneCountInString(line)/64
	}
	return fs(30) + float32(rows)*fs(20)
}

// annotate puts what was written on the lines of the file shown under
// them, when the file is one of the request in the panel, and lets the
// user write there.
func (a *App) annotate() {
	d, v := a.diff, a.viewing
	if d == nil {
		return
	}
	acc := a.Accounts
	if v == nil || v.detail == nil || a.open == nil || a.openPull != v.pull.Number || acc == nil || acc.LineComments == nil {
		d.Annotations, d.RenderAnnotation, d.OnGutterButton, d.LineSelection, d.OnLineSelection = nil, nil, nil, false, nil
		return
	}
	path := a.open.path
	var notes []editor.DiffAnnotation
	seen := map[string]int{}
	writing := v.at != nil && v.at.path == path
	firsts := map[string]forge.LineComment{}
	for n, c := range v.lines {
		// What was written on a line that has changed since is not of
		// this diff: it shows with what was written on the request.
		if c.Path != path || c.Line <= 0 || c.Outdated {
			continue
		}
		i, ok := seen[c.Thread]
		if !ok {
			side := editor.DiffNew
			if c.Old {
				side = editor.DiffOld
			}
			i = len(notes)
			seen[c.Thread], firsts[c.Thread] = i, c
			notes = append(notes, editor.DiffAnnotation{Side: side, Line: c.Line - 1, Key: "talk " + c.Thread})
		}
		notes[i].Height += a.saidHigh(&c)
		if a.offered(v, &c) {
			notes[i].Height += fs(44)
			if strings.HasPrefix(v.applyAt, strconv.Itoa(n)+"/") {
				notes[i].Height += fs(38) // what it does, over the buttons
			}
		}
	}
	for i := range notes {
		thread := strings.TrimPrefix(notes[i].Key.(string), "talk ")
		if firsts[thread].Resolved && !v.unfolded[thread] {
			notes[i].Height = fs(46) // settled: a line that says so
			continue
		}
		notes[i].Height = min(notes[i].Height, noteTalk()) + fs(20)
		if firsts[thread].From > 0 {
			notes[i].Height += fs(18)
		}
		if writing && v.at.thread == thread {
			notes[i].Height += noteWrite()
			if v.lineErr != "" {
				notes[i].Height += fs(40) // what the host says of it, on two lines at most
			}
		} else if acc.SayOnLine != nil {
			notes[i].Height += fs(34)
		}
		if v.refused[thread] != "" {
			notes[i].Height += fs(40)
		}
	}
	if writing && v.at.thread == "" {
		side := editor.DiffNew
		if v.at.old {
			side = editor.DiffOld
		}
		// Over where it is written: the lines it is on, or how to take more.
		high := noteWrite() + fs(20) + fs(18)
		if v.lineErr != "" {
			high += fs(40) // what the host says of it, on two lines at most
		}
		notes = append(notes, editor.DiffAnnotation{Side: side, Line: v.at.line - 1, Height: high, Key: "write"})
	}
	for i, k := range v.drafts {
		if k.path != path || writing && v.at.draft == i+1 {
			continue // being written again, it shows where it is written
		}
		side := editor.DiffNew
		if k.old {
			side = editor.DiffOld
		}
		high := noteHigh(forge.LineComment{Body: k.body}) + fs(64)
		notes = append(notes, editor.DiffAnnotation{Side: side, Line: k.line - 1, Height: min(high, noteTalk()), Key: "draft " + strconv.Itoa(i)})
	}
	d.Annotations, d.RenderAnnotation = notes, a.lineNote
	d.OnGutterButton, d.LineSelection, d.OnLineSelection = nil, false, nil
	if acc.SayOnLine != nil && v.detail.State == "open" {
		// The numbers of the lines take the lines to write on together:
		// one clicked, then the button of the gutter on another, or
		// several taken with Shift and the button on any of them. What
		// was taken is kept apart from what the view shows taken: the
		// press that reaches the button may take its own line first.
		d.LineSelection = true
		d.OnLineSelection = func(r editor.DiffLineRange) {
			one := r.Start == r.End
			if one && v.taken != nil && v.takenIn == path && v.taken.Side == r.Side && v.taken.Start < v.taken.End && r.Start >= v.taken.Start && r.Start <= v.taken.End {
				return // a line of those taken: they stay taken
			}
			v.taken, v.takenIn = &r, path
		}
		d.OnGutterButton = func(r editor.DiffLineRange) {
			if v.lineBusy {
				return // what is being sent stays as it is, and so do the lines taken
			}
			// While the user writes on a line, the button of another line
			// of its side takes the lines between too: what is written
			// stays, on more lines. The button is what the pointer finds
			// there, and so what is pressed.
			if at := v.at; at != nil && at.thread == "" && at.path == path && at.old == (r.Side == editor.DiffOld) && r.End+1 != at.line {
				lo, hi := min(at.line, r.End+1), max(at.line, r.End+1)
				if at.from > 0 {
					lo = min(lo, at.from)
				}
				at.from, at.line = lo, hi
				v.taken = nil
				d.SetSelectedLines(editor.DiffLineRange{}, false)
				return
			}
			from, last := 0, r.End
			if t := v.taken; t != nil && v.takenIn == path && t.Side == r.Side {
				if lo, hi := min(t.Start, r.End), max(t.End, r.End); lo < hi {
					from, last = lo+1, hi
				}
			}
			v.taken = nil
			d.SetSelectedLines(editor.DiffLineRange{}, false)
			a.writeOnLine(v, path, last+1, r.Side == editor.DiffOld, from)
		}
	}
}

// writeOnLine opens where the user writes on a line: in answer to what
// was written there, when something was; or, with from, on the lines
// from that one to it, which is a talk of its own.
func (a *App) writeOnLine(v *viewing, path string, line int, old bool, from int) {
	if v.lineBusy {
		return // what is being sent is still what is written
	}
	// What is being written goes along to where it is asked for now: it
	// is not given up for another place.
	in := newWriter("")
	if v.writing() {
		// A change suggested is of the lines it was made from: it stays.
		if strings.Contains(v.lineIn.text(), "```suggestion") {
			return
		}
		in = v.lineIn
	}
	at := &lineAt{path: path, line: line, old: old, from: from}
	for _, c := range v.lines {
		if from == 0 && c.Path == path && c.Line == line && c.Old == old && !c.Outdated {
			at.thread = c.Thread
			break
		}
	}
	if at.thread != "" {
		v.unfold(at.thread, true) // answered, a settled talk shows
	}
	v.at, v.lineIn, v.lineErr, v.lineRead, v.lineWas = at, in, "", false, ""
}

// writing reports whether something is written on a line that is not
// what was there when it was opened: what the user would lose.
func (v *viewing) writing() bool {
	return v.at != nil && v.lineIn != nil && strings.TrimSpace(v.lineIn.text()) != strings.TrimSpace(v.lineWas)
}

// lineNote is what shows under a line: what was written there, and where
// the user writes.
func (a *App) lineNote(c *ui.Context, note editor.DiffAnnotation) {
	v := a.viewing
	if v == nil {
		return
	}
	t := c.Theme()
	key, _ := note.Key.(string)
	thread := strings.TrimPrefix(key, "talk ")
	if key == "write" {
		thread = ""
	}
	if rest, ok := strings.CutPrefix(key, "draft "); ok {
		if i, err := strconv.Atoi(rest); err == nil && i < len(v.drafts) {
			a.draftNote(c, key, i)
		}
		return
	}
	// The first of the talk tells where it is, and whether it is settled.
	var first *forge.LineComment
	count := 0
	for i := range v.lines {
		if thread != "" && v.lines[i].Thread == thread {
			if first == nil {
				first = &v.lines[i]
			}
			count++
		}
	}
	settled := first != nil && first.Resolved
	if settled && !v.unfolded[thread] {
		// Settled, it is a line that says so until it is asked for.
		ui.Row(c.Key(key)).Fill().Padding(6, 12).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "✓").TextColor(t.Success)
			ui.Text(c, locales.ReviewResolved(strconv.Itoa(count))).FontSize(fs(12)).TextColor(t.TextMuted).Shrink(1).SingleLine()
			if ui.Button(c, locales.ReviewShow()).Clicked() {
				a.later(func() { v.unfold(thread, true) })
			}
		})
		return
	}
	ui.Column(c.Key(key)).Fill().Padding(6, 12).Children(func() {
		ui.Column(c).Fill().Padding(8, 10).Gap(6).Radius(6).Background(theme.Mix(t.Background, t.Text, 0.05)).Children(func() {
			// On several lines, which ones.
			from, to := 0, 0
			if first != nil {
				from, to = first.From, first.Line
			} else if v.at != nil && key == "write" {
				from, to = v.at.from, v.at.line
			}
			ui.Row(c).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
				switch {
				case from > 0:
					ui.Text(c, locales.ReviewLines(strconv.Itoa(from), strconv.Itoa(to))).FontSize(fs(11)).TextColor(t.TextMuted).Shrink(1).SingleLine()
				case key == "write":
					// On one line so far: how it is put on several.
					ui.Text(c, locales.ReviewLinesHint()).FontSize(fs(11)).TextColor(t.TextMuted).Shrink(1).SingleLine()
				}
				// The lines as they are, to be written as they should be:
				// of what the request brings, which is what can change.
				if key == "write" && v.at != nil && !v.at.old {
					ui.Spacer(c)
					said := locales.ReviewSuggestTooltip()
					link := ui.Text(c, locales.ReviewSuggest()).FontSize(fs(11)).TextColor(a.look.ui.Accent).Shrink(0).SingleLine().
						Role(ui.RoleButton).Label(locales.ReviewSuggest()).Tooltip(said).Cursor(ui.CursorPointer)
					if link.Hovered() {
						link.Underline()
					}
					if link.Clicked() {
						a.later(func() { a.suggest(v) })
					}
				}
			})
			var at *forge.LineComment
			if thread != "" {
				ui.Scroll(c.Key("said")).Grow(1).Shrink(1).Basis(0).FillWidth().Children(func() {
					ui.Column(c).Gap(8).FillWidth().Children(func() {
						n := 0
						for i := range v.lines {
							m := &v.lines[i]
							if m.Thread != thread {
								continue
							}
							if at == nil {
								at = m
							}
							a.lineSaid(c.Key(n), v, i)
							n++
						}
					})
				})
			}
			writing := v.at != nil && v.at.thread == thread && (thread != "" || key == "write")
			switch {
			case writing:
				a.writerView(c, "line-in", v.lineIn, locales.ReviewSay(), v.lineBusy, fs(64), &v.lineRead)
				if v.lineErr != "" {
					ui.Text(c, v.lineErr).FontSize(fs(12)).TextColor(t.Danger).Selectable().MaxLines(2)
				}
				ui.Row(c).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
					// What starts a talk of its own is kept to be sent with
					// the others, or sent at once: kept first, for what is
					// sent cannot be taken back. Once something is kept, or
					// when it is something kept written again, it is kept
					// and no more: one press must not send a part of a
					// review. An answer goes where it answers, at once.
					empty := why(strings.TrimSpace(v.lineIn.text()) == "", locales.OffEmpty())
					keeps := key == "write" && a.Accounts.Review != nil
					if keeps {
						keep := locales.ReviewAddToReview()
						if v.at.draft > 0 {
							keep = locales.ReviewDraftSave()
						}
						if unless(c, ui.PrimaryButton(c, keep).Tooltip(locales.ReviewAddToReviewTooltip()), either(empty, why(v.lineBusy || v.submitting && v.at.draft > 0, locales.OffBusy()))).Clicked() {
							a.later(func() { a.keepOnLine(v) })
						}
					}
					switch {
					case v.lineBusy:
						busyButton(c, "line-sending", locales.ReviewSending())
					case !keeps:
						if unless(c, ui.PrimaryButton(c, locales.ReviewComment()), empty).Clicked() {
							a.later(func() { a.sayOnLine(v) })
						}
					case len(v.drafts) == 0:
						if unless(c, ui.Button(c, locales.ReviewCommentNow()).Tooltip(locales.ReviewCommentNowTooltip()), empty).Clicked() {
							a.later(func() { a.sayOnLine(v) })
						}
					}
					if unless(c, ui.Button(c, locales.DialogCancel()), why(v.lineBusy, locales.OffBusy())).Clicked() {
						a.later(func() { v.at, v.lineErr = nil, "" })
					}
				})
			case at != nil && a.Accounts.SayOnLine != nil && v.detail.State == "open":
				ui.Row(c).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
					if unless(c, ui.Button(c, locales.ReviewReply()), why(v.lineBusy, locales.OffBusy())).Clicked() {
						path, line, old := at.Path, at.Line, at.Old
						a.later(func() { a.writeOnLine(v, path, line, old, 0) })
					}
					// Settled, or not after all, by who reads it.
					if a.Accounts.Resolve != nil {
						name := locales.ReviewResolve()
						if settled {
							name = locales.ReviewUnresolve()
						}
						if v.settling == thread {
							busyButton(c, "settling", locales.ReviewSending())
						} else if unless(c, ui.Button(c, name), why(v.settling != "", locales.OffBusy())).Clicked() {
							a.later(func() { a.settle(v, thread, !settled) })
						}
					}
					if settled {
						ui.Spacer(c)
						if ui.Button(c, locales.ReviewHide()).Clicked() {
							a.later(func() { v.unfold(thread, false) })
						}
					}
				})
			}
			if thread != "" && v.refused[thread] != "" {
				ui.Text(c, v.refused[thread]).FontSize(fs(12)).TextColor(t.Danger).Selectable().MaxLines(2)
			}
		})
	})
}

// offered tells whether what somebody wrote shows what it suggests under
// it: to be made so from here, or made so already.
func (a *App) offered(v *viewing, m *forge.LineComment) bool {
	if a.Accounts == nil || a.Accounts.Apply == nil || v.detail == nil || v.detail.State != "open" {
		return false
	}
	return slices.ContainsFunc(m.Suggestions, func(s forge.Suggestion) bool { return s.Applied || s.Able })
}

// lineSaid is one thing somebody wrote on a line, the one of that number
// of those of the request: who, when, and what; and, of the lines it
// would have otherwise, the way to make them so.
func (a *App) lineSaid(cc *ui.Context, v *viewing, i int) {
	m := &v.lines[i]
	t := cc.Theme()
	ui.Column(cc).Gap(2).FillWidth().Children(func() {
		ui.Row(cc).Gap(6).AlignItems(ui.Center).FillWidth().Children(func() {
			a.face(cc, m.Author, a.accountKey(m.Author), a.pictureOf(forge.Pull{Author: m.Author, Avatar: m.Avatar}), fs(16))
			ui.Text(cc, m.Author).Bold().Shrink(1).SingleLine()
			ui.Spacer(cc)
			if !m.When.IsZero() {
				ui.Text(cc, m.When.Local().Format("2006-01-02 15:04")).FontSize(fs(11)).TextColor(t.TextMuted).Shrink(0)
			}
		})
		// What it suggests of the lines shows as what it is, the lines as
		// they are over the lines as they would be, and not as the code
		// between fences the host keeps it as.
		parts := suggestionParts(m.Body)
		n := 0
		for k, part := range parts {
			if !part.block {
				if strings.TrimSpace(part.text) != "" {
					a.prose(cc.Key("said "+strconv.Itoa(k)), part.text)
				}
				continue
			}
			a.suggestion(cc.Key("suggested "+strconv.Itoa(n)), v, i, n, part.lines)
			n++
		}
		for ; n < len(m.Suggestions); n++ {
			a.suggestion(cc.Key("suggested "+strconv.Itoa(n)), v, i, n, m.Suggestions[n].Lines)
		}
	})
}

// A saidPart is a part of what somebody wrote on a line: words, or, with
// block, lines suggested in place of those written on.
type saidPart struct {
	text  string
	lines []string
	block bool
}

// suggestionParts parts what somebody wrote into its words and what it
// suggests of the lines, which the hosts keep between fences.
func suggestionParts(body string) []saidPart {
	var parts []saidPart
	var text, lines []string
	fence := ""
	for _, line := range strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n") {
		mark := strings.TrimSpace(line)
		switch {
		case fence == "":
			ticks := mark[:len(mark)-len(strings.TrimLeft(mark, "`"))]
			if len(ticks) >= 3 && strings.HasPrefix(mark[len(ticks):], "suggestion") {
				parts = append(parts, saidPart{text: strings.Join(text, "\n")})
				fence, text, lines = ticks, nil, nil
			} else {
				text = append(text, line)
			}
		case mark == fence:
			fence = ""
			parts = append(parts, saidPart{lines: lines, block: true})
		default:
			lines = append(lines, line)
		}
	}
	if fence != "" {
		// Never closed: as it was written.
		text = append(append(text, fence+"suggestion"), lines...)
	}
	return append(parts, saidPart{text: strings.Join(text, "\n")})
}

// thereNow are the lines a suggestion would replace, as the file shown
// has them, nil when it shows them not: made already, they are what was
// suggested.
func (a *App) thereNow(m *forge.LineComment, s forge.Suggestion) []string {
	if s.From < 1 || s.Applied || m.Outdated || m.Old || a.open == nil || a.open.path != m.Path || a.diff == nil || a.diff.New == nil {
		return nil
	}
	file := strings.Split(a.diff.New.String(), "\n")
	if s.To > len(file) || s.From > s.To {
		return nil
	}
	return file[s.From-1 : s.To]
}

// asSuggested tells whether the file shown has already what a suggestion
// would put there: it changes nothing, or it was made. GitHub, which
// keeps a suggestion in what was written and nowhere else, does not tell
// that one was made, and what was made in place of fewer lines, or of
// more, is found where it starts.
func (a *App) asSuggested(m *forge.LineComment, s forge.Suggestion, lines []string) bool {
	now := a.thereNow(m, s)
	if now == nil {
		return false
	}
	if slices.Equal(now, lines) {
		return true
	}
	file := strings.Split(a.diff.New.String(), "\n")
	return s.ID == "" && len(lines) > 0 && s.From-1+len(lines) <= len(file) && slices.Equal(file[s.From-1:s.From-1+len(lines)], lines)
}

// saidHigh is about how high what somebody wrote shows: its words, and
// each thing it suggests in its box.
func (a *App) saidHigh(m *forge.LineComment) float32 {
	var words []string
	high, n := float32(0), 0
	for _, part := range suggestionParts(m.Body) {
		if !part.block {
			words = append(words, part.text)
			continue
		}
		lines := part.lines
		var s forge.Suggestion
		if n < len(m.Suggestions) {
			s = m.Suggestions[n]
			lines = s.Lines
		}
		n++
		rows := 1 // that it changes nothing, or takes the lines away
		if !a.asSuggested(m, s, lines) {
			rows = max(len(a.thereNow(m, s))+len(lines), 1)
		}
		high += fs(30) + float32(rows)*fs(18)
	}
	for ; n < len(m.Suggestions); n++ {
		s := m.Suggestions[n]
		high += fs(30) + float32(max(len(a.thereNow(m, s))+len(s.Lines), 1))*fs(18)
	}
	return high + noteHigh(forge.LineComment{Body: strings.TrimSpace(strings.Join(words, "\n"))})
}

// suggestion is what the comment of that number suggests of its lines,
// the nth it does: the lines as they are, when the file shown has them,
// over what they would be; and the way to make them so.
func (a *App) suggestion(cc *ui.Context, v *viewing, i, n int, lines []string) {
	m := &v.lines[i]
	t := cc.Theme()
	var s forge.Suggestion
	if n < len(m.Suggestions) {
		s = m.Suggestions[n]
		lines = s.Lines
	}
	now := a.thereNow(m, s)
	row := func(key, mark, line string, color ui.Color) {
		ui.Text(cc.Key(key), mark+" "+strings.ReplaceAll(line, "\t", "    ")).Font(mono()).FontSize(fs(12)).TextColor(color).
			Background(theme.Mix(t.Background, color, 0.10)).Padding(1, 8).FillWidth().SingleLine().Selectable()
	}
	same := a.asSuggested(m, s, lines)
	id := strconv.Itoa(i) + "/" + strconv.Itoa(n)
	ui.Column(cc).FillWidth().Radius(6).Border(1, t.Border).Clip().Children(func() {
		ui.Row(cc).Gap(8).AlignItems(ui.Center).FillWidth().Padding(4, 8).Children(func() {
			ui.Text(cc, locales.ReviewSuggested()).FontSize(fs(11)).TextColor(t.TextMuted)
			ui.Spacer(cc)
			if s.Applied {
				chip(cc, locales.ReviewApplied(), t.Success)
			}
		})
		if same {
			ui.Text(cc, locales.ReviewSuggestsNothing()).FontSize(fs(12)).TextColor(t.TextMuted).Padding(2, 8, 6, 8)
			return
		}
		for k, line := range now {
			row("was "+strconv.Itoa(k), "-", line, t.Danger)
		}
		for k, line := range lines {
			row("new "+strconv.Itoa(k), "+", line, t.Success)
		}
		if len(lines) == 0 && now == nil {
			ui.Text(cc, locales.ReviewSuggestsRemoving()).FontSize(fs(12)).TextColor(t.TextMuted).Padding(2, 8, 6, 8)
		}
		// The way to make the lines so is of the box, not of what was
		// written as a whole, which is answered and settled under it.
		if !a.offered(v, m) || !s.Able || s.Applied {
			return
		}
		sc := cc.Key("apply " + strconv.Itoa(n))
		ui.Column(sc).Gap(4).FillWidth().Padding(6, 8).Children(func() {
			if v.applyAt == id && !v.applying {
				// It is a commit on the host, for all to see: asked first.
				ui.Text(sc, locales.ReviewApplyAsk(v.pull.Branch, a.forge.Host)).FontSize(fs(12)).TextColor(t.TextMuted).MaxLines(2)
			}
			ui.Row(sc).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
				switch {
				case v.applying && v.applyAt == id:
					busyButton(sc, "applying", locales.ReviewApplying())
				case v.applyAt == id:
					if ui.PrimaryButton(sc, locales.ReviewApplyConfirm()).Clicked() {
						a.later(func() { a.apply(v, i, n) })
					}
					if ui.Button(sc, locales.DialogCancel()).Clicked() {
						a.later(func() { v.applyAt = "" })
					}
				default:
					if unless(sc, ui.Button(sc, locales.ReviewApply()), why(v.applying, locales.OffBusy())).Clicked() {
						a.later(func() {
							v.applyAt = id
							v.asked(m.Thread, "")
						})
					}
				}
			})
		})
	})
}

// apply makes the lines of the request what was suggested, in a commit
// on its branch, then reads the request again: it has another commit,
// and the file shown is as that leaves it.
func (a *App) apply(v *viewing, i, n int) {
	acc := a.Accounts
	if acc == nil || acc.Apply == nil || v.applying || v.detail == nil || i >= len(v.lines) || n >= len(v.lines[i].Suggestions) {
		return
	}
	v.applying = true
	thread := v.lines[i].Thread
	v.asked(thread, "")
	repo, d, path, s := a.forge, v.detail, v.lines[i].Path, v.lines[i].Suggestions[n]
	// Who suggested it is named in the commit when the user set so, and
	// never the user themselves.
	credit := ""
	if who := v.lines[i].Author; a.Settings.SuggestionCredit && !a.mine(who) {
		credit = who
	}
	a.Go(func() {
		err := acc.Apply(repo, d, path, s, credit)
		var lines []forge.LineComment
		var lerr error
		if err == nil && acc.LineComments != nil {
			lines, lerr = acc.LineComments(repo, d.Number)
		}
		a.Post(func() {
			v.applying, v.applyAt = false, ""
			if err != nil {
				v.asked(thread, a.forgeFailed(err))
				v.unfold(thread, true) // folded, it would say nothing of it
				return
			}
			if lerr == nil && lines != nil {
				v.told(lines)
			} else if i < len(v.lines) && v.lines[i].Thread == thread && n < len(v.lines[i].Suggestions) {
				// Not read again, it is made all the same: not twice.
				v.lines[i].Suggestions[n].Applied = true
			}
			if a.viewing != v {
				return
			}
			a.showPull(&v.pull)
			if a.open != nil && a.openPull == d.Number {
				a.viewing.reopen = a.open.path
			}
		})
	})
}

// asked is told when something is asked of a talk, with nothing said,
// and when the host refuses it, with what it says: what it refused of
// that talk before is said no more, and what it refused of another stays.
func (v *viewing) asked(thread, said string) {
	if said == "" {
		delete(v.refused, thread)
		return
	}
	if v.refused == nil {
		v.refused = map[string]string{}
	}
	v.refused[thread] = said
}

// unfold shows a settled talk in full, or folds it back to its line.
func (v *viewing) unfold(thread string, shown bool) {
	if v.unfolded == nil {
		v.unfolded = map[string]bool{}
	}
	v.unfolded[thread] = shown
}

// settle says on the host that a talk is settled, or is not after all,
// then reads again what is written on the lines of the request.
func (a *App) settle(v *viewing, thread string, settled bool) {
	acc := a.Accounts
	if acc == nil || acc.Resolve == nil || v.settling != "" {
		return
	}
	v.settling = thread
	v.asked(thread, "")
	repo, number := a.forge, v.pull.Number
	a.Go(func() {
		err := acc.Resolve(repo, number, thread, settled)
		var lines []forge.LineComment
		var lerr error
		if err == nil {
			lines, lerr = acc.LineComments(repo, number)
		}
		a.Post(func() {
			v.settling = ""
			if err != nil {
				v.asked(thread, a.forgeFailed(err))
				v.unfold(thread, true) // folded, it would say nothing of it
				return
			}
			v.unfold(thread, false) // settled, it folds; not after all, it shows as any other
			if lerr == nil {
				v.told(lines)
			}
		})
	})
}

// outdatedTalk shows, with what was written on the request, what was
// written on lines that have changed since: it has no line of the diff
// to show under any more.
func (a *App) outdatedTalk(c *ui.Context, v *viewing) {
	t := c.Theme()
	var threads []string
	for _, m := range v.lines {
		if m.Outdated && !slices.Contains(threads, m.Thread) {
			threads = append(threads, m.Thread)
		}
	}
	if len(threads) == 0 {
		return
	}
	ui.Divider(c)
	ui.Text(c, locales.ReviewOutdatedTitle()).FontSize(fs(11)).Bold().TextColor(t.TextMuted)
	for _, thread := range threads {
		tc := c.Key("outdated " + thread)
		ui.Column(tc).Padding(8, 10).Gap(6).Radius(6).FillWidth().Background(theme.Mix(t.Background, t.Text, 0.05)).Children(func() {
			n := 0
			for i := range v.lines {
				m := &v.lines[i]
				if m.Thread != thread {
					continue
				}
				if n == 0 {
					ui.Row(tc).Gap(6).AlignItems(ui.Center).FillWidth().Children(func() {
						ui.Text(tc, m.Path+":"+strconv.Itoa(m.Line)).Font(mono()).FontSize(fs(11)).TextColor(t.TextMuted).Shrink(1).SingleLine()
						chip(tc, locales.ReviewOutdated(), t.Warning)
					})
				}
				a.lineSaid(tc.Key(n), v, i)
				n++
			}
			if v.refused[thread] != "" {
				ui.Text(tc, v.refused[thread]).FontSize(fs(12)).TextColor(t.Danger).Selectable().MaxLines(2)
			}
		})
	}
}

// placeOf is where the host is told the user writes: the line, on its
// side, and the line of the other side it stands for when it has one.
func (a *App) placeOf(at *lineAt) forge.Place {
	place := forge.Place{Path: at.path, OldPath: a.open.oldPath}
	if at.thread != "" {
		return place
	}
	var hunks []editor.DiffHunk
	if a.diff != nil {
		hunks = a.diff.Hunks()
	}
	other, same := across(hunks, at.line-1, at.old)
	if at.old {
		place.OldLine, place.OldFrom = at.line, at.from
		if same {
			place.Line = other + 1
		}
	} else {
		place.Line, place.From = at.line, at.from
		if same {
			place.OldLine = other + 1
		}
	}
	return place
}

// keepOnLine keeps what the user wrote on a line to be sent with what
// else is kept, and shows it there until then.
func (a *App) keepOnLine(v *viewing) {
	at := v.at
	body := strings.TrimSpace(v.lineIn.text())
	if at == nil || at.thread != "" || body == "" || a.open == nil {
		return
	}
	kept := lineDraft{path: at.path, line: at.line, from: at.from, old: at.old, at: a.placeOf(at), body: body}
	kept.head = a.shownOf(v)
	if i := at.draft - 1; i >= 0 && i < len(v.drafts) {
		if v.submitting {
			// Being sent as it was: written again now, it would be kept
			// as another beside the one the host takes.
			return
		}
		// Where it was written, it stays: the commit, and the place,
		// which is told of the lines that showed then.
		// Unless it is written again on other lines.
		if was := v.drafts[i]; was.path == kept.path && was.line == kept.line && was.from == kept.from && was.old == kept.old {
			kept.head, kept.at = was.head, was.at
		}
		v.drafts[i] = kept // written again
	} else {
		v.drafts = append(v.drafts, kept)
	}
	v.at, v.lineErr = nil, ""
}

// shownOf is the commit of a request whose lines show in the file that
// is open: the one the request was at when the file was opened, which
// the host may have told of another since.
func (a *App) shownOf(v *viewing) string {
	if a.open != nil && a.openPull == v.pull.Number && a.open.at.rev != "" {
		return a.open.at.rev
	}
	if v.detail != nil {
		return v.detail.Head
	}
	return ""
}

// submitReview sends what was kept, together, then reads again what is
// written on the lines of the request.
func (a *App) submitReview(v *viewing) {
	acc := a.Accounts
	if acc == nil || acc.Review == nil || v.submitting || len(v.drafts) == 0 {
		return
	}
	repo, d := a.forge, v.detail
	// Those of a commit together, in the order of the first kept of
	// each: a host takes a review of one commit, and tells how many it
	// took from the first.
	sending := slices.Clone(v.drafts)
	first := map[string]int{}
	for i, k := range sending {
		if _, seen := first[k.head]; !seen {
			first[k.head] = i
		}
	}
	slices.SortStableFunc(sending, func(x, y lineDraft) int { return first[x.head] - first[y.head] })
	drafts := make([]forge.Draft, len(sending))
	for i, k := range sending {
		drafts[i] = forge.Draft{At: k.at, Body: k.body}
		if d != nil && k.head != d.Head {
			drafts[i].Head = k.head
		}
	}
	v.submitting, v.said = true, ""
	a.Go(func() {
		err := acc.Review(repo, d, drafts)
		var lines []forge.LineComment
		var lerr error
		if acc.LineComments != nil {
			lines, lerr = acc.LineComments(repo, d.Number)
		}
		a.Post(func() {
			v.submitting = false
			if lerr == nil && lines != nil {
				v.told(lines)
			}
			// What the host took is kept no more: all of what was sent,
			// or what GitLab took of it before it refused one, which
			// shows with the others and sent again would be there twice.
			// What was kept since stays.
			sent := len(drafts)
			if err != nil {
				sent = 0
				var some *forge.ErrSentSome
				if errors.As(err, &some) {
					sent = some.Sent
				}
				// Beside the button that sent them.
				v.said = a.forgeFailed(err)
			}
			// By what each is, not by its place: a model may have
			// written its own anew meanwhile, and the list is another.
			for _, k := range sending[:min(sent, len(sending))] {
				i := slices.Index(v.drafts, k)
				if i < 0 {
					continue
				}
				v.drafts = slices.Delete(v.drafts, i, i+1)
				// The one being written again is the one it was, or one
				// kept anew if the host took it.
				if v.at != nil && v.at.draft == i+1 {
					v.at.draft = 0
				} else if v.at != nil && v.at.draft > i+1 {
					v.at.draft--
				}
			}
			if len(v.drafts) == 0 {
				v.drafts = nil
			}
			// At once: the repository may not be drawn again, another
			// being shown, before the app is closed.
			a.keepDrafts()
		})
	})
}

// suggest puts in what the user writes the lines written on, as they
// are, in the block the host reads as a change it can make: the user
// writes them as they should be.
func (a *App) suggest(v *viewing) {
	at := v.at
	if at == nil || at.old || v.lineBusy || a.diff == nil || a.diff.New == nil {
		return
	}
	lines := strings.Split(a.diff.New.String(), "\n")
	from := at.line
	if at.from > 0 {
		from = at.from
	}
	if from < 1 || at.line > len(lines) {
		return
	}
	fence := "```suggestion"
	if a.forge.Kind == forge.GitLab {
		// GitLab is told how many lines over the one written on it takes.
		fence += ":-" + strconv.Itoa(at.line-from) + "+0"
	}
	block := fence + "\n" + strings.Join(lines[from-1:at.line], "\n") + "\n```\n"
	if was := strings.TrimRight(v.lineIn.text(), "\n"); was != "" {
		block = was + "\n\n" + block
	}
	v.lineIn.set(block)
	v.lineRead = false
}

// draftNote is something kept to be sent, under its lines: what it
// says, that it is not sent yet, and the way to take it back.
func (a *App) draftNote(c *ui.Context, key string, i int) {
	v := a.viewing
	t := c.Theme()
	k := v.drafts[i]
	ui.Column(c.Key(key)).Fill().Padding(6, 12).Children(func() {
		ui.Column(c).Fill().Padding(8, 10).Gap(6).Radius(6).Border(1, t.Warning).Background(theme.Mix(t.Background, t.Warning, 0.06)).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
				chip(c, locales.ReviewPending(), t.Warning)
				if k.head != "" && v.detail != nil && k.head != v.detail.Head {
					// Other commits came since: the line it shows under
					// may be another than the one it was written on.
					chip(c, locales.ReviewEarlier(), t.TextMuted)
				}
				if k.ai {
					chip(c, locales.AiDraft(), a.aiColor())
				}
				if k.from > 0 {
					ui.Text(c, locales.ReviewLines(strconv.Itoa(k.from), strconv.Itoa(k.line))).FontSize(fs(11)).TextColor(t.TextMuted).SingleLine()
				}
				ui.Spacer(c)
				// Written again where anything is written on a line, with
				// what it says: given up, it stays as it was.
				if unless(c, ui.Button(c, locales.ReviewDraftEdit()), either(why(v.submitting || v.lineBusy, locales.OffBusy()), why(v.writing(), locales.OffWriting()))).Clicked() {
					a.later(func() {
						if i < len(v.drafts) && !v.lineBusy && !v.writing() {
							v.at = &lineAt{path: k.path, line: k.line, from: k.from, old: k.old, draft: i + 1}
							v.lineIn, v.lineErr, v.lineRead, v.lineWas = newWriter(k.body), "", false, k.body
						}
					})
				}
				if unless(c, ui.Button(c, locales.ReviewDraftRemove()), why(v.submitting, locales.OffBusy())).Clicked() {
					a.later(func() {
						if i < len(v.drafts) {
							v.drafts = slices.Delete(v.drafts, i, i+1)
							if v.at != nil && v.at.draft > i+1 {
								v.at.draft--
							}
						}
					})
				}
			})
			ui.Scroll(c.Key("kept")).Grow(1).Shrink(1).Basis(0).FillWidth().Children(func() {
				a.prose(c, k.body)
			})
		})
	})
}

// sayOnLine sends what the user wrote on a line, then reads again what
// is written on the lines of the request.
func (a *App) sayOnLine(v *viewing) {
	acc, at := a.Accounts, v.at
	if acc == nil || acc.SayOnLine == nil || at == nil || v.lineBusy || a.open == nil || v.detail == nil {
		return
	}
	body := strings.TrimSpace(v.lineIn.text())
	if body == "" {
		return
	}
	place := a.placeOf(at)
	// One kept, written again and sent now: which, by what it is.
	var kept *lineDraft
	if i := at.draft - 1; i >= 0 && i < len(v.drafts) {
		k := v.drafts[i]
		kept = &k
	}
	// On the commit whose lines it was written on: those that show, or
	// for one kept, those that showed then.
	on := *v.detail
	on.Head = a.shownOf(v)
	if kept != nil {
		place = kept.at
		if kept.head != "" {
			on.Head = kept.head
		}
	}
	v.lineBusy, v.lineErr = true, ""
	repo, d, thread := a.forge, &on, at.thread
	a.Go(func() {
		err := acc.SayOnLine(repo, d, place, thread, body)
		var lines []forge.LineComment
		var lerr error
		if err == nil {
			lines, lerr = acc.LineComments(repo, d.Number)
		}
		a.Post(func() {
			v.lineBusy = false
			if err != nil {
				v.lineErr = a.forgeFailed(err)
				return
			}
			if kept != nil {
				// Sent now, it is kept no more: wherever it is by now.
				if i := slices.Index(v.drafts, *kept); i >= 0 {
					v.drafts = slices.Delete(v.drafts, i, i+1)
				}
				a.keepDrafts()
			}
			v.at = nil
			if lerr == nil {
				v.told(lines)
			}
		})
	})
}

// keptMark tells, beside a file of a request, how much is kept to be
// sent on its lines: in the color of what is not sent yet.
func (a *App) keptMark(rc *ui.Context, n int) {
	if n == 0 {
		return
	}
	t := rc.Theme()
	ui.Row(rc).Gap(3).AlignItems(ui.Center).Shrink(0).Label(locales.ReviewKeptOn(strconv.Itoa(n))).Children(func() {
		ui.Icon(rc, iconComment).FontSize(fs(12)).TextColor(t.Warning)
		ui.Text(rc, strconv.Itoa(n)).FontSize(fs(11)).TextColor(t.Warning)
	})
}

// linesMark tells, beside a file of a request, how much was written on
// its lines.
func (a *App) linesMark(rc *ui.Context, n int) {
	if n == 0 {
		return
	}
	t := rc.Theme()
	ui.Row(rc).Gap(3).AlignItems(ui.Center).Shrink(0).Label(locales.ReviewLinesSaid(strconv.Itoa(n))).Children(func() {
		ui.Icon(rc, iconComment).FontSize(fs(12)).TextColor(t.TextMuted)
		ui.Text(rc, strconv.Itoa(n)).FontSize(fs(11)).TextColor(t.TextMuted)
	})
}
