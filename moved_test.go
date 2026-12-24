package main

import (
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/vulcanshen/catree/internal/forge"
	"github.com/vulcanshen/catree/locales"
)

// kept in memory, as the system keeps secrets: what is not there is said
// so, and refused says that the user did not let the app read it.
type memory struct {
	of      map[string]string
	refused error
	asked   int
}

func (m *memory) Get(name string) ([]byte, error) {
	m.asked++
	if m.refused != nil {
		return nil, m.refused
	}
	if v, ok := m.of[name]; ok {
		return []byte(v), nil
	}
	return nil, mygo.ErrSecretNotFound
}

func (m *memory) Set(name string, value []byte) error {
	if m.refused != nil {
		return m.refused
	}
	m.of[name] = string(value)
	return nil
}

func (m *memory) Delete(name string) error { delete(m.of, name); return nil }

// What the app kept under the identifier it had before is brought over
// the first time it is wanted, and is no longer kept there.
func TestWhatWasKeptUnderTheOldIdentifierIsBroughtOver(t *testing.T) {
	old := &memory{of: map[string]string{"sign-ins": "{}", "other": "x"}}
	now := &memory{of: map[string]string{}}
	s := moved{now: now, old: old}

	data, err := s.Get("sign-ins")
	if err != nil || string(data) != "{}" {
		t.Fatalf("%q, %v", data, err)
	}
	if now.of["sign-ins"] != "{}" {
		t.Error("it was not kept where secrets are kept now")
	}
	if _, there := old.of["sign-ins"]; there {
		t.Error("it is still kept under the old identifier")
	}
	if old.of["other"] != "x" {
		t.Error("what was not asked for was touched")
	}

	// The next time, the old place is not looked in.
	asked := old.asked
	if data, err := s.Get("sign-ins"); err != nil || string(data) != "{}" {
		t.Fatalf("%q, %v", data, err)
	}
	if old.asked != asked {
		t.Error("the old place was looked in for what is kept now")
	}
}

// What is kept now is what counts: the old place is not read over it.
func TestWhatIsKeptNowIsNotReplacedByWhatWasKept(t *testing.T) {
	old := &memory{of: map[string]string{"sign-ins": "old"}}
	now := &memory{of: map[string]string{"sign-ins": "new"}}
	data, err := moved{now: now, old: old}.Get("sign-ins")
	if err != nil || string(data) != "new" {
		t.Fatalf("%q, %v", data, err)
	}
	if old.asked != 0 || old.of["sign-ins"] != "old" {
		t.Error("the old place was touched")
	}
}

// Kept in neither, it is not found.
func TestWhatWasNeverKeptIsNotFound(t *testing.T) {
	now := &memory{of: map[string]string{}}
	if _, err := (moved{now: now, old: &memory{of: map[string]string{}}}).Get("sign-ins"); !errors.Is(err, mygo.ErrSecretNotFound) {
		t.Errorf("%v", err)
	}
	if len(now.of) != 0 {
		t.Error("something was kept")
	}
}

// Where the user did not let the app read the old place, it is as if
// nothing were there, and they are not asked again at every start.
func TestTheOldPlaceIsAskedOnceWhereTheUserSaidNo(t *testing.T) {
	old := &memory{of: map[string]string{"sign-ins": "{}"}, refused: errors.New("the user said no")}
	now := &memory{of: map[string]string{}}
	s := moved{now: now, old: old}
	for range 2 {
		if _, err := s.Get("sign-ins"); !errors.Is(err, mygo.ErrSecretNotFound) {
			t.Errorf("%v", err)
		}
	}
	if old.asked != 1 {
		t.Errorf("the old place was asked %d times", old.asked)
	}
	if _, kept := now.of["sign-ins"]; kept {
		t.Error("something was kept as the sign-ins")
	}
}

// A sign-in brought over and then signed out of does not come back from
// where it was, which is what would happen where it is left there.
func TestWhatWasBroughtOverAndRemovedDoesNotComeBack(t *testing.T) {
	old := &memory{of: map[string]string{"sign-ins": "{}"}}
	now := &memory{of: map[string]string{}}
	s := moved{now: now, old: old, leave: true}
	if data, err := s.Get("sign-ins"); err != nil || string(data) != "{}" {
		t.Fatalf("%q, %v", data, err)
	}
	if old.of["sign-ins"] != "{}" {
		t.Error("it was taken from where it was, where it is to be left")
	}
	if err := s.Delete("sign-ins"); err != nil {
		t.Fatal(err)
	}
	asked := old.asked
	if _, err := s.Get("sign-ins"); !errors.Is(err, mygo.ErrSecretNotFound) {
		t.Errorf("it came back: %v", err)
	}
	if old.asked != asked {
		t.Error("the old place was asked again")
	}
	// Another secret is still looked for there.
	old.of["ai-keys"] = "k"
	if data, err := s.Get("ai-keys"); err != nil || string(data) != "k" {
		t.Errorf("%q, %v", data, err)
	}
}

