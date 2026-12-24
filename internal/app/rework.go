package app

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/internal/oplog"
	"github.com/vulcanshen/catree/internal/theme"
	"github.com/vulcanshen/catree/locales"
)

// A rework asks what becomes of the last commits of what is checked
// out, before they are made again: an interactive rebase.
type rework struct {
	open bool
	base string // the commit they come after, "" when they are all there is
	head string // the commit the branch ended at when it was asked
	// moved is that it ends elsewhere since: they are not its commits.
	moved bool
	rows  []reworkRow
	// pushed is how many of the rows, the oldest, are on the upstream of
	// the branch.
	pushed int
	// The row the pointer drags by its grip, and how far since it last
	// changed places.
	dragged string
	dragY   float32
	// How high the rows were, by their commits: one whose message is
	// changed is higher than the others.
	heights map[string]float32
	// A model being asked the messages of the commits others are joined
	// to, the way to stop it, and why nothing came.
	aiBusy bool
	aiStop func()
	aiErr  string
	// What it wrote, shown under the commits to be taken or left.
	aiGot []joinedGot
}

// A reworkRow is a commit of a rework, the newest first as in the graph.
type reworkRow struct {
	git.Commit
	action  string
	subject string // as changed, for git.Reword
	// What comes after the first line, as changed too: read from the
	// commit when its message is first asked for.
	body         string
	asked, known bool
}

// reworkable returns the commits from the one checked out back to hash,
// the newest first, or nil when they cannot be made again one by one:
// hash is not among those before it, or a merge is.
func (a *App) reworkable(hash string) []git.Commit {
	var commits []git.Commit
	for at := a.head; ; {
		i, ok := a.rowOf[at]
		if !ok || len(a.commits[i].Parents) > 1 {
			return nil
		}
		cm := a.commits[i]
		commits = append(commits, cm)
		if cm.Hash == hash {
			return commits
		}
		if len(cm.Parents) == 0 {
			return nil
		}
		at = cm.Parents[0]
	}
}

// reworkItem is the menu item of a commit that reworks the commits from
// it on.
func (a *App) reworkItem(m *ui.Menu, hash string) {
	if a.doing.Kind != "" || a.head == "" {
		return
	}
	commits := a.reworkable(hash)
	if commits == nil {
		return
	}
	if m.Item(locales.MenuRework()).Chosen() {
		a.later(func() { a.askRework(commits) })
	}
}

func (a *App) askRework(commits []git.Commit) {
	d := rework{open: true, heights: map[string]float32{}, head: a.head}
	for _, cm := range commits {
		d.rows = append(d.rows, reworkRow{Commit: cm, action: git.Keep, subject: cm.Subject})
	}
	if oldest := commits[len(commits)-1]; len(oldest.Parents) > 0 {
		d.base = oldest.Parents[0]
	}
	for _, ref := range a.refs {
		if ref.Kind == git.Branch && ref.Head && ref.Upstream != "" {
			d.pushed = max(0, len(commits)-ref.Ahead)
		}
	}
	a.reworking = d
}

// problem says why the rework cannot be done as it is, "" when it can.
func (d *rework) problem() string {
	kept := false
	// From the oldest: a commit joins the one before it, which is there.
	for i := len(d.rows) - 1; i >= 0; i-- {
		switch row := d.rows[i]; row.action {
		case git.Drop:
		case git.Squash, git.Fixup:
			if !kept {
				return locales.ReworkNothingBelow()
			}
		case git.Reword:
			if strings.TrimSpace(row.subject) == "" {
				return locales.ReworkNoMessage()
			}
			kept = true
		default:
			kept = true
		}
	}
	if !kept {
		return locales.ReworkNothingLeft()
	}
	return ""
}

func (a *App) submitRework() {
	d := a.reworking
	if d.problem() != "" || a.busy {
		return // under way, nothing would be done of it: it stays to be said
	}
	// With a commit made since, what was chosen and written stays here.
	if a.reworking.moved = a.repo.Head() != d.head; a.reworking.moved {
		return
	}
	a.reworking.open = false
	base, label, head := d.base, a.current(), d.head
	if label == "" {
		label = a.head[:7]
	}
	rows := slices.Clone(d.rows)
	slices.Reverse(rows) // from the oldest, as git lists them
	a.rebaseRun(func() (*rebaseStep, error) {
		// The commits listed are those of then: one made since is not
		// among them, and would not be among those made again.
		if a.repo.Head() != head {
			return nil, told(locales.BranchMoved())
		}
		before, err := oplog.Take(a.repo)
		if err != nil {
			return nil, err
		}
		todos := make([]git.Todo, len(rows))
		for i, row := range rows {
			todos[i] = git.Todo{Action: row.action, Hash: row.Hash}
			if row.action == git.Reword {
				body := strings.TrimSpace(row.body)
				if !row.known {
					// Sooner than it was read: it stays as it is.
					body = a.repo.Body(row.Hash)
				}
				todos[i].Message = strings.TrimSpace(row.subject)
				if body != "" {
					todos[i].Message += "\n\n" + body
				}
			}
		}
		return &rebaseStep{label, before}, a.repo.Rework(base, todos)
	})
}

