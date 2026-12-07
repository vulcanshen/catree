// Package conflict reads a file that git left with conflict markers, and
// writes it again with a side chosen for each conflict.
package conflict

import "strings"

// A Block is a part of the file: text both sides agree on, or a conflict
// with what each side has there.
type Block struct {
	Text string // of a part without conflict

	Conflict     bool
	Ours, Theirs string // what each side has, lines whole
	// The names git gave the sides after the markers, as HEAD and the
	// branch merged.
	OursName, TheirsName string
}

// A Pick is what a conflict is resolved with.
type Pick uint8

const (
	None Pick = iota
	Ours
	Theirs
	Both // ours, then theirs
)

func marker(line, mark string) (name string, ok bool) {
	rest, ok := strings.CutPrefix(line, mark)
	if !ok || (rest != "" && rest[0] != ' ' && rest[0] != '\n' && rest[0] != '\r') {
		return "", false
	}
	return strings.TrimSpace(rest), true
}

// Parse splits a file at its conflict markers. Ok is false when it has
// no conflict, markers that do not pair up, or a conflict in which a
// side has a line that reads as where the sides part: the file is then
// to be fixed by hand.
func Parse(text string) (blocks []Block, ok bool) {
	const (
		plain = iota
		ours
		base // of the diff3 style, which is left out
		theirs
	)
	state := plain
	var text0 strings.Builder
	var cur Block
	flush := func() {
		if text0.Len() > 0 {
			blocks = append(blocks, Block{Text: text0.String()})
			text0.Reset()
		}
	}
	for _, line := range strings.SplitAfter(text, "\n") {
		switch state {
		case plain:
			if name, is := marker(line, "<<<<<<<"); is {
				flush()
				cur, state = Block{Conflict: true, OursName: name}, ours
			} else {
				text0.WriteString(line)
			}
		case ours, base:
			if _, is := marker(line, "|||||||"); is && state == ours {
				state = base
			} else if rest, is := marker(line, "======="); is && rest == "" {
				// Git writes nothing after it: with more, it is a line of a side.
				state = theirs
			} else if state == ours {
				cur.Ours += line
			}
		case theirs:
			if name, is := marker(line, ">>>>>>>"); is {
				cur.TheirsName = name
				blocks, state = append(blocks, cur), plain
				ok = true
			} else if rest, is := marker(line, "======="); is && rest == "" {
				// Twice in one conflict: a side has such a line of its
				// own, and which of the two parts them cannot be told.
				return nil, false
			} else {
				cur.Theirs += line
			}
		}
	}
	if state != plain {
		return nil, false
	}
	flush()
	return blocks, ok
}

// Resolve writes the file with each conflict replaced by its pick, in
// the order of the conflicts. A conflict without a pick keeps both sides.
func Resolve(blocks []Block, picks []Pick) string {
	var out strings.Builder
	n := 0
	for _, b := range blocks {
		if !b.Conflict {
			out.WriteString(b.Text)
			continue
		}
		pick := Both
		if n < len(picks) && picks[n] != None {
			pick = picks[n]
		}
		n++
		if pick == Ours || pick == Both {
			out.WriteString(b.Ours)
		}
		if pick == Theirs || pick == Both {
			out.WriteString(b.Theirs)
		}
	}
	return out.String()
}