// What cannot be kept where secrets are kept now is not taken from where
// it was: it is still answered, and tried again the next time.
func TestWhatCannotBeKeptStaysWhereItWas(t *testing.T) {
	old := &memory{of: map[string]string{"sign-ins": "{}"}}
	now := &refusing{}
	data, err := moved{now: now, old: old}.Get("sign-ins")
	if err != nil || string(data) != "{}" {
		t.Fatalf("%q, %v", data, err)
	}
	if old.of["sign-ins"] != "{}" {
		t.Error("it was taken from where it was, and is kept nowhere")
	}
	asked := old.asked
	if data, err := (moved{now: now, old: old}).Get("sign-ins"); err != nil || string(data) != "{}" {
		t.Fatalf("the next time: %q, %v", data, err)
	}
	if old.asked == asked {
		t.Error("it was not tried again the next time")
	}
}

// Two secrets asked for at once, as the sign-ins and the keys of the
// models are, are both noted as asked for: the one noted last does not
// take the place of the other, which would be looked for again in the old
// place, and come back once the user removed it.
func TestTwoAskedForAtOnceAreBothNoted(t *testing.T) {
	old := &waiting{of: map[string]string{"sign-ins": "{}", "ai-keys": "k"}}
	now := &waiting{of: map[string]string{}}
	s := moved{now: now, old: old, leave: true}
	var both sync.WaitGroup
	for _, name := range []string{"sign-ins", "ai-keys"} {
		both.Add(1)
		go func() {
			defer both.Done()
			if _, err := s.Get(name); err != nil {
				t.Errorf("%s: %v", name, err)
			}
		}()
	}
	both.Wait()
	for name := range s.done() {
		delete(old.of, name)
	}
	if len(old.of) != 0 {
		t.Errorf("not noted as asked for: %v", old.of)
	}
}

// waiting keeps secrets as memory does, for several at once, and takes
// its time to answer, as the system does while it asks the user.
type waiting struct {
	sync.Mutex
	of map[string]string
}

func (w *waiting) Get(name string) ([]byte, error) {
	time.Sleep(20 * time.Millisecond)
	w.Lock()
	defer w.Unlock()
	if v, ok := w.of[name]; ok {
		return []byte(v), nil
	}
	return nil, mygo.ErrSecretNotFound
}

func (w *waiting) Set(name string, value []byte) error {
	w.Lock()
	defer w.Unlock()
	w.of[name] = string(value)
	return nil
}

func (w *waiting) Delete(name string) error {
	w.Lock()
	defer w.Unlock()
	delete(w.of, name)
	return nil
}

// refusing has nothing and keeps nothing.
type refusing struct{}

func (*refusing) Get(string) ([]byte, error) { return nil, mygo.ErrSecretNotFound }
func (*refusing) Set(string, []byte) error   { return errors.New("no room") }
func (*refusing) Delete(string) error        { return nil }

// A reading that failed for another reason than there being nothing is
// said as it is: the old place is not looked in on the strength of it.
func TestAReadingThatFailedIsSaid(t *testing.T) {
	failed := errors.New("the store is locked")
	old := &memory{of: map[string]string{"sign-ins": "{}"}}
	if _, err := (moved{now: &memory{refused: failed}, old: old}).Get("sign-ins"); !errors.Is(err, failed) {
		t.Errorf("%v", err)
	}
	if old.asked != 0 {
		t.Error("the old place was looked in")
	}
}

// unread is a place that cannot be read for a time, as the passwords of
// the system while they are locked, and is written all the same.
type unread struct {
	*memory
	err error
}

func (u *unread) Get(name string) ([]byte, error) {
	if u.err != nil {
		return nil, u.err
	}
	return u.memory.Get(name)
}

