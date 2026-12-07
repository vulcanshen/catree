package bundled

import (
	"slices"
	"testing"
)

// Windows names for each program the number of the one that started it,
// and gives the number of one that ended to another: a program whose
// starter is long gone is not taken for started by the one that has its
// number now, which began after it.
func TestOnlyWhatBeganAfterAProgramWasStartedByIt(t *testing.T) {
	// 100 is the git stopped, begun at 50.
	of := map[uint32][]uint32{
		100: {101, 7, 102, 100},
		101: {103},
		7:   {8},   // started by what 7 started, which is not ours
		103: {101}, // a number given again, round to one found already
		102: {104},
	}
	begun := map[uint32]int64{
		100: 50,
		101: 60, // started by it
		103: 70, // and by what it started
		7:   10, // older than it: of another that had its number
		8:   90,
		// 102 cannot be asked when it began, nor then what it started
		104: 95,
	}
	began := func(pid uint32) (int64, bool) {
		at, ok := begun[pid]
		return at, ok
	}
	if got := descendants(100, of, began); !slices.Equal(got, []uint32{101, 103}) {
		t.Errorf("started by it: %v, want 101 and 103", got)
	}
	// One of them that cannot be asked when it began is not known to have
	// started any; the one stopped itself is taken at its word, as it is
	// ours and its number no other's yet.
	if got := descendants(102, of, began); !slices.Equal(got, []uint32{104}) {
		t.Errorf("started by the one stopped, which cannot be asked: %v", got)
	}
	// And so are those of them that cannot be asked either.
	of[102] = []uint32{104, 105}
	if got := descendants(102, of, began); !slices.Equal(got, []uint32{104, 105}) {
		t.Errorf("started by the one stopped, neither to be asked: %v", got)
	}
}
