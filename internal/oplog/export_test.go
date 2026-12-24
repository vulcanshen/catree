package oplog

import "os"

// WriteWith has the files a discard leaves written by write, until the
// function it returns is called.
func WriteWith(write func(string, []byte, os.FileMode) error) (back func()) {
	was := writeFile
	writeFile = write
	return func() { writeFile = was }
}