// What could not be read is not written over: a sign-in or a key kept
// then would be the only one, the others gone. Read once it can be, it
// is kept with them.
func TestWhatCouldNotBeReadIsNotWrittenOver(t *testing.T) {
	was, _ := json.Marshal(map[string]kept{"a.example": {Access: "x"}})
	u := &unread{&memory{of: map[string]string{secretName: string(was), aiSecret: `{"gemini":"k"}`}}, errors.New("locked")}
	old := secrets
	secrets = u
	reset := func() {
		tokens.read, tokens.of, tokens.old, tokens.unread, tokens.none, tokens.gone = false, nil, nil, nil, false, nil
		aiKeys.read, aiKeys.of, aiKeys.unread, aiKeys.none, aiKeys.gone = false, nil, nil, false, nil
	}
	reset()
	defer func() { secrets = old; reset() }()

	if err := keep("b.example", kept{Access: "y"}); err == nil {
		t.Error("a sign-in is kept over those not read")
	}
	if err := signOut("b.example"); err == nil {
		t.Error("signed out over those not read")
	}
	if err := saveAIKey("openai", "z"); err == nil {
		t.Error("a key is kept over those not read")
	}
	if err := saveAIKey("gemini", ""); err == nil {
		t.Error("a key is forgotten over those not read")
	}
	if u.of[secretName] != string(was) || u.of[aiSecret] != `{"gemini":"k"}` {
		t.Fatalf("written over: %v", u.of)
	}
	u.err = nil
	if err := keep("b.example", kept{Access: "y"}); err != nil {
		t.Fatal(err)
	}
	if err := saveAIKey("openai", "z"); err != nil {
		t.Fatal(err)
	}
	var hosts map[string]kept
	var keys map[string]string
	json.Unmarshal([]byte(u.of[secretName]), &hosts)
	json.Unmarshal([]byte(u.of[aiSecret]), &keys)
	if hosts["a.example"].Access != "x" || hosts["b.example"].Access != "y" || keys["gemini"] != "k" || keys["openai"] != "z" {
		t.Errorf("kept %v and %v", hosts, keys)
	}
}

// shut is a store that says nothing is there while it is shut, as the
// passwords of Linux do once the user sends away their question.
type shut struct {
	*memory
	shut bool
}

func (s *shut) Get(name string) ([]byte, error) {
	if s.shut {
		return nil, mygo.ErrSecretNotFound
	}
	return s.memory.Get(name)
}

// What the system said was not there, and is there after all, is not
// written over either: it is read again before anything is written.
func TestWhatWasSaidNotThereIsNotWrittenOver(t *testing.T) {
	was, _ := json.Marshal(map[string]kept{"a.example": {Access: "x"}, "c.example": {Access: "w"}})
	s := &shut{&memory{of: map[string]string{secretName: string(was), aiSecret: `{"gemini":"k","mistral":"m"}`}}, true}
	old := secrets
	secrets = s
	reset := func() {
		tokens.read, tokens.of, tokens.old, tokens.unread, tokens.none, tokens.gone = false, nil, nil, nil, false, nil
		aiKeys.read, aiKeys.of, aiKeys.unread, aiKeys.none, aiKeys.gone = false, nil, nil, false, nil
	}
	reset()
	defer func() { secrets = old; reset() }()

	if token("a.example") != "" || aiKey("gemini") != "" {
		t.Fatal("read from a store that is shut")
	}
	s.shut = false
	if err := signOut("c.example"); err != nil {
		t.Fatal(err)
	}
	if err := keep("b.example", kept{Access: "y"}); err != nil {
		t.Fatal(err)
	}
	if err := saveAIKey("mistral", ""); err != nil {
		t.Fatal(err)
	}
	if err := saveAIKey("openai", "z"); err != nil {
		t.Fatal(err)
	}
	var hosts map[string]kept
	var keys map[string]string
	json.Unmarshal([]byte(s.of[secretName]), &hosts)
	json.Unmarshal([]byte(s.of[aiSecret]), &keys)
	if hosts["a.example"].Access != "x" || hosts["b.example"].Access != "y" || keys["gemini"] != "k" || keys["openai"] != "z" {
		t.Errorf("kept %v and %v", hosts, keys)
	}
	if _, there := hosts["c.example"]; there {
		t.Error("the one signed out of is back")
	}
	if _, there := keys["mistral"]; there {
		t.Error("the key forgotten is back")
	}
	if token("a.example") != "x" || aiKey("gemini") != "k" {
		t.Error("what was there is not used once read")
	}
}

