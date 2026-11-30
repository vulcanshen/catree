package ai

import "testing"

// The models a vendor has settled are told from those it is trying and
// those it dated, by their names: the first are listed first.
func TestSettledModelsAreToldByName(t *testing.T) {
	for name, want := range map[string]bool{
		"gemini-2.5-flash":                    true,
		"gemini-2.5-pro":                      true,
		"gemini-flash-latest":                 true,
		"gpt-4o":                              true,
		"gpt-4o-mini":                         true,
		"claude-sonnet-4-5":                   true,
		"llama3.2":                            true,
		"gemini-2.5-flash-preview-09-2025":    false,
		"gemini-2.0-flash-exp":                false,
		"gemini-2.0-flash-001":                false,
		"gemini-2.0-flash-thinking-exp-01-21": false,
		"gpt-4o-2024-08-06":                   false,
		"claude-sonnet-4-5-20250929":          false,
		"grok-beta":                           false,
	} {
		if got := Settled(name); got != want {
			t.Errorf("%s: settled %v, want %v", name, got, want)
		}
	}
}
