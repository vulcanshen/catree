package conflict

import "testing"

const file = "one\n<<<<<<< HEAD\nmine\nmine too\n=======\ntheirs\n>>>>>>> topic\ntwo\n<<<<<<< HEAD\n||||||| base\nold\n=======\nadded\n>>>>>>> topic\n"

func TestParseAndResolve(t *testing.T) {
	blocks, ok := Parse(file)
	if !ok || len(blocks) != 4 {
		t.Fatalf("ok %v, %d blocks: %+v", ok, len(blocks), blocks)
	}
	if b := blocks[1]; b.Ours != "mine\nmine too\n" || b.Theirs != "theirs\n" || b.OursName != "HEAD" || b.TheirsName != "topic" {
		t.Errorf("the first conflict: %+v", b)
	}
	// The base of the diff3 style is left out: ours deleted the line.
	if b := blocks[3]; b.Ours != "" || b.Theirs != "added\n" {
		t.Errorf("the second conflict: %+v", b)
	}
	for _, c := range []struct {
		picks []Pick
		want  string
	}{
		{[]Pick{Ours, Theirs}, "one\nmine\nmine too\ntwo\nadded\n"},
		{[]Pick{Theirs, Ours}, "one\ntheirs\ntwo\n"},
		{[]Pick{Both, None}, "one\nmine\nmine too\ntheirs\ntwo\nadded\n"},
	} {
		if got := Resolve(blocks, c.picks); got != c.want {
			t.Errorf("picks %v: %q, want %q", c.picks, got, c.want)
		}
	}
}

// Git writes nothing after the line between the two sides: a line of a
// side that begins as it does and goes on, as a title underlined does, is
// of that side.
func TestALineOfASideThatBeginsAsTheOneBetweenThem(t *testing.T) {
	blocks, ok := Parse("<<<<<<< HEAD\n======= Results =======\nmine\n=======\r\ntheirs\n>>>>>>> topic\n")
	if !ok || len(blocks) != 1 {
		t.Fatalf("ok %v, %d blocks: %+v", ok, len(blocks), blocks)
	}
	if b := blocks[0]; b.Ours != "======= Results =======\nmine\n" || b.Theirs != "theirs\n" {
		t.Errorf("the conflict: %+v", b)
	}
}

func TestNothingToParse(t *testing.T) {
	for _, text := range []string{
		"no conflict\n=======\nan underline\n",
		"<<<<<<< HEAD\nnever closed\n=======\n",
		"<<<<<<<not a marker\n",
	} {
		if blocks, ok := Parse(text); ok {
			t.Errorf("%q parsed: %+v", text, blocks)
		}
	}
}

// A side that has a line of seven equals signs of its own, as under a
// heading, cannot be told from where the sides part: the file is not
// split at a guess, which would give each side lines of the other.
func TestALineOfASideThatReadsAsWhereTheSidesPart(t *testing.T) {
	for _, text := range []string{
		"<<<<<<< HEAD\nTitle\n=======\nours\n=======\ntheirs\n>>>>>>> other\n",
		"<<<<<<< HEAD\nours\n=======\nTitle\n=======\ntheirs\n>>>>>>> other\n",
	} {
		if blocks, ok := Parse(text); ok {
			t.Errorf("%q was split: %+v", text, blocks)
		}
	}
	// With more after them, they are lines of a side as before.
	if blocks, ok := Parse("<<<<<<< HEAD\n======= a\nours\n=======\ntheirs\n>>>>>>> other\n"); !ok || blocks[0].Ours != "======= a\nours\n" {
		t.Errorf("%+v %v", blocks, ok)
	}
}
