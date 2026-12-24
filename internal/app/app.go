// Package app is Catree's window for one repository: the refs on the
// left, the commit graph in the middle, and the commit selected on the
// right, whose files open as diffs in place of the graph. The graph's
// first row is the changes not yet committed, when there are any, and
// selecting it turns the right panel into the staging area. What the app
// does to the repository is kept in a log, and undone from the toolbar.
package app

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"

	"github.com/vulcanshen/catree/internal/applog"
	"github.com/vulcanshen/catree/internal/forge"
	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/internal/graph"
	"github.com/vulcanshen/catree/internal/oplog"
	"github.com/vulcanshen/catree/internal/settings"
	"github.com/vulcanshen/catree/internal/theme"
	"github.com/vulcanshen/catree/locales"
)

// wipKey names the row of uncommitted changes, where commits have hashes.
const wipKey = "\x00wip"

// An App is the state of the window.
type App struct {
	// Go runs work off the UI thread, and Post runs what it found on it.
	// Both run at once by default, as tests want; the window sets them.
	Go   func(func())
	Post func(func())
	// Hosted, when set, is told that the host of the repository is known,
	// or another than it was.
	Hosted func()

	// Settings are the user's choices, and OnSettings is called when the
	// window changes them, to keep them.
	Settings   settings.Settings
	OnSettings func(settings.Settings)
	// Latest gives the settings as they are now, for what is answered to
	// a repository that is not the one shown.
	Latest      func() settings.Settings
	settingsUI  bool // the dialog is open
	settingsTab int  // the page of the dialog shown
	// Pictures are those of the authors, nil for none but their letters,
	// and forge is where the repository is hosted, which is asked first.
	Pictures *Pictures
	forge    forge.Repo
	remotes  []git.RemoteAt
	// Accounts are the user's on the hosts, nil for none to set.
	Accounts *Accounts
	// AI is how a model is asked, nil when none can be.
	AI *AI
	// The dialog of what is set for the repository shown.
	repoSettingsUI  bool
	repoSettingsTab int
	// A model writing the commit message: while it does, the way to stop
	// it; what was written before, and whether that can be put back; why
	// it did not come; and that it is of a part of what is staged.
	aiWriting    bool
	aiStop       func()
	aiWas        string
	aiCanPutBack bool
	aiErr        string
	aiCut        bool
	// aiSwitched says that another answered than the first asked, who
	// did not: "" when the first did.
	aiSwitched string
	// OpenURL opens a page in the user's browser.
	OpenURL func(address string)
	// Log keeps what failed, nil to keep nothing; SaveLog and About are
	// the window's: see Shell.
	Log     *applog.Log
	SaveLog func(name string) string
	About   func() []string
	// The page of the settings that shows the log: its list and the
	// failure chosen in it, -1 for none; that the user is asked whether
	// to forget them all; and what the last export said, a failure or not.
	logList     ui.ListState
	logRow      int
	logClearing bool
	logTold     string
	logFailed   bool
	// Version is the version of the app, and FromSource whether it runs
	// from its sources, not packaged.
	Version    string
	FromSource bool
	// Updates is what is known of the versions published, the window's.
	Updates *Updates
	// OpenDir opens the repository of a directory in a tab of its own.
	OpenDir func(dir string)
	// PickFolder asks the user for a directory, \"\" when none is chosen.
	PickFolder func() string
	// The requests to merge that are open on the host, when they were
	// asked for, and whether they are being.
	pulls       []forge.Pull
	pullsAt     time.Time
	pullsAsking bool
	// How high the user made the fields they write in, 0 for as they come:
	// the commit's message, what is said on a request, and what one opens with.
	messageHigh, sayHigh, bodyHigh float32
	// Where the commit's message is written: it follows message, which
	// the rest of the app reads and sets, and messageWas is what the two
	// last agreed on. messageRead: it shows as it will read.
	messageIn   *writer
	messageWas  string
	messageRead bool
	writing     bool // a field the user writes in has the keys, as the frame found so far
	openPull    int  // the request the file shown is of, 0 for none
	pullsOf     int  // counts the times they changed on the host, as far as the app knows
	// pullsTab is which of them the screen shows, and past those open no
	// longer that were read for it, merged and closed; pastOf counts the
	// times they were set aside to be read anew.
	pullsTab int
	past     [2]past
	pastOf   int
	progress string   // how far git says what is under way is
	viewing  *viewing // the request shown in the right panel, nil for none
	// kept are the requests no longer shown that have something kept to
	// be sent, or being sent, by their numbers: shown again, each is as
	// it was left. See view.
	kept map[int]*viewing
	// keptAt is where the repository was last known to be hosted, which
	// the requests shown and kept are of: not read for once, it is there
	// still.
	keptAt forge.Repo
	// draftsOn is what the file of what was kept for requests has, by
	// request, once it was read.
	draftsOn   map[string][]lineDraft
	draftsRead bool
	// draftsRetry is when a file that could not be written is written
	// again, and draftsOff that it could not be read: not written over.
	draftsRetry time.Time
	draftsStale bool
	draftsOff   bool
	markdown    markdown.Options
	// codeMarkdown is how lines of code are shown in their colors where
	// no diff shows them.
	codeMarkdown markdown.Options
	drafting     drafting // the dialog that opens one
	// SetLocale shows the app in a language, the system's for "".
	SetLocale        func(tag string)
	fonts, codeFonts []string // the families of the system, once asked
	// Themes are those to choose from: the ones that come with the app,
	// and after them the user's.
	Themes []theme.Theme
	look   look // the theme in use, as the window draws with it
	// ThemesDir is where the user's themes are kept, "" when nowhere;
	// OnThemes is called when one is added or taken away. PickFile asks
	// the user for a theme's file to read, and SaveFile for one to write,
	// of a name offered: "" when none is chosen.
	ThemesDir string
	OnThemes  func([]theme.Theme)
	PickFile  func() string
	SaveFile  func(name string) string
	profiles  profiles // the theme changed in the settings

	repo   *git.Repo
	err    error      // of reading the repository
	ops    *oplog.Log // what the app did, to undo; nil when it cannot be kept
	notice string     // why the last undo or redo was refused

	commits []git.Commit
	rowOf   map[string]int // a commit's place in commits
	loaded  bool           // every commit is read
	loading atomic.Int64   // counts the loads, so that an older one stops: read off the UI thread too
	graph   graph.Graph    // of the uncommitted changes, if any, then the commits
	namer   graph.Namer    // which branch each commit is on
	// The line the graph keeps in its first lane: that of the main branch
	// when all, else that of the ref last chosen in the sidebar, by name,
	// or of the commit checked out when none was.
	all bool
	// hidden are the refs whose lines the graph leaves out, and solo
	// those it shows alone when there are any: by the names git knows
	// them by. They last as long as the repository is open.
	hidden, solo map[string]bool
	pinned       string
	tags         []string // the branches of the graph's tags, by number
	tagOf        map[string]int32
	// The color of each branch is its place among the lanes of the theme,
	// taken as the branch first shows and kept while the window is open:
	// no two branches have the same, whatever comes and goes.
	place  map[string]int
	lanes  []ui.Color // the colors of the theme for branches, as many as places
	theme  *theme.Theme
	list   ui.ListState
	chosen int // the row selected, -1 for none
	// picks are the rows chosen when several are, with Cmd or Shift, by
	// their commits: what their menu acts on together.
	picks ui.Selection[string]
	// noticeWhole: all of what went wrong shows, over the window.
	noticeWhole bool
	// AtOnce is how many commits are read before git is left to wait, 0
	// for commitsAtOnce. reading is the history being read, more whether
	// there are commits of it not read yet, and seek one of them to go to
	// when it is.
	AtOnce  int
	reading *reading
	more    bool
	seek    string
	// over tells the next Load to leave what shows until all is read.
	// glide is the rows of the graph moving to their places rather than
	// leaping there: from when another history is asked for (gliding),
	// which the list must know its rows before, until a while after it
	// came (glideCame), which is glideEnd.
	over     bool
	glide    int
	glideEnd time.Time
	// first is the commit chosen first of those chosen together: the
	// base of what differs between two, and the one Escape goes back to.
	first string
	// keptAs is what was last written of what the window remembers of
	// the repository, so that it is written only when it changed.
	keptAs string

	head   string            // the commit checked out
	status []git.StatusEntry // the uncommitted changes
	wip    bool              // they have a row, the graph's first
	// Of the fetch in the background: when the last one began, and that
	// it failed, as for want of a password, which it does not ask for.
	fetched     time.Time
	fetchFailed bool
	fetching    bool   // one in the background has not ended
	fetchErr    string // why, as explain says it
	// The remotes git said it could not fetch: all of them when it named
	// none.
	fetchOf []string
	// How wide the sidebar and the right panel show, as last laid out:
	// less than their widths while they slide shut or open.
	shownLeft, shownRight float32
	refreshing            bool   // Refresh is reading the repository
	stale                 bool   // files changed while it could not read it
	unwatch               func() // stops the watch of its files, nil without one
	// doing is the merge, or the like, stopped at conflicts; it has the
	// row of the changes too, where it is concluded or given up.
	doing git.Progress

	refs   []git.Ref
	refsAt map[string][]git.Ref
	side   []sideRow
	// The directories the repository is checked out in, and the
	// repositories it keeps in directories of its own.
	trees []git.Worktree
	subs  []git.Submodule
	// clash is, by branch, the files pulling it would leave in conflict.
	clash  map[string][]string
	sideUI ui.ListState
	// sideways tells that the graph is laid across, its commits side by
	// side with their files under them, and wide is what it keeps so.
	sideways bool
	wide     acrossState
	// shownAt is the row chosen as the list has it, while the search
	// leaves out of it what it did not find.
	shownAt  int
	shownSet int  // what the app last told the list it was
	shownOn  bool // the list had the commits found alone when last drawn
	sideRow  int
	// sideFold is, by its key, whether a title or a folder of the sidebar
	// is shut, where the user said; sideFind what is looked for there,
	// while sideFinding, and sideFocus whether the user is in it.
	sideFold     map[string]bool
	sideFinder   finder
	sideFound    string // what the rows were last laid for
	sideHits     []int  // the rows of the refs found, in their order
	sideFinding  bool
	sideFindHeld bool // the field had the focus when last drawn
	sideFocus    bool

	detail    *git.Detail
	detailFor string // the commit the right panel shows, or is reading
	// between is what differs between the two commits chosen, when two
	// are: the right panel shows it in place of a commit.
	between      *between
	betweenFiles ui.ListState
	betweenRow   int
	// peek is a commit the right panel shows that is not the one chosen
	// in the graph: one of the reflog, which the graph may not have.
	peek string
	// screen is what shows in place of the graph: "" for the graph.
	screen     string
	pullList   ui.ListState
	pullAt     int
	pullFind   finder
	reflogFind finder
	reflog     []git.ReflogEntry
	reflogErr  error
	reflogRead bool
	reflogList ui.ListState
	reflogAt   int
	detailErr  error
	files      ui.ListState
	fileRow    int

	unstaged, staged       ui.ListState
	unstagedRow, stagedRow int
	// The files in conflict, apart from the others not staged, and
	// whether the first of them is to be shown: a merge or the like has
	// just stopped at them, or was found stopped.
	clashes         ui.ListState
	clashRow        int
	toClash         bool
	message         string
	commitErr       string // what git, or a hook, said of a commit that failed
	busy            bool   // staging or committing
	working         string // what a slow operation is doing, for the toolbar
	workingOn       string // the branch it is pulling or pushing, "" for the one checked out
	amend, amendWas bool   // the next commit replaces the last; as of the frame before
	rewording       reword
	resetting       hardReset
	rebasing        *rebaseStep // of the rebase stopped at conflicts

	dialog     branchDialog
	treeDialog treeDialog
	compare    comparison
	deleting   deletion
	dropping   dropping
	unhousing  unhousing
	stashing   stashing
	pending    []func() // what the view chose, to do once it is built

	resolve *resolving // the file in conflict that replaces the graph
	// Those left half resolved, by their paths.
	resolved    map[string]*resolving
	resolveLoad int
	open        *openFile // the file whose diff replaces the graph
	diff        *editor.DiffState
	diffBinary  bool
	diffLFS     *lfsChange // the file is one Git LFS keeps: its sizes show
	lfs         lfsKept
	// The uncommitted change the diff shows, and its two texts: a part
	// of it can be staged, or unstaged.
	openEntry        *git.StatusEntry
	openStaged       bool
	diffOld, diffNew string
	openFind         string // the words to find in the diff once it is read
	openLoad         func() (before, after string, binary bool, err error)
	diffErr          error

	copied   string // the commit whose hash the detail's button copied last
	forcing  bool   // asking whether to push over what the remote has
	stopping bool   // what is under way with a remote was asked to stop
	// What was under way, and how far, for the note of it as it goes.
	wasWorking, wasProgress string
	forceTo                 string // the branch there the push refused was to, "" for the one followed
	forceLost               int    // the commits it has that this branch has not, as of the last fetch
	pushAsk                 pushAsk
	aborting                bool // asking whether to give up what is stopped halfway
	clashMost               int  // the most files that were in conflict in it, as far as seen
	diverged                bool // asking how to pull, with commits on both sides
	reworking               rework
	summing                 summing
	ids                     identities
	lines                   linePick           // of the diff shown
	widths                  map[string]float32 // of what is built by its width, as last laid out
	search                  search             // of the graph
	palette                 palette
	// Commands are those of the window around the repository, for the
	// palette, after the repository's own.
	Commands func() []Command
	// What replaces the graph, as a diff does: the commits of a file,
	// over the diff of one, or its lines and who wrote them.
	history    *history
	historyPct float32
	blame      *blame

	sidebarW float32
	sideShut bool // the user shut the sidebar
	// The button that shuts it is built, in what is being built now.
	sideButtoned bool
	terminal     termPane
	centerPct    float32
	// middle is how wide what is between the panels at the sides is in
	// this frame, known as they are built.
	middle float32
	// graphBuiltW is the width the rows of the graph were last built for.
	graphBuiltW float32
}

