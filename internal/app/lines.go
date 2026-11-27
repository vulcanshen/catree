package app

import (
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
// answer to what was written there, the talk it joins.
type lineAt struct {
	path   string
	line   int // from 1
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
		if c.Path == path && c.Line > 0 {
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
		d.Annotations, d.RenderAnnotation, d.OnGutterButton = nil, nil, nil
		return
	}
	path := a.open.path
	var notes []editor.DiffAnnotation
	seen := map[string]int{}
	writing := v.at != nil && v.at.path == path
	for _, c := range v.lines {
		if c.Path != path || c.Line <= 0 {
			continue
		}
		i, ok := seen[c.Thread]
		if !ok {
			side := editor.DiffNew
			if c.Old {
				side = editor.DiffOld
			}
			i = len(notes)
			seen[c.Thread] = i
			notes = append(notes, editor.DiffAnnotation{Side: side, Line: c.Line - 1, Key: "talk " + c.Thread})
		}
		notes[i].Height += noteHigh(c)
	}
	for i := range notes {
		thread := strings.TrimPrefix(notes[i].Key.(string), "talk ")
		notes[i].Height = min(notes[i].Height, noteTalk()) + fs(20)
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
		notes = append(notes, editor.DiffAnnotation{Side: side, Line: v.at.line - 1, Height: noteWrite() + fs(20), Key: "write"})
	}
	d.Annotations, d.RenderAnnotation = notes, a.lineNote
	d.OnGutterButton = nil
	if acc.SayOnLine != nil && v.detail.State == "open" {
		d.OnGutterButton = func(r editor.DiffLineRange) { a.writeOnLine(v, path, r.End+1, r.Side == editor.DiffOld) }
	}
}

// writeOnLine opens where the user writes on a line: in answer to what
// was written there, when something was.
func (a *App) writeOnLine(v *viewing, path string, line int, old bool) {
	at := &lineAt{path: path, line: line, old: old}
	for _, c := range v.lines {
		if c.Path == path && c.Line == line && c.Old == old {
			at.thread = c.Thread
			break
		}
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
	ui.Column(c.Key(key)).Fill().Padding(6, 12).Children(func() {
		ui.Column(c).Fill().Padding(8, 10).Gap(6).Radius(6).Background(theme.Mix(t.Background, t.Text, 0.05)).Children(func() {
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
							cc := c.Key(n)
							n++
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
				if ui.Button(c, locales.ReviewReply()).AlignSelf(ui.Start).Clicked() {
					path, line, old := at.Path, at.Line, at.Old
					a.later(func() { a.writeOnLine(v, path, line, old) })
				}
			}
		})
	})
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
			place.OldLine = at.line
			if same {
				place.Line = other + 1
			}
		} else {
			place.Line = at.line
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
