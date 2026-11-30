package app

import (
	"slices"
	"testing"
)

// What somebody wrote is parted into its words and the lines it
// suggests, which the hosts keep between fences.
func TestThePartsOfWhatSuggests(t *testing.T) {
	parts := suggestionParts("Shorter:\r\n```suggestion:-0+1\n\treturn x\n```\nand\n````suggestion\n```\n````\n```go\ncode\n```")
	if len(parts) != 5 || parts[0].text != "Shorter:" || !parts[1].block || !slices.Equal(parts[1].lines, []string{"\treturn x"}) ||
		parts[2].text != "and" || !slices.Equal(parts[3].lines, []string{"```"}) || parts[4].text != "```go\ncode\n```" {
		t.Errorf("parts: %+v", parts)
	}
	if parts := suggestionParts("```suggestion\n```"); len(parts) != 3 || !parts[1].block || len(parts[1].lines) != 0 {
		t.Errorf("one that takes the lines away: %+v", parts)
	}
	if parts := suggestionParts("no\n```suggestion\nopen"); len(parts) != 2 || parts[1].text != "```suggestion\nopen" {
		t.Errorf("never closed: %+v", parts)
	}
}