// The actions of a rework, in the order the list offers them.
var reworkActions = []string{git.Keep, git.Reword, git.Squash, git.Fixup, git.Drop}

func reworkLabels() []string {
	return []string{locales.ReworkKeep(), locales.ReworkReword(), locales.ReworkSquash(), locales.ReworkFixup(), locales.ReworkDrop()}
}

func (a *App) reworkView(c *ui.Context) {
	d := &a.reworking
	// As high as its commits, and higher by the rest of each message
	// being changed. A dialog is in the middle of the window, and one
	// that grew would move up under the pointer: it is put lower by half
	// of what it grew, so that its top stays and it grows downwards.
	more := float32(0)
	for _, row := range d.rows {
		if row.action == git.Reword {
			more += fs(58) // what says it is the new message, and its title
			if row.known {
				more += fs(72)
			}
		}
	}
	base := min(float32(len(d.rows))*fs(40), fs(360))
	high := min(base+more, fs(480))
	dialog := ui.Modal(c, &d.open, func() {
		t := c.Theme()
		labels := reworkLabels()
		problem := d.problem()
		ui.Column(c).Gap(10).Width(fs(680)).Children(func() {
			ui.Text(c, locales.ReworkTitle(len(d.rows))).FontSize(fs(15)).Bold()
			ui.Text(c, locales.ReworkAbout()).FontSize(fs(12)).TextColor(t.TextMuted)
			ui.Scroll(c).Height(high).FillWidth().Children(func() {
				ui.Column(c).Gap(2).FillWidth().Children(func() {
					for i := range d.rows {
						a.reworkRow(c, d, i, labels)
					}
				})
			})
			if d.pushed > 0 {
				ui.Text(c, locales.ReworkPushed(d.pushed)).FontSize(fs(12)).TextColor(t.Warning)
			}
			// Room for a line whether there is one to say or not: what
			// is chosen for a commit must not move the dialog.
			ui.Column(c).MinHeight(fs(18)).FillWidth().Children(func() {
				if problem != "" {
					ui.Text(c, problem).FontSize(fs(12)).TextColor(t.Danger)
				}
				if d.moved {
					ui.Text(c, locales.BranchMoved()).FontSize(fs(12)).TextColor(t.Danger)
				}
				if d.aiErr != "" {
					ui.Text(c, d.aiErr).FontSize(fs(12)).TextColor(t.Danger).Selectable().MaxLines(3)
				}
			})
			// Under the commits, apart from them: what is done with them.
			ui.Divider(c)
			ui.Row(c).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
				a.joinedFromAI(c, d)
				ui.Spacer(c)
				if ui.Button(c, locales.DialogCancel()).Clicked() {
					d.open = false
				}
				if unless(c, ui.PrimaryButton(c, locales.ReworkStart()), either(problem, why(d.aiBusy, locales.OffBusy()))).Clicked() {
					a.later(a.submitRework)
				}
			})
		})
	})
	dialog.Translate(0, (high-base)/2)
	a.joinedGotView(c, d)
}

// askBody reads what comes after the first line of a row's message, once,
// for it to be changed.
func (a *App) askBody(row *reworkRow) {
	if row.asked {
		return
	}
	row.asked = true
	hash := row.Hash
	a.Go(func() {
		body := a.repo.Body(hash)
		a.Post(func() {
			for i := range a.reworking.rows {
				if r := &a.reworking.rows[i]; r.Hash == hash {
					r.body, r.known = body, true
				}
			}
		})
	})
}

