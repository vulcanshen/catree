package app

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/vulcanshen/catree/internal/theme"
	"github.com/vulcanshen/catree/locales"
)

// A writer is where the user writes what a host shows as Markdown: what
// is written is colored as Markdown while it is written.
type writer struct {
	st editor.State
}

func newWriter(text string) *writer {
	w := &writer{}
	w.set(text)
	return w
}

// text is what is written.
func (w *writer) text() string {
	if w == nil || w.st.Buffer == nil {
		return ""
	}
	return w.st.Buffer.String()
}

// set writes text in the place of what is written.
func (w *writer) set(text string) {
	b := editor.NewBuffer(text)
	b.SetLanguage(editor.LanguageNamed("markdown"))
	w.st.Buffer = b
}

// writerView shows a writer, high DIPs high: its lines wrap, and nothing
// of an editor of code is around them. Over it, the user goes from what
// is written to how it will read and back: while reading is set, what
// is written shows there as it will read, as high, and scrolls.
func (a *App) writerView(c *ui.Context, key string, w *writer, hint string, off bool, high float32, reading *bool) {
	ui.Column(c.Key(key + "-with")).Gap(6).FillWidth().Children(func() {
		// With nothing written there is nothing to read: it stays on
		// writing, and says why under the pointer.
		none := strings.TrimSpace(w.text()) == ""
		read := 0
		if *reading && !none {
			read = 1
		}
		row, tip := ui.Row(c.Key(key+"-switch")).FontSize(fs(11)), ""
		if none {
			row.Opacity(0.6)
			tip = locales.OffNothingToRead()
		}
		row.Children(func() {
			if chooseWordsTip(c.Key(key+"-read"), &read, locales.PreviewTitle(), tip, locales.PreviewEdit(), locales.PreviewTitle()) && !none {
				*reading = read == 1
			}
		})
		a.written(c, key, w, hint, off, high, reading)
	})
}

// written is the field of a writer, or what is written in it as it
// will read.
func (a *App) written(c *ui.Context, key string, w *writer, hint string, off bool, high float32, reading *bool) {
	t := c.Theme()
	if strings.TrimSpace(w.text()) == "" {
		*reading = false // nothing to read
	}
	if *reading {
		ui.Scroll(c.Key(key + "-read")).Height(high).FillWidth().Radius(6).Label(locales.PreviewTitle()).
			Background(theme.Mix(t.Background, t.Text, 0.06)).Children(func() {
			ui.Column(c).Padding(6, 10).FillWidth().Children(func() {
				a.prose(c, w.text())
			})
		})
		return
	}
	st := &w.st
	if st.Buffer == nil {
		w.set("")
	}
	st.Theme = a.look.editor
	st.Font = ui.Font{Family: mono(), Size: fs(12)}
	st.SoftWrap, st.LineNumbers = true, editor.LineNumbersOff
	st.NoFolding, st.NoIndentGuides, st.NoActiveLine, st.NoScrollPastEnd = true, true, true, true
	st.ScrollMargin = -1
	st.Placeholder, st.Label, st.ReadOnly = hint, hint, off
	box := ui.Column(c.Key(key)).Height(high).FillWidth().Padding(4, 6).Radius(6).Clip().
		Background(theme.Mix(t.Background, t.Text, 0.06))
	box.Children(func() {
		editor.View(c, st).Fill()
	})
	if box.FocusWithin() {
		a.writing = true // its keys are its own: Cmd+Z takes back typing
	}
}

// The least a field the user may make higher is high.
const leastHigh = 48

// grip is the bar a field is made higher or lower by: dragged the way
// grows points, 1 for down and -1 for up, the field grows. high is what
// the user chose, 0 until they did, and usual what it is until then; a
// double click puts it back. It returns how high the field is.
func (a *App) grip(c *ui.Context, key string, high *float32, usual, grows float32) float32 {
	t := c.Theme()
	now := *high
	if now == 0 {
		now = usual
	}
	bar := ui.Row(c.Key(key)).Height(7).FillWidth().Justify(ui.Center).AlignItems(ui.Center).
		Role(ui.RoleButton).Label(locales.GripResize()).Tooltip(locales.GripResize()).Cursor(ui.CursorResizeNS)
	_, dy, held := bar.Dragged()
	if held {
		now = min(max(now+grows*dy, fs(leastHigh)), fs(600))
		*high = now
	}
	if bar.DoubleClicked() {
		*high, now = 0, usual
	}
	bar.Children(func() {
		line := ui.Box(c).Size(fs(36), 3).Radius(2).Background(theme.Mix(t.Background, t.Text, 0.18))
		if held || bar.Hovered() {
			line.Background(t.Accent)
		}
	})
	return now
}