// An openFile is the file a diff shows, and where it is seen from.
type openFile struct {
	path, oldPath string
	at            fileAt
	// What the diff has on its left and on its right, said over them.
	before, after string
}

// New returns the window's state for a repository. Load reads it.
func New(repo *git.Repo) *App {
	ops, _ := oplog.Open(repo)
	a := &App{
		ops: ops, Themes: theme.Builtin(), logRow: -1,
		Go: func(f func()) { f() }, Post: func(f func()) { f() },
		repo: repo, rowOf: map[string]int{}, refsAt: map[string][]git.Ref{},
		chosen: -1, sideRow: -1, fileRow: -1, unstagedRow: -1, stagedRow: -1, clashRow: -1,
		sidebarW: defaultSidebarW, centerPct: defaultCenterPct, historyPct: defaultHistoryPct, terminal: termPane{pct: defaultTerminalPct},
	}
	a.recall()
	// How far a fetch, a pull or a push is shows beside what it is.
	repo.Told = func(line string) {
		a.Post(func() {
			if a.working != "" {
				a.progress = line
			}
		})
	}
	return a
}

// Load reads the refs and the uncommitted changes, then the commits,
// which show as they arrive. Then runs once they are all there. After
// loadOver, what shows stays until they are, and they take its place at
// once.
func (a *App) Load(then ...func()) {
	load := a.loading.Add(1)
	// What was being read is read no more, and the git that waited with
	// it is ended. Of this history so many are read for now.
	if a.reading != nil {
		a.reading.end()
	}
	rd := newReading(a.firstCommits())
	a.reading, a.more, a.seek = rd, false, ""
	a.lfs = lfsKept{} // the attributes may say otherwise since
	// Over what shows, the commits read take its place at once, when they
	// are all there: until then it shows, and what was read is held.
	over, post := a.over, a.Post
	a.over = false
	var held []func()
	empty := func() {
		a.commits, a.loaded = nil, false
		clear(a.rowOf)
	}
	if over {
		post = func(fn func()) { held = append(held, fn) }
	} else {
		empty()
	}
	kinds := a.kinds()
	only, without := keys(a.solo), keys(a.hidden)
	current, pinned := !a.all, a.pinned
	a.Go(func() {
		refs, err := a.repo.Refs()
		if current {
			// The history of one line alone: the one chosen in the
			// sidebar, else the branch checked out, which is read
			// whichever. With each, the branch it follows: what was
			// fetched of it and is not pulled yet is of its history to
			// come. Those shown alone show with them.
			for _, ref := range refs {
				if ref.Kind == git.Stash || ref.Name != pinned && !ref.Head {
					continue
				}
				if ref.Name == pinned {
					only = append(only, ref.Full())
				}
				if ref.Upstream != "" {
					only = append(only, "refs/remotes/"+ref.Upstream)
				}
			}
		}
		if len(only) > 0 {
			// Those of them the repository still has: git reads no log of
			// a ref that is gone.
			have := map[string]bool{}
			for _, ref := range refs {
				have[ref.Full()] = true
			}
			only = slices.DeleteFunc(only, func(name string) bool { return !have[name] })
		}
		if current && len(only) == 0 {
			only = []string{"HEAD"}
		}
		status, statusErr := a.repo.Status()
		head, doing := a.repo.Head(), a.repo.Progress()
		hosted, _ := forge.Parse(a.repo.RemoteURL(), kinds)
		remotes := a.repo.Remotes()
		trees, subs := a.repo.Worktrees(), a.repo.Submodules()
		by, own, global := a.readIdentity()
		// Of a branch that went its own way from the one it follows: what
		// pulling it would leave in conflict, known before it is pulled.
		clash := map[string][]string{}
		for _, ref := range refs {
			if ref.Kind == git.Branch && ref.Upstream != "" && ref.Ahead > 0 && ref.Behind > 0 {
				if files := a.repo.WouldConflict(ref.Name, ref.Upstream); len(files) > 0 {
					clash[ref.Name] = files
				}
			}
		}
		post(func() {
			if load != a.loading.Load() {
				return
			}
			a.remotes, a.trees, a.subs, a.clash = remotes, trees, subs, clash
			a.ids.now, a.ids.own, a.ids.global = by, own, global
			a.hostedAt(hosted)
			a.loadPulls()
			if a.Accounts != nil {
				// Whether the user is signed in, on the host of the
				// repository and on the others: known before the settings
				// show them.
				for _, host := range a.hosts() {
					a.account(host)
				}
			}
			if err := firstError(err, statusErr); err != nil {
				a.err = err
				a.failed(applog.Git, err, "")
				return
			}
			a.err = nil
			a.forget(refs)
			a.setRefs(refs)
			a.head, a.status, a.wip = head, status, len(status) > 0 || doing.Kind != ""
			a.setDoing(doing)
			a.layout()
			if a.toClash {
				a.toConflict()
			}
			if a.screen == screenReflog {
				a.loadReflog()
			}
		})
		// The graph is there once enough of its commits are, all of them
		// or as many as are wanted for now: what waited for it is done
		// then, once, and what was read over what showed takes its place.
		settled := false
		settle := func(more bool) {
			if settled {
				return
			}
			settled = true
			post(func() {
				if load != a.loading.Load() {
					return
				}
				a.loaded, a.more = true, more
				// The commits picked to be compared are in the order of
				// the graph, which is known now.
				if a.compareSort() {
					a.comparePicked()
				}
				for _, fn := range then {
					fn()
				}
			})
			if over {
				all := held
				a.Post(func() {
					if load != a.loading.Load() {
						return
					}
					empty()
					for _, fn := range all {
						fn()
					}
				})
				post = a.Post // those read after are added as they come
			}
		}
		sent := 0
		// What failed of the commits is its own: what failed of the refs is
		// read on the UI thread meanwhile, or after, held until now.
		logErr := a.repo.LogOf(only, without, func(cs []git.Commit) bool {
			post(func() {
				if load != a.loading.Load() {
					return
				}
				for _, c := range cs {
					a.rowOf[c.Hash] = len(a.commits)
					a.commits = append(a.commits, c)
					a.addToGraph(c)
				}
				// Laid across, the old are to the left: those that come
				// are before what shows, which stays where it is.
				if a.more && a.sideways && a.wide.placed {
					if _, alone := a.shown(); !alone {
						a.wide.scroll.X += float32(len(cs)) * acrossW()
						a.wide.was = a.wide.scroll.X
					}
				}
				a.sought()
			})
			sent += len(cs)
			if rd.enough(sent) {
				// Enough for now: git waits with this, until more are
				// wanted or the history is read anew.
				settle(true)
				return rd.wait(sent)
			}
			return load == a.loading.Load()
		})
		settle(false)
		post(func() {
			if load != a.loading.Load() {
				return
			}
			a.more, a.seek = false, ""
			if logErr != nil {
				a.err = logErr
				a.failed(applog.Git, logErr, "")
			}
			if a.compareSort() {
				a.comparePicked()
			}
		})
	})
}

