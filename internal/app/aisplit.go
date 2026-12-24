package app

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/internal/theme"
	"github.com/vulcanshen/catree/locales"
)

// A splitGroup is one of the commits a model proposes to make of what is
// not committed: its message, to be changed, and the pieces it is made
// of, by where they are among all.
type splitGroup struct {
	subject, body string
	pieces        []int
}

// splitting is the dialog where a model proposes commits for what is
// not committed. Nothing is staged or committed until the user says so
// there.
type splitting struct {
	open   bool
	base   string // the commit checked out when the pieces were read
	pieces []git.Piece
	busy   bool
	stop   func()
	err    string
	groups []splitGroup
	left   []int // the pieces it put in no commit
	making bool  // the commits are being made
}

// splitQuestion is what a model is asked to part what is not committed
// into commits: the pieces, numbered, the messages of the commits
// before and the format the user set for the repository.
func splitQuestion(pieces []git.Piece, branch, language string, messages []string, format string) (system, user string) {
	system = "You part uncommitted changes into git commits. Answer with JSON alone: an array of objects, each with \"message\", the commit message, and \"pieces\", the numbers of the pieces that go into that commit. Nothing before or after the array, no code fence around it."
	var b strings.Builder
	b.WriteString("The changes below are not committed yet. They are cut into numbered pieces. Part them into commits, each doing one thing that can be told in its message, in the order they are to be made.\n\n")
	b.WriteString("Every piece goes into exactly one commit. Pieces that do one thing together go into the same commit, whatever files they are in. What a later commit needs comes in an earlier one or in the same. Do not make more commits than there are separate things: when all of it does one thing, answer with one commit. A piece that should not be committed at all, such as a leftover debugging line, may be left out of every commit.\n\n")
	if format = strings.TrimSpace(format); format != "" {
		b.WriteString("The team set this format for commit messages. Follow it exactly in every message:\n<format>\n" + format + "\n</format>\n\n")
	} else {
		b.WriteString("Write each message as the recent commit messages of the repository are written: the same tense, length, and prefixes if they have any. A message is its first line, then when there is more to say an empty line and a short body.\n\n")
	}
	if language != "" {
		b.WriteString("Write the messages in " + language + ", whatever language the recent messages or the format are in. Leave as they are the names of files and of things in the code, and conventional prefixes such as feat or fix.\n\n")
	} else {
		b.WriteString("Write them in the language the recent commit messages are written in.\n\n")
	}
	b.WriteString("State only what the changes, the branch name and the recent messages show. Never invent a ticket or issue number, a name or a reason.\n\n")
	if branch != "" {
		b.WriteString("Branch: " + branch + "\n\n")
	}
	if len(messages) > 0 {
		b.WriteString("Recent commit messages, the newest first, each between <message> tags:\n")
		for _, m := range messages {
			b.WriteString("<message>\n" + m + "\n</message>\n")
		}
		b.WriteString("\n")
	}
	b.WriteString("The pieces:\n")
	for i, p := range pieces {
		b.WriteString("<piece n=\"" + strconv.Itoa(i+1) + "\" file=\"" + p.Path + "\"")
		switch {
		case strings.Contains(p.Head, "\nnew file mode"):
			b.WriteString(" change=\"new file\"")
		case strings.Contains(p.Head, "\ndeleted file mode"):
			b.WriteString(" change=\"deleted file\"")
		}
		b.WriteString(">\n")
		if p.Hunk == "" {
			b.WriteString("(the whole file, which is not text or changes in no line)\n")
		} else {
			b.WriteString(p.Hunk)
		}
		b.WriteString("</piece>\n")
	}
	return system, b.String()
}