// reworkRow is a commit of the rework: the buttons that move it, what
// becomes of it, and its message, which is typed over to change it, the
// rest of it under its first line.
func (a *App) reworkRow(c *ui.Context, d *rework, i int, labels []string) {
	t := c.Theme()
	row := &d.rows[i]
	rc := c.Key(row.Hash)
	line := ui.Column(rc).Gap(4).Padding(3, 6).Radius(6).FillWidth()
	pushed := i >= len(d.rows)-d.pushed
	switch {
	case d.dragged == row.Hash:
		// Held by the pointer: it goes where the pointer does, over the
		// others.
		line.Translate(0, d.dragY).ZIndex(1).Background(theme.Mix(t.Background, t.Text, 0.12)).
			Shadow(0, fs(2), fs(10), 0, ui.RGBA(0, 0, 0, 110))
	case pushed:
		line.Background(theme.Mix(t.Background, t.Warning, 0.22))
	}
	d.heights[row.Hash] = line.Bounds().H + 2 // with the room between two rows
	var first ui.Element
	line.Children(func() {
		first = ui.Row(rc.Key("first")).Gap(8).AlignItems(ui.Center).FillWidth()
		if row.action == git.Reword {
			a.askBody(row)
			// The message it gets, whole and in one place under the one
			// it has, which stays in the row: its first line over the
			// rest, under the words that say what the two are.
			// Its title and the rest, each where it is written, together
			// under the words that say what they take the place of.
			ui.Column(rc.Key("rest")).Gap(4).FillWidth().Padding(2, 0, 3, 0).Children(func() {
				ui.Text(rc, locales.ReworkNewMessage()).FontSize(fs(11)).Bold().TextColor(t.TextMuted)
				ui.TextInput(rc, &row.subject).Label(locales.ReworkFirstLine()).Placeholder(locales.ReworkFirstLine()).FillWidth()
				if row.known {
					ui.TextArea(rc.Key("body"), &row.body).Label(locales.ReworkBody()).Placeholder(locales.ReworkBody()).
						Height(fs(66)).FillWidth()
				}
			})
		}
	})
	first.Children(func() {
		// The grip: dragged up or down, the row changes places with the
		// one it passes the middle of.
		grip := ui.Text(rc.Key("grip"), "⠿").Role(ui.RoleButton).Label(locales.ReworkDrag()).Tooltip(locales.ReworkDrag()).
			TextColor(t.TextMuted).Padding(2, 4).Radius(4).Cursor(ui.CursorGrab)
		if grip.Hovered() || d.dragged == row.Hash {
			grip.Background(theme.Mix(t.Background, t.Text, 0.12))
		}
		if _, dy, ok := grip.Dragged(); ok {
			if d.dragged != row.Hash {
				d.dragged, d.dragY = row.Hash, 0
			}
			d.dragY += dy
			to := i + 1
			if d.dragY < 0 {
				to = i - 1
			}
			// Past the middle of the next row, which may be higher, the
			// two change places.
			height := float32(0)
			if to >= 0 && to < len(d.rows) {
				height = d.heights[d.rows[to].Hash]
			}
			if height > 2 && max(d.dragY, -d.dragY) > height/2 {
				if d.dragY > 0 {
					d.dragY -= height
				} else {
					d.dragY += height
				}
				a.later(func() { d.rows[i], d.rows[to] = d.rows[to], d.rows[i] })
			}
		} else if d.dragged == row.Hash && !grip.Pressed() {
			d.dragged = ""
		}
		move := func(label, tip string, to int) {
			if unlessTip(rc, ui.Button(rc.Key(label), label).Label(tip), tip, either(why(to < 0, locales.OffTop()), why(to >= len(d.rows), locales.OffBottom()))).Clicked() {
				a.later(func() { d.rows[i], d.rows[to] = d.rows[to], d.rows[i] })
			}
		}
		move("↑", locales.ReworkUp(), i-1)
		move("↓", locales.ReworkDown(), i+1)
		chosen := labels[slices.Index(reworkActions, row.action)]
		if ui.Select(rc, &chosen, labels).Label(locales.ReworkAction()).Width(fs(190)).Changed() {
			row.action = reworkActions[slices.Index(labels, chosen)]
		}
		switch row.action {
		case git.Reword:
			// Struck out, as what goes: what takes its place is under it.
			ui.Text(rc, row.Subject).Grow(1).Shrink(1).MaxLines(1).TextColor(t.TextMuted).Strikethrough()
		case git.Drop:
			ui.Text(rc, row.Subject).Grow(1).Shrink(1).MaxLines(1).TextColor(t.TextMuted).Strikethrough()
		default:
			ui.Text(rc, row.Subject).Grow(1).Shrink(1).MaxLines(1)
		}
		if pushed {
			ui.Text(rc, locales.ReworkPushedMark()).FontSize(fs(11)).TextColor(t.Warning).Shrink(0)
		}
		ui.Text(rc, row.Hash[:7]).Font(mono()).FontSize(fs(12)).TextColor(t.TextMuted)
	})
}
