package app

import (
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
				v.lines = lines
			}
		})
	})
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
func noteWrite() float32 { return fs(126) } // where an answer is written, with its buttons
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
	for _, c := range v.lines {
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
		notes[i].Height += noteHigh(c)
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
		} else if acc.SayOnLine != nil {
			notes[i].Height += fs(34)
		}
	}
	if writing && v.at.thread == "" {
		side := editor.DiffNew
		if v.at.old {
			side = editor.DiffOld
		}
		// Over where it is written: the lines it is on, or how to take more.
		notes = append(notes, editor.DiffAnnotation{Side: side, Line: v.at.line - 1, Height: noteWrite() + fs(20) + fs(18), Key: "write"})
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
	v.at, v.lineIn, v.lineErr, v.lineRead = at, newWriter(""), "", false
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
			switch {
			case from > 0:
				ui.Text(c, locales.ReviewLines(strconv.Itoa(from), strconv.Itoa(to))).FontSize(fs(11)).TextColor(t.TextMuted).SingleLine()
			case key == "write":
				// On one line so far: how it is put on several.
				ui.Text(c, locales.ReviewLinesHint()).FontSize(fs(11)).TextColor(t.TextMuted).SingleLine()
			}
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
							a.lineSaid(c.Key(n), m)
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
					if v.lineBusy {
						busyButton(c, "line-sending", locales.ReviewSending())
					} else if unless(c, ui.PrimaryButton(c, locales.ReviewComment()), why(strings.TrimSpace(v.lineIn.text()) == "", locales.OffEmpty())).Clicked() {
						a.later(func() { a.sayOnLine(v) })
					}
					if unless(c, ui.Button(c, locales.DialogCancel()), why(v.lineBusy, locales.OffBusy())).Clicked() {
						a.later(func() { v.at = nil })
					}
					ui.Spacer(c)
					readButton(c, v.lineIn, &v.lineRead)
				})
			case at != nil && a.Accounts.SayOnLine != nil && v.detail.State == "open":
				ui.Row(c).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
					if ui.Button(c, locales.ReviewReply()).Clicked() {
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
				if v.lineErr != "" && v.at == nil {
					ui.Text(c, v.lineErr).FontSize(fs(12)).TextColor(t.Danger).Selectable().MaxLines(2)
				}
			}
		})
	})
}

// lineSaid is one thing somebody wrote on a line: who, when, and what.
func (a *App) lineSaid(cc *ui.Context, m *forge.LineComment) {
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
		a.prose(cc, m.Body)
	})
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
	v.settling, v.lineErr = thread, ""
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
				v.lineErr = a.forgeError(err)
				return
			}
			v.unfold(thread, false) // settled, it folds; not after all, it shows as any other
			if lerr == nil {
				v.lines = lines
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
				a.lineSaid(tc.Key(n), m)
				n++
			}
		})
	}
}

// sayOnLine sends what the user wrote on a line, then reads again what
// is written on the lines of the request.
func (a *App) sayOnLine(v *viewing) {
	acc, at := a.Accounts, v.at
	if acc == nil || acc.SayOnLine == nil || at == nil || v.lineBusy || a.open == nil {
		return
	}
	body := strings.TrimSpace(v.lineIn.text())
	if body == "" {
		return
	}
	place := forge.Place{Path: at.path, OldPath: a.open.oldPath}
	if at.thread == "" {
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
	}
	v.lineBusy, v.lineErr = true, ""
	repo, d, thread := a.forge, v.detail, at.thread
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
				v.lineErr = a.forgeError(err)
				return
			}
			v.at = nil
			if lerr == nil {
				v.lines = lines
			}
		})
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
