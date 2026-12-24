package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"time"

	"github.com/vulcanshen/catree/internal/forge"
)

// draftsFile is where what was written on the lines of requests and not
// sent yet is kept, beside the log of the work tree: closed, or gone
// down, the app has it on being opened again.
const draftsFile = "drafts.json"

// draftsUnread is where a file that could not be read as one is put.
const draftsUnread = "drafts.unread.json"

// keptDraft is a lineDraft as the file has it.
type keptDraft struct {
	Path string      `json:"path"`
	Line int         `json:"line"`
	From int         `json:"from,omitempty"`
	Old  bool        `json:"old,omitempty"`
	At   forge.Place `json:"at"`
	Body string      `json:"body"`
	AI   bool        `json:"ai,omitempty"`
	Head string      `json:"head"`
}

// draftsOf names a request in the file: where it is hosted, and its number.
func (a *App) draftsOf(number int) string {
	return fmt.Sprintf("%s/%s/%s#%d", a.keptAt.Host, a.keptAt.Owner, a.keptAt.Name, number)
}

// readDrafts reads the file, once.
func (a *App) readDrafts() {
	if a.draftsRead || a.ops == nil {
		return
	}
	a.draftsRead, a.draftsOn = true, map[string][]lineDraft{}
	data, err := a.ops.Get(draftsFile)
	if err != nil {
		// None kept; or one that could not be read, which is not
		// written over.
		a.draftsOff = !errors.Is(err, os.ErrNotExist)
		return
	}
	var kept map[string][]keptDraft
	if json.Unmarshal(data, &kept) != nil {
		// Not to be written over with what is kept next: aside, as it is.
		a.ops.Put(draftsUnread, data)
		return
	}
	for of, drafts := range kept {
		for _, k := range drafts {
			a.draftsOn[of] = append(a.draftsOn[of], lineDraft{path: k.Path, line: k.Line, from: k.From, old: k.Old, at: k.At, body: k.Body, ai: k.AI, head: k.Head})
		}
	}
}

// keepDrafts writes the file when what is kept for a request, the one
// shown or one kept aside, is no longer what the file has. Those of the
// requests not looked at since the app was opened stay as they are.
func (a *App) keepDrafts() {
	if a.ops == nil || a.viewing == nil && len(a.kept) == 0 {
		return
	}
	a.readDrafts()
	if a.draftsOff {
		return
	}
	changed := false
	sync := func(v *viewing) {
		of := a.draftsOf(v.pull.Number)
		if slices.Equal(a.draftsOn[of], v.drafts) {
			return
		}
		changed = true
		if len(v.drafts) == 0 {
			delete(a.draftsOn, of)
		} else {
			a.draftsOn[of] = slices.Clone(v.drafts)
		}
	}
	if a.viewing != nil {
		sync(a.viewing)
	}
	for _, v := range a.kept {
		sync(v)
	}
	// What could not be written is written again, a while later: what
	// is kept is followed at once all the same.
	if a.draftsStale = a.draftsStale || changed; !a.draftsStale || !changed && time.Now().Before(a.draftsRetry) {
		return
	}
	kept := map[string][]keptDraft{}
	for of, drafts := range a.draftsOn {
		for _, k := range drafts {
			kept[of] = append(kept[of], keptDraft{Path: k.path, Line: k.line, From: k.from, Old: k.old, At: k.at, Body: k.body, AI: k.ai, Head: k.head})
		}
	}
	if data, err := json.MarshalIndent(kept, "", "\t"); err == nil {
		// Not written, it is kept while the app is open still.
		a.draftsStale = a.ops.Put(draftsFile, data) != nil
		a.draftsRetry = time.Now().Add(5 * time.Second)
	}
}