func firstError(errs ...error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

// layout lays the graph out anew: the uncommitted changes, as a commit to
// come on HEAD, then the commits.
func (a *App) layout() {
	a.graph, a.namer = graph.Graph{}, graph.Namer{}
	a.tags, a.tagOf = nil, map[string]int32{}
	a.graph.Pin(a.pin())
	for _, ref := range a.refs {
		if ref.Kind == git.Branch || ref.Kind == git.Remote {
			a.namer.Tip(ref.Hash, ref.Name, ref.Kind == git.Remote)
		}
	}
	if a.wip {
		// On the branch of the commit they will be committed on.
		var parents []string
		key := graph.Unnamed(wipKey)
		if a.head != "" {
			parents = []string{a.head}
			if on := a.namer.Of(a.head); on != "" {
				key = on
			} else {
				key = graph.Unnamed(a.head)
			}
		}
		tag := a.tagFor(key)
		a.graph.Add(wipKey, parents, tag, []int32{tag})
	}
	for _, c := range a.commits {
		a.addToGraph(c)
	}
}

// pin returns the commit whose line the graph keeps in its first lane:
// the uncommitted changes, when they are on top of it.
func (a *App) pin() string {
	hash := a.head
	if a.all {
		hash = ""
		// The main branch, or a remote's when there is none here.
		for _, kind := range []git.RefKind{git.Remote, git.Branch} {
			for _, ref := range a.refs {
				name := ref.Name
				if kind == git.Remote {
					_, name, _ = strings.Cut(name, "/")
				}
				if ref.Kind == kind && theme.Trunk(name) {
					hash = ref.Hash
				}
			}
		}
	} else if a.pinned != "" {
		for _, ref := range a.refs {
			if ref.Name == a.pinned && ref.Kind != git.Stash {
				hash = ref.Hash
			}
		}
	}
	if a.wip && hash != "" && hash == a.head {
		return wipKey
	}
	return hash
}

// showLine keeps the line of a ref in the first lane of the graph, as
// the sidebar chooses it.
func (a *App) showLine(ref git.Ref) {
	if ref.Kind == git.Stash || a.pinned == ref.Name {
		return
	}
	a.pinned = ref.Name
	if !a.all {
		// Its history is what shows from now on: read, it takes the place
		// of the one that shows, the rows of both staying where they are
		// as those of one alone come and go around them, and it is gone to.
		a.over, a.glide = true, gliding
		a.Load(func() {
			a.glide = glideCame
			a.reveal(ref.Hash)
		})
	}
}

const (
	gliding = iota + 1
	glideCame
	glideEnding
)

// keys are the names of a set, in order.
func keys(set map[string]bool) []string {
	names := make([]string, 0, len(set))
	for name := range set {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// inGraph reports whether the graph shows the ref: one of those it shows
// alone, when there are any, or the branch checked out; else any not
// hidden.
func (a *App) inGraph(ref git.Ref) bool {
	if len(a.solo) > 0 {
		return a.solo[ref.Full()] || ref.Head
	}
	return !a.hidden[ref.Full()]
}

// hide leaves the line of a ref out of the graph, or shows it again.
func (a *App) hide(ref git.Ref, hidden bool) {
	if a.hidden == nil {
		a.hidden = map[string]bool{}
	}
	if hidden {
		a.hidden[ref.Full()] = true
	} else {
		delete(a.hidden, ref.Full())
	}
	a.keep()
	a.Load()
}

// alone shows the line of a ref without those of the others, with any
// shown so before it, or lets the others show again.
func (a *App) alone(ref git.Ref, solo bool) {
	if a.solo == nil {
		a.solo = map[string]bool{}
	}
	if solo {
		a.solo[ref.Full()] = true
	} else {
		delete(a.solo, ref.Full())
	}
	a.keep()
	a.Load()
}

// showEvery shows the lines of every ref again.
func (a *App) showEvery() {
	clear(a.hidden)
	clear(a.solo)
	a.keep()
	a.Load()
}

// setAll shows the graph of every branch, the main one in its first
// lane, or of the line chosen in the sidebar alone.
func (a *App) setAll(all bool) {
	if a.all != all {
		a.all = all
		a.keep()
		a.Load()
	}
}

// addToGraph lays a commit out below those of the graph, on its branch.
func (a *App) addToGraph(c git.Commit) {
	key, paths := a.namer.Next(c.Hash, c.Parents, c.Subject)
	tags := make([]int32, len(paths))
	for i, p := range paths {
		tags[i] = a.tagFor(p)
	}
	a.graph.Add(c.Hash, c.Parents, a.tagFor(key), tags)
}

// tagFor returns the number the graph knows a branch by.
func (a *App) tagFor(key string) int32 {
	if tag, ok := a.tagOf[key]; ok {
		return tag
	}
	if a.tagOf == nil {
		a.tagOf = map[string]int32{}
	}
	tag := int32(len(a.tags))
	a.tags, a.tagOf[key] = append(a.tags, key), tag
	return tag
}

// color returns the color of a tag of the graph: that of its branch.
func (a *App) color(tag int32) ui.Color {
	if tag < 0 || int(tag) >= len(a.tags) {
		return a.branchColor("")
	}
	return a.branchColor(a.tags[tag])
}

// branchColor returns the color of a branch: one no other branch has,
// the next of the theme the first time the branch is asked for, and made
// then if the theme has not that many. The main branch has the first.
func (a *App) branchColor(key string) ui.Color {
	if a.theme == nil {
		return ui.Hex("#4c9aff")
	}
	if a.place == nil {
		a.place = map[string]int{"": 0}
	}
	at, ok := a.place[key]
	if !ok {
		if theme.Trunk(key) {
			at = 0
		} else {
			// The first is the main branch's, whether there is one or not.
			at = 1
			for _, used := range a.place {
				at = max(at, used+1)
			}
		}
		a.place[key] = at
	}
	if at >= len(a.lanes) {
		a.lanes = a.theme.Lanes(at + 8) // some ahead, not to make them one by one
	}
	return a.lanes[at]
}

// refColor returns the color of a branch, a remote's being that of the
// branch of its name.
func (a *App) refColor(ref git.Ref) ui.Color {
	name := ref.Name
	if ref.Kind == git.Remote {
		if _, rest, ok := strings.Cut(name, "/"); ok {
			name = rest
		}
	}
	return a.branchColor(name)
}

// offset is how many rows come before the commits'.
func (a *App) offset() int {
	if a.wip {
		return 1
	}
	return 0
}

// commitAt returns the commit of a row, nil for the uncommitted changes'.
func (a *App) commitAt(row int) *git.Commit {
	if i := row - a.offset(); i >= 0 && i < len(a.commits) {
		return &a.commits[i]
	}
	return nil
}

// onWIP reports whether the row of uncommitted changes is selected.
func (a *App) onWIP() bool { return a.wip && a.chosen == 0 }

func (a *App) setRefs(refs []git.Ref) {
	a.refs = refs
	clear(a.refsAt)
	for i := range refs {
		ref := &refs[i]
		if ref.Kind != git.Stash && a.inGraph(*ref) {
			a.refsAt[ref.Hash] = append(a.refsAt[ref.Hash], *ref)
		}
	}
	a.layoutSide()
}

// remoteOf is the remote a branch of a remote is of, by its name: the
// longest of the remotes' that begins it, else what comes before its
// first slash.
func (a *App) remoteOf(name string) string {
	of := ""
	for _, r := range a.remotes {
		if strings.HasPrefix(name, r.Name+"/") && len(r.Name) > len(of) {
			of = r.Name
		}
	}
	if of == "" {
		of, _, _ = strings.Cut(name, "/")
	}
	return of
}

// hostOf is what the host of a remote is called, "" for one not known.
func (a *App) hostOf(remote string) string {
	for _, r := range a.remotes {
		if r.Name == remote {
			hosted, _ := forge.Parse(r.URL, a.kinds())
			return hostName(hosted.Kind, r.URL)
		}
	}
	return ""
}

// Refresh reads the uncommitted changes again, as when the window comes
// to the front after files changed outside it.
func (a *App) Refresh() {
	if a.refreshing || a.busy {
		// What changed meanwhile is read at the next tick.
		a.stale = true
		return
	}
	a.refreshing, a.stale = true, false
	a.Go(func() {
		status, err := a.repo.Status()
		head, doing := a.repo.Head(), a.repo.Progress()
		refs, refsErr := a.repo.Refs()
		a.Post(func() {
			a.refreshing = false
			if err != nil || a.busy {
				return
			}
			if head != a.head || (refsErr == nil && a.loaded && !slices.Equal(refs, a.refs)) {
				// Commits were made, or branches moved, outside the app.
				a.reload(a.chosenHash())
				return
			}
			a.setDoing(doing)
			a.setStatus(status)
			a.followFile()
		})
	})
}

// followFile shows again the diff of an uncommitted change whose file
// was written since, as in an editor: with what it holds now, or closed
// when the change is no more.
func (a *App) followFile() {
	e, load, file := a.openEntry, a.openLoad, a.open
	if e == nil || load == nil || a.diff == nil {
		return
	}
	still := false
	for _, now := range a.status {
		if now.Path == e.Path && ((a.openStaged && now.Staged != 0) || (!a.openStaged && now.Unstaged != 0)) {
			still = true
		}
	}
	if !still {
		a.closeDiff()
		return
	}
	a.Go(func() {
		before, after, _, err := load()
		a.Post(func() {
			if err != nil || a.open != file || (before == a.diffOld && after == a.diffNew) {
				return
			}
			a.reopen(e.Path, a.openStaged)
		})
	})
}

// setStatus shows the uncommitted changes, whose row comes and goes with
// them, the selection staying on the commit it was on.
func (a *App) setStatus(status []git.StatusEntry) {
	a.status = status
	if wip := len(status) > 0 || a.doing.Kind != ""; wip != a.wip {
		// The rows are counted with the row of the changes as it is now: the
		// commit chosen is the one marked.
		a.wip = wip
		switch {
		case wip && a.chosen >= 0:
			a.choose(a.chosen + 1)
		case !wip && a.chosen == 0:
			a.choose(-1)
			a.closeDiff()
		case !wip:
			a.choose(a.chosen - 1)
		}
		a.layout()
		a.showDetail()
	}
}

// choose selects a row, -1 for none, telling the list that the app chose
// it: the list otherwise keeps the choice on the item it chose last.
func (a *App) choose(row int) {
	a.chosen = row
	a.list.Choose(a.listRow(row))
	// Alone: the rows chosen are what the list marks, and those chosen
	// before are not with the one gone to.
	a.picks.Clear()
	if cm := a.commitAt(row); cm != nil {
		a.picks.Add(cm.Hash)
		a.first = cm.Hash
	} else if row == 0 && a.wip {
		a.picks.Add(wipKey)
	}
}

// reveal selects a commit and scrolls the graph to it, if it is loaded.
func (a *App) reveal(hash string) {
	i, ok := a.rowOf[hash]
	if !ok {
		// Not read yet, it is read for, and gone to when it comes.
		if a.more && hash != "" {
			a.seek = hash
			a.wantAll()
		}
		return
	}
	a.closeDiff()
	a.peek = ""
	a.choose(i + a.offset())
	a.scrollTo(a.chosen, ui.Center)
	a.showDetail()
}

// showDetail reads the selected commit for the right panel, or the one
// looked at from outside the graph.
func (a *App) showDetail() {
	hash := a.peek
	if hash == "" {
		c := a.commitAt(a.chosen)
		if c == nil {
			a.detail, a.detailFor, a.detailErr = nil, "", nil
			return
		}
		hash = c.Hash
	}
	if hash == a.detailFor {
		return
	}
	a.detail, a.detailFor, a.detailErr = nil, hash, nil
	a.files, a.fileRow = ui.ListState{}, -1
	a.Go(func() {
		d, err := a.repo.Detail(hash)
		a.Post(func() {
			if a.detailFor == hash {
				a.detail, a.detailErr = d, err
				a.failed(applog.Git, err, "")
			}
		})
	})
}

// openCommitFile shows the diff of a file of the selected commit.
func (a *App) openCommitFile(fc git.FileChange) {
	a.openFileOf(a.detail.Hash, a.detail.Parents, fc)
}

// openFileOf shows a file as a commit changed it: beside what it was in
// the first of the commit's parents.
func (a *App) openFileOf(hash string, parents []string, fc git.FileChange) {
	d := struct {
		Hash    string
		Parents []string
	}{hash, parents}
	a.openEntry, a.history, a.blame = nil, nil, nil
	words := a.insideIn(d.Hash, fc.Path)
	defer func() { a.openFind = words }() // openDiff forgets those of the file before
	a.openDiff(openFile{fc.Path, fc.OldPath, commitFile(d.Hash, fc), locales.DiffBeforeCommit(), locales.DiffAtCommit(d.Hash[:7])}, func() (before, after string, binary bool, err error) {
		var binBefore, binAfter bool
		if fc.Status != 'A' && len(d.Parents) > 0 {
			path := fc.Path
			if fc.OldPath != "" {
				path = fc.OldPath
			}
			before, binBefore, err = a.repo.File(d.Parents[0], path)
		}
		if err == nil && fc.Status != 'D' {
			after, binAfter, err = a.repo.File(d.Hash, fc.Path)
		}
		return before, after, binBefore || binAfter, err
	})
}

// openChange shows the diff of an uncommitted change: what is staged
// against HEAD, or the work tree against what is staged.
func (a *App) openChange(e git.StatusEntry, staged bool) {
	if e.Unstaged == 'U' && !staged {
		a.openConflict(e)
		return
	}
	a.openChangeDiff(e, staged)
}

// leaveResolving keeps what is resolved of a file and not saved for
// when the file is opened again: it is left for much that is not of the
// user's doing, as the repository read again, and for a look at another
// file.
func (a *App) leaveResolving() {
	if r := a.resolve; r != nil && r.picked() > 0 {
		if a.resolved == nil {
			a.resolved = map[string]*resolving{}
		}
		a.resolved[r.path] = r
	}
}

func (a *App) openChangeDiff(e git.StatusEntry, staged bool) {
	a.leaveResolving()
	a.resolve, a.history, a.blame = nil, nil, nil
	a.openEntry, a.openStaged = &e, staged
	head := a.head
	// The work tree against what is staged, which is the last commit's
	// when nothing of the file is.
	before, after := locales.DiffLastCommit(), locales.DiffWorkFile()
	switch {
	case staged:
		after = locales.DiffStaged()
	case e.Staged != 0:
		before = locales.DiffStaged()
	}
	a.openDiff(openFile{e.Path, e.OldPath, changedFile(e), before, after}, func() (before, after string, binary bool, err error) {
		var binBefore, binAfter bool
		if staged {
			if e.Staged != 'A' && head != "" {
				path := e.Path
				if e.OldPath != "" {
					path = e.OldPath
				}
				before, binBefore, err = a.repo.File(head, path)
			}
			if err == nil && e.Staged != 'D' {
				after, binAfter, err = a.repo.IndexFile(e.Path)
			}
		} else {
			switch e.Unstaged {
			case '?':
			case 'U':
				// In conflict: our side, against the file with both.
				before, binBefore, _ = a.repo.File(":2", e.Path)
			default:
				before, binBefore, err = a.repo.IndexFile(e.Path)
			}
			if err == nil && e.Unstaged != 'D' {
				after, binAfter, err = a.repo.WorkFile(e.Path)
			}
		}
		return before, after, binBefore || binAfter, err
	})
}

// openDiff shows a diff in place of the graph, of the texts load reads.
func (a *App) openDiff(of openFile, load func() (before, after string, binary bool, err error)) {
	file := &of
	a.openLoad = load
	a.lines = linePick{}
	a.open, a.diff, a.diffBinary, a.diffErr, a.diffLFS = file, nil, false, nil, nil
	a.openPull, a.openFind = 0, ""
	a.Go(func() {
		before, after, binary, err := load()
		a.Post(func() {
			if a.open != file {
				return // another file was opened meanwhile, or this one closed
			}
			lfs := a.lfsOf(file, before, after, binary)
			switch {
			case err != nil:
				a.diffErr = err
				a.failed(applog.Git, err, "")
			case lfs != nil:
				a.diffLFS = lfs
			case binary:
				a.diffBinary = true
			default:
				lang := editor.LanguageFor(of.path)
				buffer := func(text string) *editor.Buffer {
					b := editor.NewBuffer(text)
					b.SetLanguage(lang)
					return b
				}
				a.diff = &editor.DiffState{Old: buffer(before), New: buffer(after)}
				a.styleDiff()
				a.diffOld, a.diffNew = before, after
				// The words a search found the file by are found in it
				// once it shows: on the side the diff finds in, the new
				// one, when it has them.
				if !strings.Contains(after, a.openFind) {
					a.openFind = ""
				}
				if a.partly() {
					a.diff.HunkActions, a.diff.RenderHunkActions = true, a.hunkActions
				}
			}
		})
	})
}

func (a *App) closeDiff() {
	a.leaveResolving()
	a.open, a.diff, a.diffBinary, a.diffErr, a.diffLFS = nil, nil, false, nil, nil
	a.openEntry = nil
	a.openPull = 0 // no file shows, of a request or not
	a.resolve, a.history, a.blame = nil, nil, nil
	a.resolveLoad++
	a.fileRow, a.unstagedRow, a.stagedRow, a.clashRow = -1, -1, -1, -1
}

// toConflict shows the first file still in conflict of what is stopped
// halfway, in place of the graph, with the files beside it: what there is
// to do next, without it being looked for.
func (a *App) toConflict() {
	a.toClash = false
	if a.doing.Kind == "" {
		return
	}
	for _, e := range a.status {
		if e.Unstaged != 'U' {
			continue
		}
		a.screen = ""
		if a.chosen != 0 {
			a.choose(0)
			a.showDetail()
		}
		a.openConflict(e)
		a.clashRow = 0
		a.clashes.Choose(0)
		return
	}
	// None left: what is told of it shows, with what is to commit beside.
	if a.screen == "" && a.chosen != 0 {
		a.choose(0)
		a.showDetail()
	}
}

// change runs a git command that changes the index, then shows the
// uncommitted changes as it left them.
func (a *App) change(do func() error) {
	if a.busy {
		return
	}
	a.busy = true
	a.closeDiff()
	a.Go(func() {
		err := do()
		status, statusErr := a.repo.Status()
		doing := a.repo.Progress()
		a.Post(func() {
			a.busy = false
			a.commitErr = ""
			if err = firstError(err, statusErr); err != nil {
				a.commitErr = a.saying(applog.Git, err)
				return
			}
			a.setDoing(doing)
			a.setStatus(status)
			// One resolved, the next shows.
			a.toConflict()
		})
	})
}

// canCommit reports whether something is staged and the message says
// something.
func (a *App) canCommit() bool { return a.cannotCommit() == "" }

// cannotCommit is why there is nothing to commit yet, said to the user,
// and nothing while there is.
func (a *App) cannotCommit() string {
	switch {
	case a.busy, a.aiWriting:
		return locales.OffBusy()
	case a.conflicts() > 0:
		return locales.OffConflicts()
	case a.doing.Kind == "rebase":
		return ""
	case strings.TrimSpace(a.message) == "":
		return locales.OffNoMessage()
	}
	for _, e := range a.status {
		if e.Staged != 0 {
			return ""
		}
	}
	// What is under way is concluded by a commit, even one of nothing;
	// amending may change the message alone.
	if a.doing.Kind != "" || (a.amend && a.head != "") {
		return ""
	}
	return locales.OffNothingStaged()
}

// held is why nothing new is started: something runs, or a merge, a
// rebase or the like waits to be concluded or given up.
func (a *App) held() string {
	if a.busy {
		return locales.OffBusy()
	}
	return why(a.doing.Kind != "", locales.OffUnderWay(a.doing.Kind))
}

// settled reports whether nothing is stopped halfway, so that what
// changes what is checked out may begin. In the middle of a merge, a
// rebase or the like it may not, and the toolbar says what to do first:
// conclude it with a commit, or give it up.
func (a *App) settled() bool {
	if a.doing.Kind == "" {
		return true
	}
	a.notice = locales.OffUnderWay(a.doing.Kind)
	return false
}

// conflicts counts the files still in conflict.
func (a *App) conflicts() int {
	n := 0
	for _, e := range a.status {
		if e.Unstaged == 'U' {
			n++
		}
	}
	return n
}

// setDoing notes what is stopped halfway, and offers git's message for
// the commit that concludes it, once, if none is being written.
func (a *App) setDoing(doing git.Progress) {
	if doing.Kind != "" && a.doing.Kind == "" && strings.TrimSpace(a.message) == "" {
		a.message = doing.Message
	}
	a.toClash = a.toClash || (doing.Kind != "" && a.doing.Kind == "")
	a.doing = doing
	// A rebase that ended elsewhere, as in a terminal, is not the one a
	// later rebase is: its step would take that one back to where this
	// one began.
	if doing.Kind != "rebase" && !a.busy {
		a.rebasing = nil
	}
}

// askAbort gives up what is stopped halfway: asking first when conflicts
// were resolved, which giving up throws away.
func (a *App) askAbort() {
	if n := a.conflicts(); n == 0 || n < a.clashMost {
		a.aborting = true
		return
	}
	a.abort()
}

// abortView asks it.
func (a *App) abortView(c *ui.Context) {
	_, abort := a.doingWords()
	if ui.AlertDialog(c, &a.aborting, abort, locales.AbortAskBody(), locales.DialogCancel(), locales.AbortAskConfirm()) == 1 {
		a.later(a.abort)
	}
}

// doingWords are what says that something is stopped halfway, and what
// gives it up, in the words of its kind.
func (a *App) doingWords() (title, abort string) {
	switch a.doing.Kind {
	case "cherry-pick":
		return locales.ProgressCherryPick(), locales.AbortCherryPick()
	case "revert":
		return locales.ProgressRevert(), locales.AbortRevert()
	case "rebase":
		return locales.ProgressRebase(), locales.AbortRebase()
	}
	return locales.ProgressMerge(), locales.AbortMerge()
}

// doingButton is in the toolbar only while a merge, a rebase or the like
// is stopped halfway, whatever shows under it: it counts the files still
// in conflict, in the color of what is wrong, and is in that of what is well,
// counting nothing, once none is, when a commit concludes it. Pressed, it shows the
// first of them to resolve, or where the commit is made.
func (a *App) doingButton(c *ui.Context) {
	if a.doing.Kind == "" {
		return
	}
	t := c.Theme()
	rebase := a.doing.Kind == "rebase"
	// Resolved, its icon is a check.
	sign := iconDone
	count, tip := counted{color: t.Success}, locales.ProgressResolved()
	if rebase {
		tip = locales.ProgressRebaseResolved()
	}
	if n := a.conflicts(); n > 0 {
		count, tip = counted{n: n, color: t.Danger}, locales.ProgressConflicts(n)
		sign = iconResolve
		if rebase {
			tip = locales.ProgressRebaseConflicts(n)
		}
	}
	// Its outline, its icon and its word are in the color of its mark: it
	// is there because something is to be done, and says so whole.
	if tool(c, sign, locales.ResolveButton(), tip, true, a.screen == "" && a.onWIP(), count.color, count) {
		a.later(a.toResolve)
	}
}

// toResolve goes to what is stopped halfway, from wherever: the first
// file in conflict, or the changes to commit when none is left.
func (a *App) toResolve() {
	a.closeDiff()
	if a.screen != "" {
		a.show(a.screen) // back to the graph
	}
	a.choose(0)
	a.showDetail()
	a.toConflict()
}

// abort gives up what is stopped halfway.
func (a *App) abort() {
	a.message, a.commitErr, a.rebasing = "", "", nil
	a.resolve, a.resolved = nil, nil
	a.operate("", "", "", a.repo.Abort)
}

// commit commits what is staged, then shows the new commit: selected,
// unless changes are left, whose row stays selected.
func (a *App) commit() {
	if !a.canCommit() {
		return
	}
	a.busy = true
	message := a.message
	subject, _, _ := strings.Cut(strings.TrimSpace(message), "\n")
	// The commit that concludes a merge is undone as the merge is: back
	// to before it, the work tree too, not with its result left staged.
	kind, do := "commit", func() error { return a.repo.Commit(message) }
	switch {
	case a.doing.Kind != "":
		kind = "conclude"
	case a.amend && a.head != "":
		kind, do = "amend", func() error { return a.repo.Amend(message, false) }
	}
	a.Go(func() {
		err := a.record(kind, subject, do)
		a.Post(func() {
			a.busy = false
			if err != nil {
				a.commitErr = a.saying(applog.Git, err)
				return
			}
			// Written since, it is of the next commit.
			if a.message == message {
				a.message = ""
			}
			a.commitErr, a.amend = "", false
			a.reload("")
		})
	})
}

// record runs an operation and keeps where it took the refs from and to,
// so that it can be undone; an operation without a kind is not kept. It
// runs off the UI thread.
func (a *App) record(kind, label string, do func() error) error {
	if a.ops == nil || kind == "" {
		return do()
	}
	before, snapErr := oplog.Take(a.repo)
	failed := do()
	// What failed, or was given up, is no step. Nor is a fetch: there is
	// nothing of it to undo, and the tags it brought refuse no step, none
	// being a step's own. But where a remote is set to write the branches
	// themselves, as a mirror is, it moves them as a pull does: that is a
	// step, of those branches.
	if failed != nil && kind != "fetch" {
		return failed
	}
	after, err := oplog.Take(a.repo)
	if err != nil || snapErr != nil {
		return failed
	}
	switch {
	case kind == "fetch":
		own := written(a.repo.FetchedBranches(), before, after)
		if len(own) == 0 {
			return failed
		}
		before = oplog.Only(before, after, own...)
	case kind == "pull":
		// Of the branch it pulled alone: what was done elsewhere while
		// it waited on the remote is not its to undo.
		before = oplog.Only(before, after, "refs/heads/"+label)
	default:
		if own, ok := owned(kind, label, before, after); ok {
			before = oplog.Only(before, after, own...)
		}
	}
	a.ops.Record(kind, label, before, after)
	return failed
}

// owned returns the refs an operation moves, by its kind: the branch
// checked out, before and after, and the branch or tag it names. A step
// is of those and of nothing else, so that what was done elsewhere while
// it ran is not undone with it. A kind not known here is a step of all
// that moved, as a fetch that brings branches is.
func owned(kind, label string, before, after oplog.Snapshot) ([]string, bool) {
	heads := []string{before.Head, after.Head}
	switch kind {
	case "commit", "amend", "conclude", "reset soft", "reset mixed", "merge", "cherry-pick", "revert", "checkout":
		return heads, true
	case "create branch", "delete branch":
		return append(heads, "refs/heads/"+label), true
	case "rename branch":
		from, to, _ := strings.Cut(label, " → ")
		return append(heads, "refs/heads/"+from, "refs/heads/"+to), true
	case "create tag", "delete tag":
		return []string{"refs/tags/" + label}, true
	}
	return nil, false
}

// written returns the branches, of before and after, that a fetch set
// to write those patterns writes: refs/heads/* is every branch,
// refs/heads/pr/* those under pr.
func written(patterns []string, before, after oplog.Snapshot) []string {
	var own []string
	for _, snap := range []oplog.Snapshot{before, after} {
		for name := range snap.Refs {
			if !strings.HasPrefix(name, "refs/heads/") || slices.Contains(own, name) {
				continue
			}
			for _, pattern := range patterns {
				head, tail, starred := strings.Cut(pattern, "*")
				if (starred && len(name) >= len(head)+len(tail) && strings.HasPrefix(name, head) && strings.HasSuffix(name, tail)) || (!starred && name == pattern) {
					own = append(own, name)
					break
				}
			}
		}
	}
	return own
}

// reload reads the repository again after an operation, then selects the
// commit to keep, if it is still there, or what the operation left: the
// uncommitted changes if there are any, else HEAD.
func (a *App) reload(keep string) {
	// A file being resolved shows again once all is read, if it still
	// is in conflict.
	resolving := ""
	if r := a.resolve; r != nil && r.picked() > 0 {
		resolving = r.path
	}
	a.closeDiff()
	a.detailFor, a.notice = "", ""
	a.Load(func() {
		defer func() {
			for _, e := range a.status {
				if resolving != "" && e.Path == resolving && e.Unstaged == 'U' && a.open == nil && a.resolve == nil && a.screen == "" {
					a.choose(0)
					a.showDetail()
					a.openConflict(e)
				}
			}
		}()
		if _, ok := a.rowOf[keep]; ok {
			a.reveal(keep)
		} else if a.more && keep != "" {
			// Further than was read: HEAD until it is.
			a.reveal(a.head)
			a.reveal(keep)
		} else if a.wip {
			a.choose(0)
			a.showDetail()
		} else {
			a.reveal(a.head)
		}
	})
}

// Undo takes back the last operation, and Redo does again the one last
// undone.
func (a *App) Undo() { a.step((*oplog.Log).Undo) }
func (a *App) Redo() { a.step((*oplog.Log).Redo) }

func (a *App) step(move func(*oplog.Log) error) {
	if a.ops == nil || a.busy || a.doing.Kind != "" {
		return
	}
	a.busy = true
	a.Go(func() {
		err := move(a.ops)
		a.Post(func() {
			a.busy = false
			a.reload("")
			switch {
			case errors.Is(err, oplog.ErrChangedOutside):
				a.notice = locales.UndoChangedOutside()
			case errors.Is(err, oplog.ErrGone):
				a.notice = locales.UndoGone()
			case errors.Is(err, oplog.ErrLocalChanges):
				a.notice = locales.UndoLocalChanges()
			case errors.Is(err, oplog.ErrStashed):
				a.notice = locales.UndoStashed()
			case err != nil:
				a.notice = a.saying(applog.Git, err)
			}
		})
	})
}

// describe names a step for the buttons that undo and redo it.
func describe(s *oplog.Step) string { return describeIn(locales.In(i18n.Locale()), s) }

// describeIn names a step in a language.
func describeIn(m locales.Messages, s *oplog.Step) string {
	switch s.Kind {
	case "commit", "conclude":
		return m.OpCommit(s.Label)
	case "amend":
		return m.OpAmend(s.Label)
	case "rebase":
		return m.OpRebase(s.Label)
	case "reset soft", "reset mixed", "reset hard":
		return m.OpReset(s.Label)
	case "checkout":
		return m.OpCheckout(s.Label)
	case "create branch":
		return m.OpCreateBranch(s.Label)
	case "delete branch":
		return m.OpDeleteBranch(s.Label)
	case "rename branch":
		return m.OpRenameBranch(s.Label)
	case "create tag":
		return m.OpCreateTag(s.Label)
	case "delete tag":
		return m.OpDeleteTag(s.Label)
	case "pull":
		return m.OpPull(s.Label)
	case "merge":
		return m.OpMerge(s.Label)
	case "cherry-pick":
		return m.OpCherryPick(s.Label)
	case "revert":
		return m.OpRevert(s.Label)
	case "discard":
		if s.Label == "" {
			return m.OpDiscardAll()
		}
		return m.OpDiscard(s.Label)
	case "fetch":
		return m.OpFetch()
	}
	return s.Kind
}

// toolbar is the row over the panels.
func (a *App) toolbar(c *ui.Context) {
	t := c.Theme()
	var last, next *oplog.Step
	if a.ops != nil {
		last, next = a.ops.Last(), a.ops.Next()
	}
	// Not from the terminal: what is typed there is the shell's. Nor from
	// where the user writes, which takes back its own typing: whether one
	// had the keys is what the frame before found.
	writing := a.writing
	a.writing = false
	if !a.terminal.focused && !writing {
		if c.Shortcut(ui.Cmd, ui.KeyZ) {
			a.Undo()
		}
		if c.Shortcut(ui.Cmd|ui.Shift, ui.KeyZ) {
			a.Redo()
		}
	}
	if c.Shortcut(ui.Ctrl, ui.KeyBackquote) {
		a.later(a.toggleTerminal)
	}
	if c.Shortcut(ui.Ctrl|ui.Shift, ui.KeyBackquote) {
		a.later(a.maximizeTerminal)
	}
	bar := ui.Row(c).Padding(6, 12).Gap(8).AlignItems(ui.Center).FillWidth()
	// Its buttons with their words, and what the bar says between them.
	if w := a.widthOf(c, bar, "toolbar"); w > 0 {
		compactTools = w < fs(920)
	}
	a.underWay(c, bar)
	bar.Children(func() {
		undo, redo := locales.UndoNothing(), locales.RedoNothing()
		if last != nil {
			undo = locales.UndoTooltip(describe(last))
		}
		if next != nil {
			redo = locales.RedoTooltip(describe(next))
		}
		// Not in the middle of a merge: it is concluded or given up first.
		if toolButton(c, iconUndo, locales.UndoButton(), undo, either(why(last == nil, undo), a.held())) {
			a.Undo()
		}
		if toolButton(c, iconRedo, locales.RedoButton(), redo, either(why(next == nil, redo), a.held())) {
			a.Redo()
		}
		ui.Divider(c).Vertical()
		// The last fetch failed: it is in the color of what is wrong, and
		// says why, until one succeeds.
		fetchTip, fetchTint := locales.FetchTooltip(), ui.Color{}
		if a.fetchFailed {
			fetchTip, fetchTint = locales.FetchRetry(a.fetchErr), c.Theme().Danger
		}
		if countButton(c, iconFetch, locales.FetchButton(), fetchTip, why(a.busy, locales.OffBusy()), fetchTint, counted{}, a.moving(locales.Fetching(), moveTurn)) {
			a.fetch()
		}
		// Pulled, the branch checked out would not go through by itself:
		// the button says so before it is pressed, in the color of what
		// goes wrong, and under the pointer in which files.
		pulls, warns := locales.PullTooltip(), ui.Color{}
		if files := a.clash[a.current()]; len(files) > 0 {
			pulls, warns = locales.ClashWarning(clashFiles(files)), c.Theme().Danger
		}
		// How many commits there are to pull, and to push, in all the
		// branches together, at the corner of their icons, in the colors
		// they have beside each branch in the sidebar: pulled or pushed,
		// the branch checked out leaves what the others have, and the
		// sidebar tells which.
		behind, ahead := a.apart()
		// Not in the middle of a merge or the like: a pull would be
		// another, over the one that waits for its commit.
		if countButton(c, iconPull, locales.PullButton(), pulls, a.held(), warns,
			counted{n: behind, color: a.pullColor(t)}, a.moving(locales.Pulling(), moveDown)) {
			a.pull()
		}
		if countButton(c, iconPush, locales.PushButton(), locales.PushTooltip(), why(a.busy, locales.OffBusy()), ui.Color{},
			counted{n: ahead, color: a.pushColor(t)}, a.moving(locales.Pushing(), moveUp)) {
			a.push()
		}
		ui.Divider(c).Vertical()
		if toolButton(c, iconStash, locales.StashButton(), locales.StashTooltip(), either(why(!a.wip, locales.OffNoChanges()), a.held())) {
			a.askStash()
		}
		last := a.lastStash()
		if toolButton(c, iconPop, locales.PopButton(), locales.PopTooltip(), either(why(last == "", locales.OffNoStash()), a.held())) {
			a.popStash(last)
		}
		ui.Divider(c).Vertical()
		// What shows in place of the graph, and the graph again.
		// How many requests are open, and how many commits are picked to
		// be compared, are told at the corner of their icons: the buttons
		// are as wide whatever the count, and while it is read.
		if screenButton(c, iconPull2, a.pullsButton(), locales.PullsTooltip(a.pullsName()), a.screen == screenPulls,
			counted{word: a.pullsName(), n: len(a.pulls), reading: a.pullsAsking, color: a.markColor("pink")}) {
			a.later(func() { a.show(screenPulls) })
		}
		if screenButton(c, iconReflog, locales.ReflogButton(), locales.ReflogTooltip(), a.screen == screenReflog, counted{}) {
			a.later(func() { a.show(screenReflog) })
		}
		if screenButton(c, iconCompare, a.compareButton(), locales.CompareTooltip(), a.screen == screenCompare,
			counted{word: locales.CompareButton(), n: len(a.compare.picked), color: a.markColor("lavender")}) {
			a.later(func() { a.show(screenCompare) })
		}
		a.doingButton(c)
		if a.notice != "" {
			// What went wrong, in the room there is: two lines of it, the
			// rest cut short. Pressed, all of it shows, to be read and
			// copied.
			said := ui.Text(c, a.notice).TextColor(t.Danger).Grow(1).Shrink(1).MaxLines(2).
				Tooltip(locales.NoticeWhole()).Cursor(ui.CursorPointer)
			if said.Hovered() {
				said.Underline()
			}
			if said.Clicked() {
				a.noticeWhole = true
			}
		} else if a.aiSwitched != "" && a.working == "" {
			// Another model answered than the first asked: who, and the
			// way to why the first did not.
			ui.Row(c).Gap(8).AlignItems(ui.Center).Grow(1).Shrink(1).Basis(0).Children(func() {
				ui.Icon(c, iconAI).FontSize(fs(13)).TextColor(a.aiColor()).Shrink(0)
				ui.Text(c, a.aiSwitched).TextColor(t.TextMuted).Shrink(1).SingleLine()
				why := ui.Text(c, locales.AiSwitchedWhy()).TextColor(a.look.ui.Accent).Shrink(0).
					Role(ui.RoleLink).Label(locales.AiSwitchedWhy()).Cursor(ui.CursorPointer)
				if why.Hovered() {
					why.Underline()
				}
				if why.Clicked() {
					a.later(a.aiOpenLog)
				}
			})
		} else {
			ui.Spacer(c)
		}
		if toolButton(c, iconSettings, locales.RepoSettingsButton(), locales.RepoSettingsTooltip(), "") {
			a.later(func() { a.repoSettingsUI = true })
		}
		if toolButton(c, iconCommands, locales.PaletteButton(), locales.PaletteTooltip(), "") {
			a.openPalette()
		}
		if toolButton(c, iconTerminal, locales.TerminalButton(), locales.TerminalTooltip(), "") {
			a.later(a.toggleTerminal)
		}
	})
	ui.Divider(c)
}

// Where the dividers between the panes are until they are dragged, and
// after a double click on them: the width of the sidebar, and what the
// graph, a file's commits and the panels above the terminal have of the
// room they share, in hundredths.
const (
	defaultSidebarW    = 220
	defaultCenterPct   = 70
	defaultHistoryPct  = 38
	defaultTerminalPct = 62
)

// moving is how the icon of a button moves: as move says while what is
// under way is what the button started, and not at all otherwise.
func (a *App) moving(working, move string) string {
	if a.working == working {
		return move
	}
	return ""
}

// movingOf is how the count of commits to pull, or to push, moves beside
// a branch: as the arrow of the button does while that branch is pulled,
// or pushed, and not at all otherwise.
func (a *App) movingOf(ref git.Ref, working string, e ui.Element, far float32) {
	if a.working != working || (a.workingOn == "" && !ref.Head) || (a.workingOn != "" && a.workingOn != ref.Name) {
		return
	}
	at := e.Loop("go", 900*time.Millisecond, ui.Linear)
	e.Translate(0, (1-float32(math.Abs(float64(2*at-1))))*far)
}

// OpenSettings opens the dialog of the settings.
func (a *App) OpenSettings() { a.settingsUI = true }

// A look is a theme as the window draws with it.
type look struct {
	name    string
	stamp   int           // the changes made to the theme when it was made
	text    string        // the font, the size and the font of code it was made for
	ui      *ui.Theme     // of the widgets
	list    *ui.Theme     // of the lists, whose chosen row is filled lightly
	editor  *editor.Theme // of the diffs
	sidebar ui.Color      // behind the sidebar
}

// useTheme makes the window draw with the theme of the settings, or the
// one that follows the system's appearance, which the frame's own theme
// tells until it is replaced.
func (a *App) useTheme(c *ui.Context) {
	th := theme.Named(a.Themes, a.Settings.Theme)
	if th == nil {
		th = theme.Following(a.Themes, a.Settings.ThemeLight, a.Settings.ThemeDark, c.Theme().Dark)
	}
	if th == nil {
		return
	}
	set := a.Settings
	text := fmt.Sprint(set.Font, "|", set.FontSize, "|", set.CodeFont)
	// Another theme, or the same one changed since.
	other := th != a.theme || th.Name != a.look.name || th.Stamp != a.look.stamp
	if other || text != a.look.text {
		if other {
			a.theme, a.lanes = th, nil
		}
		a.look = look{name: th.Name, stamp: th.Stamp, text: text, ui: th.UI(), list: th.List(), editor: th.Editor(), sidebar: th.Sidebar()}
		// The text of the settings, in the widgets and the lists; what
		// the app sizes itself follows by the same measure.
		base := a.look.ui.FontSize
		if base == 0 {
			base = c.Theme().FontSize
		}
		textScale, codeFamily = 1, "monospace"
		for _, u := range []*ui.Theme{a.look.ui, a.look.list} {
			u.Font = set.Font
			if set.FontSize > 0 {
				u.FontSize = set.FontSize
			}
		}
		if set.FontSize > 0 && base > 0 {
			textScale = set.FontSize / base
		}
		if set.CodeFont != "" {
			codeFamily = set.CodeFont
		}
		a.styleDiff()
	}
	if a.theme != nil {
		underWay = a.theme.Color("teal")
	}
	c.SetTheme(a.look.ui)
}

// styleDiff gives the diff shown the theme's colors and the settings'
// font for code, at the size of the text.
func (a *App) styleDiff() {
	if a.diff == nil {
		return
	}
	a.styleOf(a.diff)
}

// styleOf gives a diff the colors and the font of the settings.
func (a *App) styleOf(d *editor.DiffState) {
	d.Theme = a.look.editor
	d.Font = ui.Font{}
	if a.Settings.CodeFont != "" || a.Settings.FontSize > 0 {
		d.Font = ui.Font{Family: mono(), Size: a.Settings.FontSize}
	}
}

// inList is a column with the lists' theme, for a list.
func (a *App) inList(c *ui.Context) ui.Element {
	if a.look.list == nil {
		return ui.Column(c)
	}
	return ui.Themed(c, a.look.list)
}

// View builds the window of one repository.
func (a *App) View(c *ui.Context) {
	a.useTheme(c)
	a.body(c)
}

// body builds the repository, in the theme set.
func (a *App) body(c *ui.Context) {
	a.sideButtoned = false
	a.keepDrafts()
	if a.err != nil && len(a.commits) == 0 {
		t := c.Theme()
		ui.Column(c).Fill().Center().Gap(8).Padding(24).Children(func() {
			ui.Text(c, locales.ErrorOpen()).FontSize(fs(16)).Bold()
			ui.Text(c, a.err.Error()).TextColor(t.TextMuted).Selectable()
		})
		return
	}
	// Escape in the terminal is its program's.
	if a.wide.word != "" {
		// Escape is the message's that shows whole, which it closes.
	} else if a.sideFinding && !a.sideShut && !a.leftHidden() && !a.compareNamed() && !a.terminal.focused && !a.settingsUI && c.Shortcut(0, ui.KeyEscape) {
		a.sideFindClose()
	} else if (a.open != nil || a.history != nil || a.blame != nil) && !a.terminal.focused && c.Shortcut(0, ui.KeyEscape) {
		a.closeDiff()
	} else if a.screen == screenCompare && a.compare.findHeld && !a.terminal.focused && !a.settingsUI && c.Shortcut(0, ui.KeyEscape) {
		a.compare.findLeave = true // out of the search of the files, and no further
	} else if a.screen == screenCompare && a.compare.at >= 0 && !a.terminal.focused && !a.settingsUI && c.Shortcut(0, ui.KeyEscape) {
		a.compareUnchoose() // a file chosen is let go of before the screen is left
	} else if a.screen != "" && !a.terminal.focused && !a.settingsUI && c.Shortcut(0, ui.KeyEscape) {
		a.show(a.screen) // the graph again
	} else if len(a.severalChosen()) > 1 && !a.terminal.focused && !a.settingsUI && c.Shortcut(0, ui.KeyEscape) {
		a.chooseFirst()
	} else if a.search.query != "" && !a.terminal.focused && !a.settingsUI && c.Shortcut(0, ui.KeyEscape) {
		// The search is left from anywhere, as from its field.
		a.search.query = ""
	}
	ui.Column(c).Fill().Children(func() {
		a.toolbar(c)
		if a.terminal.open && a.terminal.max {
			ui.Column(c).Grow(1).FillWidth().Children(func() { a.terminalView(c) })
		} else if a.terminal.open {
			ui.SplitVerticalPercent(c, &a.terminal.pct,
				func() { a.panels(c).Fill() },
				func() { a.terminalView(c) },
			).SplitReset(defaultTerminalPct).Grow(1).FillWidth()
		} else {
			a.panels(c).Grow(1).FillWidth()
		}
	})
	a.noticeView(c)
	a.branchDialogView(c)
	a.treeDialogView(c)
	a.deletionView(c)
	a.reworkView(c)
	a.summaryView(c)
	a.acrossWord(c)
	a.forceView(c)
	a.pushAskView(c)
	a.abortView(c)
	a.divergedView(c)
	a.draftView(c)
	a.rewordView(c)
	a.hardResetView(c)
	a.droppingView(c)
	a.unhousingView(c)
	a.stashingView(c)
	a.repoSettingsView(c)
	a.settingsView(c)
	a.identityAskView(c) // over the preferences, which ask it
	a.logClearView(c)    // over the preferences as well
	a.paletteView(c)
	a.runPending()
}

// panels are the sidebar, the graph or a diff, and the right panel. The
// two at the sides go away, each as a drawer is shut, where the screen has
// no use for them, and come back as one is drawn: one of them, the other,
// or both at once, by the one means.
//
// They are set out here the one way whether they rest or slide, so that
// nothing in them is made anew when one begins to move or comes to rest:
// what goes by where it was laid out the frame before, as much of the app
// does, would find itself nowhere then, and show so for a frame, or until
// the pointer moved. The sidebar is as wide as the user left it, which
// shutting it does not change, and the right panel has its share of what
// is beside the sidebar when the sidebar is there; each is laid out once,
// as wide as it is when it shows, and cut by the edge it slides under. What is between
// them has the room that is left, known as it is built.
func (a *App) panels(c *ui.Context) ui.Element {
	box := ui.Row(c.Key("panels")).AlignItems(ui.Stretch)
	shut := func(hidden bool) float32 {
		if hidden {
			return 1
		}
		return 0
	}
	// How far each is shut, from 0 to 1.
	l := box.Animate("left", shut(a.leftHidden() || a.sideShut), 200*time.Millisecond)
	r := box.Animate("right", shut(a.rightHidden()), 200*time.Millisecond)
	box.Clip()
	whole := a.widthOf(c, box, "panels")
	if whole <= 0 {
		whole = 1400 // not laid out yet: as the window is at first
	}
	// The room beside the sidebar, as wide as the sidebar shows, and the
	// right panel's share of it.
	beside := func(left float32) float32 {
		if left > 0 {
			return max(whole-left-panelGrip, 0)
		}
		return whole
	}
	// The right panel is as wide whether the sidebar shows or not: what
	// the sidebar leaves when it goes is for what is between them, and
	// the panel is not set out anew for it.
	share := 1 - min(max(a.centerPct, 20), 90)/100
	left := a.sidebarW * (1 - l)
	rightWhole := share * beside(a.sidebarW)
	right := rightWhole * (1 - r)
	a.middle = beside(left)
	if right > 0 {
		a.middle = max(a.middle-right-panelGrip, 0)
	}
	a.widths["right"] = rightWhole
	a.shownLeft, a.shownRight = left, right
	box.Children(func() {
		if left > 0 {
			ui.Row(c.Key("side-drawer")).Width(left).Shrink(0).AlignItems(ui.Stretch).Clip().Children(func() {
				ui.Column(c.Key("side")).Width(a.sidebarW).Shrink(0).Translate(left-a.sidebarW, 0).Children(func() {
					a.inList(c).Fill().Background(a.look.sidebar).Children(func() {
						if a.compareNamed() {
							a.compareNames(c)
						} else {
							a.sidebar(c)
						}
					})
				})
			})
			// Dragged, the sidebar is as wide as it is dragged to; pressed
			// twice, as wide as it was at first.
			if dx, again := a.panelGrip(c, "grip-left"); again {
				a.sidebarW = defaultSidebarW
			} else if dx != 0 && l <= 0 {
				a.sidebarW = min(max(a.sidebarW+dx, 120), max(whole*0.6, 120))
			}
		}
		// Cut at its edges: what has no room in it is not over the panels.
		ui.Column(c.Key("center")).Grow(1).Shrink(1).Basis(0).MinWidth(0).Clip().Children(func() { a.centerPane(c) })
		if right > 0 {
			// Dragged, the right panel has the share it is dragged to.
			if dx, again := a.panelGrip(c, "grip-right"); again {
				a.centerPct = defaultCenterPct
			} else if room := beside(a.sidebarW); dx != 0 && r <= 0 && room > 0 {
				a.centerPct = min(max(a.centerPct+dx/room*100, 20), 90)
			}
			ui.Row(c.Key("drawer")).Width(right).Shrink(0).AlignItems(ui.Stretch).Clip().Children(func() {
				ui.Column(c.Key("right")).Width(rightWhole).Shrink(0).Children(func() { a.rightPane(c) })
			})
		}
	})
	return box
}

// panelGrip is how wide the line between two panels is: it is dragged.
const panelGrip = 1

// panelGrip is the line between two panels, which is dragged to give one
// more room and the other less: it tells how far it was dragged since the
// last frame, and whether it was pressed twice, which is to have them as
// they were at first. It is as thin as a line, and taken hold of from a
// little either side of it.
func (a *App) panelGrip(c *ui.Context, key string) (dx float32, again bool) {
	t := c.Theme()
	line := ui.Box(c.Key(key)).Width(panelGrip).Shrink(0).Background(t.Border)
	// What takes the pointer is wider than the line, over what is beside it.
	var hold ui.Element
	line.Children(func() {
		hold = ui.Box(c.Key(key + "-hold")).Absolute().Top(0).Bottom(0).Left(-3).Width(panelGrip + 6).
			Cursor(ui.CursorResizeEW).Role(ui.RoleSeparator)
	})
	if hold.Hovered() || hold.Pressed() {
		line.Background(a.look.ui.Accent)
	}
	dx, _, _ = hold.Dragged()
	return dx, hold.DoubleClicked()
}

// leftHidden tells whether the screen has no use for the sidebar: the
// requests to merge are of the host, not of the branches here.
// Nor has the graph while a merge or the like is stopped halfway: the
// room is for the file in conflict and those beside it, and nothing of
// the branches is done before it is concluded or given up.
func (a *App) leftHidden() bool {
	return a.screen == screenPulls || (a.screen == "" && a.doing.Kind != "")
}

// underWay says what is under way with a remote, and how far git says
// it is, in a note over the window: under the toolbar, in the middle. It
// comes as that begins and goes as it ends, and has the way to give it
// up, for a remote that never answers would hold the app for as long as
// it ran. Among the buttons of the toolbar it moved them, and was looked
// for. It is in the color of the theme, as what is chosen is.
func (a *App) underWay(c *ui.Context, bar ui.Element) {
	if a.working != "" {
		a.wasWorking, a.wasProgress = a.working, a.progress
	}
	target := float32(0)
	if a.working != "" {
		target = 1
	}
	shown := bar.Animate("under-way", target, 160*time.Millisecond)
	if shown <= 0 && a.working == "" {
		return
	}
	t := c.Theme()
	under := bar.Bounds()
	whole, _ := c.Size()
	ui.Overlay(c, func() {
		note := ui.Row(c.Key("under-way")).Absolute().Padding(8, 10, 8, 14).Gap(10).AlignItems(ui.Center).Radius(8).
			Background(theme.Mix(t.Background, t.Accent, 0.16)).Border(1, theme.Mix(t.Background, t.Accent, 0.6)).Shadow(0, 4, 16, 0, ui.RGBA(0, 0, 0, 0.3)).
			Label(a.wasWorking).MaxWidth(max(whole-40, 0)).Opacity(shown)
		// In the middle, as wide as it was the frame before; it comes
		// down from under the toolbar.
		w := note.Bounds().W
		note.Left(max((whole-w)/2, 0)).Top(under.Y + under.H + fs(10) - (1-shown)*fs(12))
		note.Children(func() {
			turning(c, t.Accent)
			ui.Text(c, a.wasWorking).Shrink(0).SingleLine()
			if a.wasProgress != "" {
				ui.Text(c, a.wasProgress).Font(mono()).FontSize(fs(11)).TextColor(t.TextMuted).Shrink(1).SingleLine()
			}
			if a.busy && a.working != "" {
				if unless(c, ui.Button(c, locales.SyncStop()).Shrink(0), why(a.stopping, locales.OffBusy())).Clicked() {
					a.later(a.stopNetwork)
				}
			}
		})
	})
}

// sideButton shuts the sidebar and opens it again, at the head of what
// is beside it: it is not there where the screen has no sidebar.
func (a *App) sideButton(c *ui.Context) {
	// One, at the head of the first bar beside the sidebar: the graph
	// across has the bar of a file under its own.
	if a.leftHidden() || a.sideButtoned {
		return
	}
	a.sideButtoned = true
	mark, label := iconSideShut, locales.SidebarHide()
	if a.sideShut {
		mark, label = iconSideOpen, locales.SidebarShow()
	}
	t := c.Theme()
	size := fs(24)
	btn := ui.Row(c.Key("side-button")).Role(ui.RoleButton).Label(label).Tooltip(label).Size(size, size).Shrink(0).Radius(4).
		Center().Cursor(ui.CursorPointer)
	if btn.Hovered() {
		btn.Background(theme.Mix(t.Background, t.Text, 0.16))
	}
	btn.Children(func() { ui.Icon(c, mark).FontSize(fs(15)).TextColor(t.TextMuted) })
	if btn.Clicked() {
		a.later(func() { a.sideShut = !a.sideShut })
	}
}

// rightHidden tells whether the screen has nothing to show in the right
// panel: the commits compared, with the file of them that is looked at.
// The other screens show there what is chosen in them, and a diff, a
// history, a blame and a conflict the files to go to next.
func (a *App) rightHidden() bool {
	// Laid across, the graph has under each commit what the panel would
	// say of it: the panel is for what is not committed, which is done
	// there, and for several commits chosen.
	if a.sideways && a.screen == "" && a.resolve == nil && a.history == nil && a.blame == nil {
		return !a.onWIP() && len(a.severalChosen()) < 2
	}
	if a.screen != screenCompare || a.resolve != nil || a.history != nil || a.blame != nil {
		return false
	}
	return a.open == nil || a.compareShows()
}

// centerPane is what shows between the sidebar and the right panel: the
// graph, a screen in its place, or a file.
func (a *App) centerPane(c *ui.Context) {
	switch {
	case a.resolve != nil:
		a.conflictView(c)
	case a.history != nil:
		a.historyView(c)
	case a.blame != nil:
		a.blameView(c)
	case a.compareShows():
		a.compareView(c) // the file it shows is under its own files
	case a.open != nil && a.sideways && a.screen == "" && a.doing.Kind == "":
		// Under the graph laid across, which stays: the file is looked at
		// in the commit beside, and the one after, without leaving it.
		ui.Column(c).Fill().Children(func() {
			a.graphBar(c)
			// With a divider between them that is dragged, as any two.
			if a.wide.above <= 0 {
				a.wide.above = fs(360)
			}
			ui.SplitVertical(c.Key("across-file"), &a.wide.above,
				func() { ui.Column(c).Fill().Children(func() { a.acrossView(c) }) },
				func() { ui.Column(c).Fill().Children(func() { a.diffView(c) }) }).Grow(1).Basis(0).FillWidth()
		})
	case a.open != nil:
		a.diffView(c)
	case a.screen == screenPulls:
		a.pullsView(c)
	case a.screen == screenReflog:
		a.reflogView(c)
	case a.screen == screenCompare:
		a.compareView(c)
	case a.doing.Kind != "":
		// Until it is concluded or given up, what is stopped halfway is
		// what shows, not the commits: nothing of them is done meanwhile.
		a.doingView(c)
	default:
		ui.Column(c).Fill().Children(func() {
			a.graphBar(c)
			if a.sideways {
				ui.Column(c).Grow(1).Basis(0).FillWidth().Children(func() { a.acrossView(c) })
				return
			}
			a.inList(c).Grow(1).FillWidth().Children(func() { a.graphView(c) })
		})
	}
}

// rightPane is the right panel: the request looked at, the uncommitted
// changes, what differs between two commits chosen, or a commit.
func (a *App) rightPane(c *ui.Context) {
	nothing := func(what string) {
		ui.Column(c).Fill().Center().Padding(24).Children(func() {
			ui.Text(c, what).TextColor(c.Theme().TextMuted).TextAlign(ui.Center)
		})
	}
	switch many := a.severalChosen(); {
	// The screens that list something show here the one chosen in them,
	// and say so until one is: not what the graph has chosen.
	case a.screen == screenPulls && a.viewing == nil:
		nothing(locales.RightPull(a.pullKind()))
	case a.screen == screenReflog && a.peek == "":
		nothing(locales.RightReflog())
	case a.viewing != nil:
		a.pullView(c)
	case a.peek == "" && a.onWIP():
		a.stagingView(c)
	case len(many) == 2:
		a.betweenView(c, many)
	case len(many) > 2:
		a.severalView(c, many)
	default:
		a.betweenDrop()
		a.detailView(c)
	}
}

// noticeView is all of what went wrong, over the window: the toolbar has
// room for two lines of it, and git may say more, which is the part that
// tells what to do. It can be selected, to be copied.
func (a *App) noticeView(c *ui.Context) {
	if !a.noticeWhole || a.notice == "" {
		a.noticeWhole = false
		return
	}
	t := c.Theme()
	open := true
	ui.DialogBase(c, &open, func(backdrop, panel ui.Element) {
		w, h := c.Size()
		backdrop.Background(ui.RGBA(0, 0, 0, 0.4))
		panel.Width(560).MaxWidth(w-40).MaxHeight(h-40).Padding(16).Gap(12).Radius(10).Background(t.Background).Border(1, t.Border).
			Label(locales.NoticeTitle())
		panel.Children(func() {
			ui.Text(c, locales.NoticeTitle()).Bold().FontSize(fs(15))
			ui.Scroll(c.Key("notice")).Grow(1).Shrink(1).MaxHeight(fs(320)).FillWidth().Children(func() {
				ui.Text(c, a.notice).Selectable().TextColor(t.Danger)
			})
			ui.Row(c).Justify(ui.End).FillWidth().Children(func() {
				if ui.PrimaryButton(c, locales.SettingsDone()).Clicked() {
					open = false
				}
			})
		})
	})
	if !open {
		a.noticeWhole = false
	}
}
