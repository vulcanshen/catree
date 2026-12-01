package app

import (
	"testing"

	"github.com/vulcanshen/catree/internal/git/gittest"
	"github.com/vulcanshen/catree/locales"
)

// The preferences say what the app is: its version, or that it was built
// from the sources, and where it is found, each a link that opens there.
func TestThePreferencesSayWhatTheAppIs(t *testing.T) {
	a, tt := open(t, gittest.Sample(t))
	var opened []string
	a.OpenURL = func(address string) { opened = append(opened, address) }
	a.settingsUI, a.settingsTab = true, settingsAbout
	tt.Frame()
	wantTexts(t, tt, "Catree", locales.AboutFromSource(), locales.AboutTagline(), locales.AboutLicense())
	a.Version = "0.1.0-beta.1"
	tt.Frame()
	wantTexts(t, tt, locales.AboutVersion("0.1.0-beta.1"))
	for _, name := range []string{locales.AboutSource(), locales.AboutReport(), locales.AboutDiscuss(), locales.AboutSupport()} {
		click(t, tt, name)
		tt.Frame()
	}
	want := []string{aboutRepo, aboutIssues, aboutTalk, aboutSupport}
	if len(opened) != len(want) {
		t.Fatalf("opened %v", opened)
	}
	for i := range want {
		if opened[i] != want[i] {
			t.Errorf("opened %s, not %s", opened[i], want[i])
		}
	}
}