// split reads what a model answered into the commits it proposes, of n
// pieces: each piece in the first commit that names it, a commit with
// no piece or no message dropped. left are the pieces in none.
func split(text string, n int) (groups []splitGroup, left []int, ok bool) {
	from, to := strings.IndexByte(text, '['), strings.LastIndexByte(text, ']')
	if from < 0 || to < from {
		return nil, nil, false
	}
	var said []struct {
		Message string `json:"message"`
		Pieces  []int  `json:"pieces"`
	}
	if json.Unmarshal([]byte(text[from:to+1]), &said) != nil {
		return nil, nil, false
	}
	taken := make([]bool, n)
	for _, one := range said {
		g := splitGroup{}
		g.subject, g.body, _ = strings.Cut(strings.TrimSpace(one.Message), "\n")
		g.subject, g.body = strings.TrimSpace(g.subject), strings.TrimSpace(g.body)
		for _, k := range one.Pieces {
			if k >= 1 && k <= n && !taken[k-1] {
				taken[k-1] = true
				g.pieces = append(g.pieces, k-1)
			}
		}
		slices.Sort(g.pieces)
		if g.subject != "" && len(g.pieces) > 0 {
			groups = append(groups, g)
		} else {
			for _, k := range g.pieces {
				taken[k] = false
			}
		}
	}
	for k, is := range taken {
		if !is {
			left = append(left, k)
		}
	}
	return groups, left, len(groups) > 0
}

// noSplit is why what is not committed cannot be parted into commits
// now, "" when it can.
func (a *App) noSplit() string {
	switch {
	case a.busy, a.aiWriting:
		return locales.OffBusy()
	case a.doing.Kind != "":
		return locales.OffUnderWay(a.doing.Kind)
	case a.head == "":
		return locales.OffSplitNoCommit()
	case len(a.status) == 0:
		return locales.OffNothingToSplit()
	}
	return ""
}

// askSplit opens the dialog on what is not committed. Nothing is sent
// yet: that is asked there, where it says what is.
func (a *App) askSplit() {
	if !a.aiHere() || a.noSplit() != "" {
		return
	}
	pieces, err := a.repo.Pieces()
	if err != nil {
		a.notice = a.explain(err)
		return
	}
	a.splitting = splitting{open: true, base: a.head, pieces: pieces}
}

