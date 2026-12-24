// Catree is a git GUI.
//
//	catree [repository...]
package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/ai"
	"github.com/vulcanshen/catree/internal/app"
	"github.com/vulcanshen/catree/internal/applog"
	"github.com/vulcanshen/catree/internal/forge"
	"github.com/vulcanshen/catree/internal/git/bundled"
	"github.com/vulcanshen/catree/internal/settings"
	"github.com/vulcanshen/catree/internal/theme"
	"github.com/vulcanshen/catree/internal/update"
	"github.com/vulcanshen/catree/locales"
)

// The version is that of mygo.json, which the app packaged is told, and
// the app run from its sources reads here.
//
//go:embed mygo.json
var config []byte

func main() {
	// Run from the sources, the app keeps its settings apart from those of
	// the app installed: where CATREE_DATA says.
	if dir := os.Getenv("CATREE_DATA"); dir != "" {
		mygo.App.SetPath(mygo.PathUserData, dir)
	}
	// One Catree at a time has the settings: started again, the one that
	// runs is shown, with what this one was started for. With settings of
	// its own, as from the sources and in tests, it runs beside.
	if os.Getenv("CATREE_DATA") == "" && !mygo.App.RequestSingleInstanceLock() {
		return
	}
	var started again
	mygo.App.OnSecondInstance(started.came)
	s := app.NewShell()
	if s.Version = mygo.App.Version(); s.Version == "" {
		var c struct{ Version string }
		json.Unmarshal(config, &c)
		s.Version, s.FromSource = c.Version, true
	}
	mygo.App.WhenReady(func() {
		// The git that ships with the app is the one it runs; its terminal
		// is the user's shell, with the git that finds. From the sources
		// there may be none to ship: the git of the computer runs then.
		res, _ := mygo.App.Path(mygo.PathResources)
		if res != "" {
			bundled.Use(os.Getenv(bundled.Env), filepath.Join(res, "git"), filepath.Join(res, runtime.GOOS+"-"+runtime.GOARCH, "git"))
		} else {
			bundled.Use(os.Getenv(bundled.Env))
		}
		log.Print("git: ", bundled.Git())
		// The user's choices are kept with the app's data.
		if dir, err := mygo.App.Path(mygo.PathUserData); err == nil {
			file := filepath.Join(dir, "settings.json")
			s.Settings = settings.Load(file)
			// What fails is kept there too, without the secrets the app
			// holds.
			s.Log = applog.Open(filepath.Join(dir, "log.jsonl"))
			s.Log.Secrets = knownSecrets
			s.About = aboutSystem
			// And the themes the user added, beside those that come with it.
			s.ThemesDir = filepath.Join(dir, "themes")
			themes, problems := theme.Load(s.ThemesDir)
			s.Themes = append(s.Themes, themes...)
			for _, err := range problems {
				log.Print("theme ", err)
			}
			// The language chosen, which MyGo keeps too, is shown from the
			// first frame.
			if s.Settings.Language != "" {
				mygo.App.SetLocale(s.Settings.Language)
			}
			// The pictures of authors are kept there too.
			avatars := &forge.Avatars{Dir: filepath.Join(dir, "avatars"), Token: token}
			if os.Getenv("CATREE_TRACE_AVATARS") != "" {
				// To find why a picture does not show: what is asked, and
				// what comes of it, on the standard error.
				avatars.Trace = log.Printf
			}
			anywhere := *avatars
			anywhere.Gravatar = true
			s.Pictures.Lookup = func(repo forge.Repo, email, commit string, any bool) ([]byte, error) {
				ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
				defer cancel()
				if any {
					return anywhere.Lookup(ctx, repo, email, commit)
				}
				return avatars.Lookup(ctx, repo, email, commit)
			}
			s.Pictures.At = func(repo forge.Repo, key, address string, any bool) ([]byte, error) {
				ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
				defer cancel()
				if any {
					return anywhere.LookupAt(ctx, repo, key, address)
				}
				return avatars.LookupAt(ctx, repo, key, address)
			}
			// The system is told whether the theme chosen is a light or a
			// dark one, so that what it draws itself is drawn for it: the
			// buttons of the window on Windows, the menus, the dialogs.
			// With no theme chosen, the app follows the system instead.
			appearance := func(set settings.Settings) {
				source := mygo.ThemeSystem
				for _, th := range s.Themes {
					if th.Name == set.Theme {
						source = mygo.ThemeLight
						if th.Dark {
							source = mygo.ThemeDark
						}
					}
				}
				if mygo.Theme.Source() != source {
					mygo.Theme.SetSource(source)
				}
			}
			appearance(s.Settings)
			s.OnSettings = func(set settings.Settings) {
				appearance(set)
				if err := settings.Save(file, set); err != nil {
					log.Print(err)
					s.NotSaved(err)
				}
			}
		}
		// The user's accounts on the hosts: their tokens are the system's
		// to keep.
		// Who is asked for text: the key is the system's to keep too.
		s.AI.Key, s.AI.Save = aiKey, saveAIKey
		// Which version is the latest: asked of where they are published,
		// once a day unless the user said not to, and when they ask.
		// From the Microsoft Store, the Store brings them: nothing is asked.
		// Where a tool installed the app, its command brings them.
		if exe, err := os.Executable(); err == nil {
			s.Updates.Command = update.Command(runtime.GOOS, exe, func(path string) bool {
				_, err := os.Stat(path)
				return err == nil
			})
		}
		if s.Updates.Store = fromStore(); !s.Updates.Store {
			s.Updates.Latest = func() (string, string, error) {
				ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
				defer cancel()
				return update.Latest(ctx, nil, update.Releases)
			}
		}
		s.AI.Models = func(base, key string) ([]string, error) {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			return ai.Models(ctx, nil, base, key)
		}
		s.AI.Ask = func(ctx context.Context, q ai.Question, sofar func(string)) (string, error) {
			ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
			defer cancel()
			return ai.Ask(ctx, nil, q, sofar)
		}
		s.Accounts.ClientIDs = clientIDs
		s.Accounts.Token, s.Accounts.SignIn, s.Accounts.SignOut = token, signIn, signOut
		s.Accounts.Save = saveToken
		s.Accounts.Login = func(kind forge.Kind, host, token string) (string, error) {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			return forge.Login(ctx, nil, kind, host, token)
		}
		s.Accounts.Pulls = func(repo forge.Repo, sofar func([]forge.Pull)) ([]forge.Pull, error) {
			// Long enough for the many pages of a repository with many.
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			return forge.Pulls(ctx, nil, repo, token(repo.Host), sofar)
		}
		s.Accounts.Past = func(repo forge.Repo, state string, page int) ([]forge.Pull, bool, error) {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			return forge.Past(ctx, nil, repo, token(repo.Host), state, page)
		}
		s.Accounts.Repos = func(kind forge.Kind, host string, sofar func([]forge.Listed)) ([]forge.Listed, error) {
			tok := token(host)
			if tok == "" {
				return nil, nil
			}
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			return forge.Repos(ctx, nil, kind, host, tok, sofar)
		}
		within := func() (context.Context, context.CancelFunc) {
			return context.WithTimeout(context.Background(), 30*time.Second)
		}
		s.Accounts.Detail = func(repo forge.Repo, number int) (*forge.PullDetail, error) {
			ctx, cancel := within()
			defer cancel()
			return forge.Detail(ctx, nil, repo, token(repo.Host), number)
		}
		s.Accounts.Open = func(repo forge.Repo, n forge.NewPull) (*forge.Pull, error) {
			ctx, cancel := within()
			defer cancel()
			return forge.Open(ctx, nil, repo, token(repo.Host), n)
		}
		s.Accounts.Merge = func(repo forge.Repo, number int, how string) error {
			ctx, cancel := within()
			defer cancel()
			return forge.Merge(ctx, nil, repo, token(repo.Host), number, how)
		}
		s.Accounts.Comments = func(repo forge.Repo, number int) ([]forge.Comment, error) {
			ctx, cancel := within()
			defer cancel()
			return forge.Comments(ctx, nil, repo, token(repo.Host), number)
		}
		s.Accounts.Say = func(repo forge.Repo, number int, what, body string) error {
			ctx, cancel := within()
			defer cancel()
			return forge.Say(ctx, nil, repo, token(repo.Host), number, what, body)
		}
		s.Accounts.LineComments = func(repo forge.Repo, number int) ([]forge.LineComment, error) {
			ctx, cancel := within()
			defer cancel()
			return forge.LineComments(ctx, nil, repo, token(repo.Host), number)
		}
		s.Accounts.SayOnLine = func(repo forge.Repo, d *forge.PullDetail, at forge.Place, thread, body string) error {
			ctx, cancel := within()
			defer cancel()
			return forge.SayOnLine(ctx, nil, repo, token(repo.Host), d, at, thread, body)
		}
		s.Accounts.Resolve = func(repo forge.Repo, number int, thread string, resolved bool) error {
			ctx, cancel := within()
			defer cancel()
			return forge.Resolve(ctx, nil, repo, token(repo.Host), number, thread, resolved)
		}
		s.Accounts.Apply = func(repo forge.Repo, d *forge.PullDetail, path string, sg forge.Suggestion, credit string) error {
			ctx, cancel := within()
			defer cancel()
			return forge.Apply(ctx, nil, repo, token(repo.Host), d, path, sg, credit)
		}
		s.Accounts.Review = func(repo forge.Repo, d *forge.PullDetail, drafts []forge.Draft) error {
			ctx, cancel := within()
			defer cancel()
			return forge.SendReview(ctx, nil, repo, token(repo.Host), d, drafts)
		}
		s.Accounts.SetDraft = func(repo forge.Repo, d *forge.PullDetail, draft bool) error {
			ctx, cancel := within()
			defer cancel()
			return forge.SetDraft(ctx, nil, repo, token(repo.Host), d, draft)
		}
		s.OpenURL = func(address string) {
			if err := mygo.Shell.OpenExternal(address); err != nil {
				log.Print(err)
			}
		}
		// The tabs are the title bar: the window has none of its own.
		// As large the first time as the display has room for, at most:
		// on a small one it would reach past the foot of the screen.
		width, height := firstSize(mygo.Screen.Displays())
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:         "Catree",
			TitleBarStyle: mygo.TitleBarHidden,
			Width:         width,
			Height:        height,
			MinWidth:      800,
			MinHeight:     480,
			StateKey:      "main",
			Content:       ui.View(s.View),
		})
		// The menu bar, in the language shown: Close closes a tab before
		// it closes the window, and the tabs have the usual keys.
		setMenu := func() {
			do := func(fn func()) func(*mygo.MenuItem, *mygo.Window) {
				return func(*mygo.MenuItem, *mygo.Window) { win.Update(fn) }
			}
			mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
				{Role: mygo.RoleAppMenu},
				{Label: locales.MenuFile(), Submenu: []*mygo.MenuItem{
					{Label: locales.OpenRepository(), Accelerator: "CmdOrCtrl+O", Click: do(s.Pick)},
					{Label: locales.CloneRepository(), Accelerator: "CmdOrCtrl+Shift+O", Click: do(s.AskClone)},
					mygo.Separator(),
					{Label: locales.MenuCloseTab(), Accelerator: "CmdOrCtrl+W", Click: do(func() {
						if !s.CloseActive() {
							win.Close()
						}
					})},
				}},
				{Role: mygo.RoleEditMenu},
				// Not the menu as it comes: its items that zoom take Cmd
				// with = and - and do nothing in a window like this one.
				{Role: mygo.RoleViewMenu, Submenu: []*mygo.MenuItem{
					{Label: locales.MenuLargerText(), Accelerator: "CmdOrCtrl+=", Click: do(func() { s.Zoom(true) })},
					{Label: locales.MenuSmallerText(), Accelerator: "CmdOrCtrl+-", Click: do(func() { s.Zoom(false) })},
					mygo.Separator(),
					{Role: mygo.RoleToggleFullScreen},
				}},
				{Role: mygo.RoleWindowMenu, Submenu: []*mygo.MenuItem{
					{Role: mygo.RoleMinimize},
					{Role: mygo.RoleZoom},
					mygo.Separator(),
					{Label: locales.MenuNextTab(), Accelerator: "Ctrl+Tab", Click: do(func() { s.Next(1) })},
					{Label: locales.MenuPreviousTab(), Accelerator: "Ctrl+Shift+Tab", Click: do(func() { s.Next(-1) })},
				}},
			}))
		}
		setMenu()
		s.SetLocale = func(tag string) {
			mygo.App.SetLocale(tag)
			setMenu()
		}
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
		themeFiles := []mygo.FileFilter{{Name: "JSON", Extensions: []string{"json"}}}
		s.PickTheme = func() string {
			paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: win, Filters: themeFiles})
			if err != nil || len(paths) == 0 {
				return ""
			}
			return paths[0]
		}
		s.SaveLog = func(name string) string {
			path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: win, DefaultPath: name,
				Filters: []mygo.FileFilter{{Name: "Text", Extensions: []string{"txt"}}}})
			if err != nil {
				return ""
			}
			return path
		}
		s.SaveTheme = func(name string) string {
			path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: win, DefaultPath: name, Filters: themeFiles})
			if err != nil {
				return ""
			}
			return path
		}
		s.Watch = func(dir string, changed func(still bool)) func() {
			return watch(dir, func(still bool) { win.Update(func() { changed(still) }) })
		}
		// The repositories open the last time, then those named, the last
		// of which is shown.
		s.Restore()
		for _, dir := range os.Args[1:] {
			if err := s.Open(dir); err != nil {
				log.Print(err)
			}
		}
		// Files change while the user is in an editor or a terminal: the
		// window looks again when it gets the focus, and every couple of
		// seconds, for what the watches of the repositories do not tell.
		started.ready(func(args []string, dir string) {
			win.Update(func() { s.OpenFrom(args, dir) })
			if win.IsMinimized() {
				win.Restore()
			}
			win.Show()
			win.Focus()
		})
		win.OnFocus(s.Tick)
		go func() {
			for range time.Tick(2 * time.Second) {
				win.Update(s.Tick)
			}
		}()
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// firstSize is how large the window is the first time it opens: 1400 by
// 860, or as much of that as the primary display has room for beside its
// menu bar, Dock and taskbar. It is no smaller than the window may be made.
func firstSize(displays []mygo.Display) (width, height int) {
	width, height = 1400, 860
	for _, d := range displays {
		if d.Primary && d.WorkArea.Width > 0 && d.WorkArea.Height > 0 {
			width, height = min(width, d.WorkArea.Width), min(height, d.WorkArea.Height)
		}
	}
	return max(width, 800), max(height, 480)
}

// again is what the app was started again with: shown at once in the
// window, and kept for it until it is there. It is told from before the
// app runs, since the other one has gone by then, taking for shown what
// nobody listened for.
type again struct {
	sync.Mutex
	show func(args []string, dir string)
	held []func()
}

func (a *again) came(args []string, dir string) {
	a.Lock()
	show := a.show
	if show == nil {
		a.held = append(a.held, func() { a.show(args, dir) })
	}
	a.Unlock()
	if show != nil {
		show(args, dir)
	}
}

func (a *again) ready(show func(args []string, dir string)) {
	a.Lock()
	a.show = show
	held := a.held
	a.held = nil
	a.Unlock()
	for _, f := range held {
		f()
	}
}
