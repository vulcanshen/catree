// Catree is a git GUI.
//
//	catree [repository...]
package main

import (
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/app"
	"github.com/vulcanshen/catree/internal/settings"
	"github.com/vulcanshen/catree/internal/theme"
)

func main() {
	s := app.NewShell()
	mygo.App.WhenReady(func() {
		// The user's choices are kept with the app's data.
		if dir, err := mygo.App.Path(mygo.PathUserData); err == nil {
			file := filepath.Join(dir, "settings.json")
			s.Settings = settings.Load(file)
			// And the themes the user added, beside those that come with it.
			themes, problems := theme.Load(filepath.Join(dir, "themes"))
			s.Themes = append(s.Themes, themes...)
			for _, err := range problems {
				log.Print("theme ", err)
			}
			// The language chosen, which MyGo keeps too, is shown from the
			// first frame.
			if s.Settings.Language != "" {
				mygo.App.SetLocale(s.Settings.Language)
			}
			s.OnSettings = func(set settings.Settings) {
				if err := settings.Save(file, set); err != nil {
					log.Print(err)
				}
			}
		}
		s.SetLocale = mygo.App.SetLocale
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:     "Catree",
			Width:     1400,
			Height:    860,
			MinWidth:  800,
			MinHeight: 480,
			StateKey:  "main",
			Content:   ui.View(s.View),
		})
		s.Go = func(f func()) { go f() }
		s.Post = win.Update
		s.OnTitle = func(name string) {
			if name == "" {
				win.SetTitle("Catree")
			} else {
				win.SetTitle(name + " — Catree")
			}
		}
		s.PickFolder = func() string {
			paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: win, Directory: true})
			if err != nil || len(paths) == 0 {
				return ""
			}
			return paths[0]
		}
		// The repositories named, or those open the last time.
		if len(os.Args) > 1 {
			for _, dir := range os.Args[1:] {
				if err := s.Open(dir); err != nil {
					log.Print(err)
				}
			}
		} else {
			s.Restore()
		}
		// Files change while the user is in an editor or a terminal: the
		// window looks again when it gets the focus, and every couple of
		// seconds while it has it.
		win.OnFocus(s.Tick)
		go func() {
			for range time.Tick(2 * time.Second) {
				if win.IsFocused() {
					win.Update(s.Tick)
				}
			}
		}()
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
