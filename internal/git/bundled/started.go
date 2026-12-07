package bundled

import "slices"

// descendants are the programs a program started, and those they started
// in their turn, among those the system has: of names, for each, those
// that say it started them, and began tells when one began, if it can be
// asked. Windows keeps for a program the number of the one that started
// it after that one has ended, and gives the number to another: so only
// one that began no earlier than its starter is taken for started by it,
// and one that cannot be asked is not.
func descendants(by uint32, of map[uint32][]uint32, began func(uint32) (int64, bool)) []uint32 {
	var found []uint32
	for next := []uint32{by}; len(next) > 0; next = next[1:] {
		since, ok := began(next[0])
		if !ok && next[0] != by {
			continue
		}
		// The one stopped is ours, and its number no other's while it is
		// not waited for: when it cannot be asked, all that say it
		// started them are taken at their word, since is 0.
		for _, pid := range of[next[0]] {
			if pid == by || slices.Contains(found, pid) {
				continue
			}
			if at, asked := began(pid); !ok || asked && at >= since {
				found = append(found, pid)
				next = append(next, pid)
			}
		}
	}
	return found
}