// writeSplit asks a model how to part the pieces of the dialog into
// commits.
func (a *App) writeSplit() {
	d := &a.splitting
	if !a.aiHere() || d.busy || d.making || len(d.pieces) == 0 {
		return
	}
	q := a.aiQuestion()
	q.System, q.User = splitQuestion(d.pieces, a.current(), a.aiLanguage(), a.repo.Messages(15), a.repoSet().CommitFormat)
	if len(q.User) > aiMostDiff {
		// Parted from a part of it, the rest would be in no commit.
		d.err = locales.AiSplitTooMuch()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	d.busy, d.stop, d.err = true, cancel, ""
	n := len(d.pieces)
	a.Go(func() {
		text, err := a.ask(ctx, q, nil)
		stopped := ctx.Err() != nil
		cancel()
		a.Post(func() {
			d := &a.splitting
			if !d.busy || stopped {
				return // stopped, or another dialog since
			}
			d.busy, d.stop = false, nil
			if err != nil {
				d.err = aiError(err)
				return
			}
			groups, left, ok := split(unfenced(text), n)
			if !ok {
				d.err = locales.AiSplitUnread()
				return
			}
			d.groups, d.left = groups, left
		})
	})
}

// noSplitCommit is why the commits proposed cannot be made now.
func (d *splitting) noSplitCommit() string {
	switch {
	case d.busy, d.making:
		return locales.OffBusy()
	case len(d.groups) == 0:
		return locales.OffNoSplit()
	}
	for _, g := range d.groups {
		if strings.TrimSpace(g.subject) == "" {
			return locales.OffSplitNoSubject()
		}
	}
	return ""
}

// commitSplit makes the commits of the dialog, one after the other, each
// of its pieces alone. Each is undone as any commit is. What stops one
// stops those after it; those made stay.
func (a *App) commitSplit() {
	d := &a.splitting
	if d.noSplitCommit() != "" || a.busy {
		return
	}
	if a.head != d.base {
		d.err = locales.AiSplitMoved()
		return
	}
	a.busy, d.making, d.err = true, true, ""
	repo, base, pieces, groups := a.repo, d.base, d.pieces, slices.Clone(d.groups)
	a.Go(func() {
		// What was staged, to be staged again when nothing came of it.
		was, _ := repo.Git("write-tree")
		var upTo []int
		made := 0
		var failed error
		// Each is made on the one before it, the first on the commit the
		// changes were parted from: with another there, made elsewhere
		// since, it would take away what that one brought.
		on := base
		for _, g := range groups {
			if repo.Head() != on {
				failed = told(locales.AiSplitMoved())
				break
			}
			upTo = append(upTo, g.pieces...)
			slices.Sort(upTo)
			var staged []git.Piece
			for _, k := range upTo {
				staged = append(staged, pieces[k])
			}
			if failed = repo.StagePieces(base, staged); failed != nil {
				// The index is of the commit they started from: of what
				// is checked out now, or as it was.
				if made > 0 {
					repo.Git("read-tree", "HEAD")
				} else if was != "" {
					repo.Git("read-tree", was)
				}
				break
			}
			message := strings.TrimSpace(strings.TrimSpace(g.subject) + "\n\n" + strings.TrimSpace(g.body))
			if failed = a.record("commit", strings.TrimSpace(g.subject), func() error { return repo.Commit(message) }); failed != nil {
				if made == 0 && was != "" {
					repo.Git("read-tree", was)
				}
				break
			}
			made++
			on = repo.Head()
		}
		a.Post(func() {
			a.busy = false
			d := &a.splitting
			d.making = false
			switch {
			case failed == nil:
				a.splitting = splitting{}
			case made == 0:
				d.err = a.explain(failed)
			default:
				// What is left is no longer what the dialog shows.
				a.splitting = splitting{}
				a.notice = locales.AiSplitStopped(made, a.explain(failed))
			}
			a.reload("")
		})
	})
}

// splitFromAI is, beside the button that commits, the one that opens the
// dialog where a model parts what is not committed into commits.
func (a *App) splitFromAI(c *ui.Context) {
	if !a.aiShown() || a.aiWriting {
		return
	}
	if a.aiButton(c, locales.AiSplit(), locales.AiSplitTooltip(), a.noSplit()) {
		a.later(a.askSplit)
	}
}

// pieceAt says where a piece is in its file: from which line, and in
// what, as git tells it after the hunk's numbers.
func pieceAt(p git.Piece) string {
	if p.Hunk == "" {
		return locales.AiSplitWhole()
	}
	line, _, _ := strings.Cut(p.Hunk, "\n")
	// "@@ -1,2 +3,4 @@ in what"
	_, rest, _ := strings.Cut(line, " +")
	numbers, in, _ := strings.Cut(rest, " @@")
	from, _, _ := strings.Cut(numbers, ",")
	at := locales.AiSplitAt(from)
	if in = strings.TrimSpace(in); in != "" {
		at += " · " + in
	}
	return at
}

// splitView is the dialog that parts what is not committed. It is as
// high whatever it shows, so that nothing of it moves: the files that
// are changed, then in their place the commits a model proposes.
func (a *App) splitView(c *ui.Context) {
	d := &a.splitting
	if !d.open {
		return
	}
	open := true
	ui.Modal(c, &open, func() {
		t, color := c.Theme(), a.aiColor()
		ui.Column(c).Gap(12).Width(fs(680)).Label(locales.AiSplitTitle()).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).FillWidth().Children(func() {
				ui.Icon(c, iconAI).FontSize(fs(15)).TextColor(color)
				ui.Text(c, locales.AiSplitTitle()).FontSize(fs(15)).Bold()
			})
			vendor := a.aiVendor()
			about := locales.AiSplitAbout(aiName(vendor))
			if vendor.Local {
				about = locales.AiSplitAboutLocal()
			}
			ui.Text(c, about).FontSize(fs(12)).TextColor(t.TextMuted)
			got := len(d.groups) > 0
			piece := func(k int) {
				p := d.pieces[k]
				ui.Row(c.Key(k)).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
					ui.Text(c, p.Path).Font(mono()).FontSize(fs(11)).Shrink(0)
					ui.Text(c, pieceAt(p)).FontSize(fs(11)).TextColor(t.TextMuted).Grow(1).Shrink(1).MaxLines(1)
				})
			}
			ui.Column(c).Radius(6).FillWidth().Height(fs(400)).Border(1, t.Border).Children(func() {
				ui.Scroll(c.Key(got)).Fill().Children(func() {
					ui.Column(c).Gap(10).Padding(8, 10).FillWidth().Children(func() {
						switch {
						case d.err != "":
							ui.Text(c, d.err).FontSize(fs(12)).TextColor(t.Danger).Selectable()
						case !got:
							ui.Column(c).Gap(4).FillWidth().Children(func() {
								for k := range d.pieces {
									piece(k)
								}
							})
						default:
							for i := range d.groups {
								g := &d.groups[i]
								ui.Column(c.Key(i)).Gap(6).Padding(8, 10).Radius(6).FillWidth().Border(1, theme.Mix(t.Background, color, 0.55)).
									Background(theme.Mix(t.Background, color, 0.08)).Children(func() {
									ui.Row(c).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
										ui.Text(c, locales.AiSplitNumber(strconv.Itoa(i+1), strconv.Itoa(len(d.groups)))).FontSize(fs(11)).Bold().TextColor(color).Shrink(0)
										ui.TextInput(c, &g.subject).Label(locales.ReworkFirstLine()).Placeholder(locales.ReworkFirstLine()).Grow(1).Shrink(1)
									})
									ui.TextArea(c.Key("body"), &g.body).Label(locales.ReworkBody()).Placeholder(locales.ReworkBody()).
										Height(fs(54)).FillWidth()
									ui.Column(c).Gap(3).FillWidth().Children(func() {
										for _, k := range g.pieces {
											piece(k)
										}
									})
								})
							}
							if len(d.left) > 0 {
								ui.Column(c.Key("left")).Gap(4).Padding(8, 10).Radius(6).FillWidth().Border(1, t.Border).Children(func() {
									ui.Text(c, locales.AiSplitLeft()).FontSize(fs(11)).Bold().TextColor(t.TextMuted)
									for _, k := range d.left {
										piece(k)
									}
								})
							}
						}
					})
				})
			})
			ui.Divider(c)
			ui.Row(c).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
				switch {
				case d.busy:
					turning(c, color)
					ui.Text(c, locales.AiWorking()).FontSize(fs(12)).TextColor(color).Shrink(1).SingleLine()
					if ui.Button(c, locales.AiStop()).Clicked() && d.stop != nil {
						stop := d.stop
						a.later(func() {
							stop()
							a.splitting.busy, a.splitting.stop = false, nil
						})
					}
				case got:
					if a.aiButton(c, locales.AiSplitAgain(), about, why(d.making, locales.OffBusy())) {
						a.later(a.writeSplit)
					}
				default:
					if a.aiButton(c, locales.AiSplitAsk(), about, "") {
						a.later(a.writeSplit)
					}
				}
				ui.Spacer(c)
				if ui.Button(c, locales.DialogCancel()).Clicked() {
					open = false
				}
				if unless(c, ui.PrimaryButton(c, locales.AiSplitCommit()), d.noSplitCommit()).Clicked() {
					a.later(a.commitSplit)
				}
			})
		})
	})
	if !open && !d.making {
		a.later(func() {
			if stop := a.splitting.stop; stop != nil {
				stop()
			}
			a.splitting = splitting{}
		})
	}
}
