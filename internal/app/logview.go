package app

import (
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/applog"
	"github.com/vulcanshen/catree/internal/update"
	"github.com/vulcanshen/catree/locales"
)

// How high the list of the failures is, and what was said of the one
// chosen under it, before the size of the text: together with the
// words over them and the buttons under, the page of the settings.
const (
	logListH   = 176
	logDetailH = 124
)

// logSettings is the page of the settings that shows what failed: a list
// of the failures, the newest first, what was said of the one chosen
// under it, and the buttons that write them to a file and forget them.
// It is as large whatever it holds: the list scrolls, and so does what
// was said.
func (a *App) logSettings(c *ui.Context) {
	t := c.Theme()
	entries := a.Log.Entries()
	ui.Text(c, locales.LogNote()).FontSize(fs(12)).TextColor(t.TextMuted)

	frame := func(height float32) ui.Element {
		return ui.Column(c).Height(fs(height)).FillWidth().Border(1, t.Border).Radius(6).Clip()
	}
	n := len(entries)
	if a.logRow >= n {
		a.logRow = -1
	}
	frame(logListH).Children(func() {
		if n == 0 {
			message(c, locales.LogEmpty(), t.TextMuted)
			return
		}
		a.logList.Selected = &a.logRow
		// The newest first.
		a.logList.Label = func(i int) string { return entries[n-1-i].Summary }
		a.inList(c).Fill().Children(func() {
			ui.List(c.Key("log"), &a.logList, n).Fill().Padding(2, listInset).Label(locales.SettingsLog()).
				Rows(func(row ui.ListRow) {
					e := entries[n-1-row.Index]
					rc := row.Context
					muted := rc.Theme().TextMuted
					if row.Selected() {
						muted = rc.Theme().AccentText
					}
					ui.Row(rc).Padding(3, 10).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
						ui.Text(rc, e.Time.Local().Format("01-02 15:04:05")).Font(mono()).FontSize(fs(11)).TextColor(muted).Shrink(0)
						ui.Text(rc, e.Kind).Font(mono()).FontSize(fs(11)).Bold().Width(fs(44)).Shrink(0).TextColor(muted)
						ui.Text(rc, e.Summary).Grow(1).Shrink(1).SingleLine()
					})
				})
		})
	})
	frame(logDetailH).Children(func() {
		if a.logRow < 0 || n == 0 {
			message(c, locales.LogChoose(), t.TextMuted)
			return
		}
		ui.Scroll(c.Key("log said " + strconv.Itoa(a.logRow))).Fill().Children(func() {
			ui.Text(c, logSaid(entries[n-1-a.logRow])).Font(mono()).FontSize(fs(11)).Selectable().Padding(8, 10)
		})
	})

	ui.Row(c).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
		color := t.TextMuted
		if a.logFailed {
			color = t.Danger
		}
		ui.Text(c, a.logTold).FontSize(fs(12)).TextColor(color).Grow(1).Shrink(1).Selectable().MaxLines(2)
		export := ui.Button(c.Key("log export"), locales.LogExport())
		clear := ui.Button(c.Key("log clear"), locales.LogClear())
		if n == 0 {
			export.Disabled(true)
			clear.Disabled(true)
			return
		}
		if export.Clicked() {
			a.logExport()
		}
		if clear.Clicked() {
			a.logClearing = true
		}
	})
}

// logClearView asks, over the preferences, whether all that is kept is
// to be cleared: it cannot be had back.
func (a *App) logClearView(c *ui.Context) {
	ui.Modal(c, &a.logClearing, func() {
		ui.Column(c).Gap(12).Width(fs(360)).Children(func() {
			ui.Text(c, locales.LogClearAsk()).FontSize(fs(15)).Bold()
			ui.Text(c, locales.LogClearNote()).FontSize(fs(12)).TextColor(c.Theme().TextMuted)
			ui.Row(c).Gap(8).Justify(ui.End).FillWidth().Children(func() {
				if ui.Button(c.Key("log keep"), locales.DialogCancel()).Clicked() {
					a.logClearing = false
				}
				if ui.Button(c.Key("log clear all"), locales.LogClearAll()).TextColor(c.Theme().Danger).Clicked() {
					a.Log.Clear()
					a.logClearing, a.logRow, a.logTold, a.logFailed = false, -1, "", false
				}
			})
		})
	})
}

// logSaid is all that is kept of a failure, to read and to select.
func logSaid(e applog.Entry) string {
	lines := []string{e.Time.Format(time.RFC3339) + "  " + e.Kind}
	var facts []string
	for _, f := range []struct{ name, value string }{{"vendor", e.Vendor}, {"model", e.Model}, {"reason", e.Reason}} {
		if f.value != "" {
			facts = append(facts, f.name+": "+f.value)
		}
	}
	if e.Code != 0 {
		facts = append(facts, fmt.Sprintf("code: %d", e.Code))
	}
	if e.Took != 0 {
		facts = append(facts, fmt.Sprintf("took: %d ms", e.Took))
	}
	if len(facts) > 0 {
		lines = append(lines, strings.Join(facts, "  "))
	}
	if e.Repo != "" {
		lines = append(lines, "repo: "+e.Repo)
	}
	if e.Command != "" {
		lines = append(lines, "command: "+e.Command)
	}
	lines = append(lines, "", e.Summary)
	if e.Detail != "" && e.Detail != e.Summary {
		lines = append(lines, "", e.Detail)
	}
	return strings.Join(lines, "\n")
}

// logAbout says what the app is and what it runs on, over the failures
// written to a file: what whoever reads them asks first.
func (a *App) logAbout() []string {
	version := "Catree " + a.Version
	how := "a downloaded file"
	switch {
	case a.FromSource:
		how = "its sources"
	case a.Updates != nil && a.Updates.Store:
		how = "the Microsoft Store"
	case a.Updates != nil && a.Updates.Command == update.Brew:
		how = "Homebrew"
	case a.Updates != nil && a.Updates.Command == update.Scoop:
		how = "Scoop"
	}
	about := []string{version, "Installed from " + how, "System: " + runtime.GOOS + "/" + runtime.GOARCH}
	if a.About != nil {
		about = append(about, a.About()...)
	}
	language := a.Settings.Language
	if language == "" {
		language = "the system's"
	}
	return append(about, "Language: "+language)
}

// logExport writes the failures to a file the user chooses, and says
// where, or why it could not.
func (a *App) logExport() {
	if a.SaveLog == nil {
		return
	}
	path := a.SaveLog("catree-log-" + time.Now().Format("20060102-150405") + ".txt")
	if path == "" {
		return
	}
	a.logTold, a.logFailed = locales.LogExported(tilde(path)), false
	f, err := os.Create(path)
	if err == nil {
		err = a.Log.Export(f, a.logAbout())
		if shut := f.Close(); err == nil {
			err = shut
		}
	}
	if err != nil {
		a.logTold, a.logFailed = locales.LogExportFailed(err.Error()), true
	}
}