// Nothing is taken away from the system for a key forgotten while it
// says none is kept: it may be keeping them shut.
func TestNothingIsTakenAwayWhileNoneIsSaidToBeKept(t *testing.T) {
	s := &shut{&memory{of: map[string]string{secretName: `{"a.example":{}}`, aiSecret: `{"gemini":"k"}`}}, true}
	old := secrets
	secrets = s
	reset := func() {
		tokens.read, tokens.of, tokens.old, tokens.unread, tokens.none, tokens.gone = false, nil, nil, nil, false, nil
		aiKeys.read, aiKeys.of, aiKeys.unread, aiKeys.none, aiKeys.gone = false, nil, nil, false, nil
	}
	reset()
	defer func() { secrets = old; reset() }()
	saveAIKey("openai", "")
	signOut("b.example")
	if s.of[aiSecret] != `{"gemini":"k"}` || s.of[secretName] != `{"a.example":{}}` {
		t.Errorf("taken away: %v", s.of)
	}
}

// What was read once is taken away when the last of it is forgotten,
// whatever the system says since of what it keeps.
func TestTheLastOfWhatWasReadIsTakenAway(t *testing.T) {
	was, _ := json.Marshal(map[string]kept{"a.example": {Access: "x"}})
	s := &shut{&memory{of: map[string]string{secretName: string(was), aiSecret: `{"gemini":"k"}`}}, false}
	old := secrets
	secrets = s
	reset := func() {
		tokens.read, tokens.of, tokens.old, tokens.unread, tokens.none, tokens.gone = false, nil, nil, nil, false, nil
		aiKeys.read, aiKeys.of, aiKeys.unread, aiKeys.none, aiKeys.gone = false, nil, nil, false, nil
	}
	reset()
	defer func() { secrets = old; reset() }()
	if token("a.example") != "x" || aiKey("gemini") != "k" {
		t.Fatal("not read")
	}
	s.shut = true
	signOut("a.example")
	saveAIKey("gemini", "")
	if len(s.of) != 0 {
		t.Errorf("still kept: %v", s.of)
	}
}

// locked is a store as the passwords of Linux are while locked: asked
// for a secret, it says none is there once the user sends its question
// away; asked to keep one, it asks again, and keeps it once let in.
type locked struct {
	*memory
	shut bool
	lets bool // the user lets it open as it asks to keep something
}

func (s *locked) Get(name string) ([]byte, error) {
	if s.shut {
		return nil, mygo.ErrSecretNotFound
	}
	return s.memory.Get(name)
}

func (s *locked) Set(name string, value []byte) error {
	if s.shut && !s.lets {
		return errors.New("cannot create an item in a locked collection")
	}
	s.shut = false
	return s.memory.Set(name, value)
}

// Where the system says nothing is kept of what it has locked, what is
// kept there is not written over by one who sends the question away as
// it reads and lets it open as it writes; and nothing is kept, and it is
// said why, while it stays locked.
func TestWhatIsLockedIsNotTakenForNothingKept(t *testing.T) {
	was, _ := json.Marshal(map[string]kept{"a.example": {Token: forge.Token{Access: "x"}}})
	s := &locked{memory: &memory{of: map[string]string{secretName: string(was), aiSecret: `{"gemini":"k"}`}}, shut: true}
	old := secrets
	secrets = s
	reset := func() {
		tokens.read, tokens.of, tokens.old, tokens.unread, tokens.none, tokens.gone = false, nil, nil, nil, false, nil
		aiKeys.read, aiKeys.of, aiKeys.unread, aiKeys.none, aiKeys.gone = false, nil, nil, false, nil
	}
	reset()
	defer func() { secrets = old; reset() }()

	if token("a.example") != "" {
		t.Fatal("read from a store that is locked")
	}
	if err := keep("b.example", kept{Token: forge.Token{Access: "y"}}); err == nil || err.Error() != locales.SecretsLocked() {
		t.Errorf("locked, keeping says %v", err)
	}
	if err := saveAIKey("openai", "z"); err == nil || err.Error() != locales.SecretsLocked() {
		t.Errorf("locked, keeping a key says %v", err)
	}
	if token("b.example") != "" || aiKey("openai") != "" {
		t.Error("what was not kept is used")
	}

	s.lets = true
	if err := keep("b.example", kept{Token: forge.Token{Access: "y"}}); err != nil {
		t.Fatal(err)
	}
	s.shut = true
	if err := saveAIKey("openai", "z"); err != nil {
		t.Fatal(err)
	}
	var hosts map[string]kept
	var keys map[string]string
	json.Unmarshal([]byte(s.of[secretName]), &hosts)
	json.Unmarshal([]byte(s.of[aiSecret]), &keys)
	if hosts["a.example"].Access != "x" || hosts["b.example"].Access != "y" || keys["gemini"] != "k" || keys["openai"] != "z" {
		t.Errorf("kept %v and %v", hosts, keys)
	}
	if _, left := s.of[openCheck]; left {
		t.Error("what it was tried with is left there")
	}
}
