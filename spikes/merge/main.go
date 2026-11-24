// Spike 3: a three-pane merge in MyGo's native UI: ours, the base that
// becomes the result, and theirs, aligned and scrolling together, the
// middle editable.
//
//	go run . [lines]
package main

import (
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// sample makes a base of n lines of Go and two versions of it: ours
// changes a line in every 40, theirs one in every 56 and adds two after
// it, so that some changes are one side's alone and some conflict.
func sample(n int) (ours, base, theirs string) {
	var o, b, t strings.Builder
	for i := 0; i < n; i++ {
		line := fmt.Sprintf("\tvalue%d := compute(%d, input) // step %d\n", i, i*7%13, i)
		b.WriteString(line)
		switch {
		case i%40 == 7:
			fmt.Fprintf(&o, "\tvalue%d := computeFast(%d, input) // ours\n", i, i)
		case i%120 == 30: // ours deletes it
		default:
			o.WriteString(line)
		}
		if i%56 == 7 {
			fmt.Fprintf(&t, "\tvalue%d := computeSafe(%d, input) // theirs\n", i, i)
			fmt.Fprintf(&t, "\tcheck(value%d)\n\tlog(value%d)\n", i, i)
		} else {
			t.WriteString(line)
		}
	}
	return o.String(), b.String(), t.String()
}

func main() {
	n := 2000
	if len(os.Args) > 1 {
		n, _ = strconv.Atoi(os.Args[1])
	}
	ours, base, theirs := sample(n)
	m := newMerge(ours, base, theirs, "main.go")
	step, _ := strconv.ParseFloat(os.Getenv("CATREE_AUTOSCROLL"), 64)
	frames := 0
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:  "Catree spike: merge",
			Width:  1500,
			Height: 900,
			Content: ui.View(func(c *ui.Context) {
				// CATREE_AUTOSCROLL=n scrolls n DIPs every frame, for 600
				// frames; MYGO_FRAME_STATS=all logs what they took.
				if step > 0 {
					if frames++; frames > 600 {
						os.Exit(0)
					}
					m.mid.SetScrollY(m.mid.ScrollY() + step)
					c.Invalidate()
				}
				m.view(c)
			}),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
