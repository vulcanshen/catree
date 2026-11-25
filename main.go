// Catree is a git GUI.
//
//	catree [repository]
package main

import (
	"log"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/app"
	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/internal/settings"
	"github.com/vulcanshen/catree/internal/theme"
)

func main() {
	dir := "."
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}
	repo, err := git.Open(dir)
	if err != nil {
		log.Fatal(err)
	}
	a := app.New(repo)
	mygo.App.WhenReady(func() {
		// The user's choices are kept with the app's data.
		if dir, err := mygo.App.Path(mygo.PathUserData); err == nil {
			file := filepath.Join(dir, "settings.json")
			a.Settings = settings.Load(file)
			// And the themes the user added, beside those that come with it.
			themes, problems := theme.Load(filepath.Join(dir, "themes"))
			a.Themes = append(a.Themes, themes...)
			for _, err := range problems {
				log.Print("theme ", err)
			}
			// The language chosen, which MyGo keeps too, is shown from the
			// first frame.
			a.SetLocale = mygo.App.SetLocale
			if a.Settings.Language != "" {
				mygo.App.SetLocale(a.Settings.Language)
			}
			a.OnSettings = func(s settings.Settings) {
				if err := settings.Save(file, s); err != nil {
					log.Print(err)
				}
			}
		}
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:     filepath.Base(repo.Dir) + " — Catree",
			Width:     1400,
			Height:    860,
			MinWidth:  800,
			MinHeight: 480,
			StateKey:  "main",
			Content:   ui.View(a.View),
		})
		a.Go = func(f func()) { go f() }
		a.Post = win.Update
		a.Load()
		// Files change while the user is in an editor or a terminal.
		win.OnFocus(a.Refresh)
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
