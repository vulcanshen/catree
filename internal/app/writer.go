package app

import (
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
// of an editor of code is around them.
func (a *App) writerView(c *ui.Context, key string, w *writer, hint string, off bool, high float32) {
	t := c.Theme()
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
	ui.Column(c.Key(key)).Height(high).FillWidth().Padding(4, 6).Radius(6).Clip().
		Background(theme.Mix(t.Background, t.Text, 0.06)).Children(func() {
		editor.View(c, st).Fill()
	})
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
