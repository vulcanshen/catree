//go:build e2e

package main

// Built with the tag e2e, the app listens on the socket MYGO_AUTOMATION
// names, through which its real window is driven for tests: read as
// what a screen reader is told, pressed, typed in and pictured. Not in
// what is released.
import (
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
	_ "github.com/egoist/mygo/plugins/automation"
)

// The sign-ins and keys of a build made for tests are files under
// CATREE_DATA, which a test writes and reads: the system's passwords, and
// with them the user's own sign-ins, are never asked for. Without
// CATREE_DATA it keeps none.
func init() { secrets = fileSecrets{} }

type fileSecrets struct{}

func (fileSecrets) at(name string) (string, bool) {
	dir := os.Getenv("CATREE_DATA")
	return filepath.Join(dir, "secrets", name), dir != ""
}

func (f fileSecrets) Get(name string) ([]byte, error) {
	at, ok := f.at(name)
	if !ok {
		return nil, mygo.ErrSecretNotFound
	}
	data, err := os.ReadFile(at)
	if err != nil {
		return nil, mygo.ErrSecretNotFound
	}
	return data, nil
}

func (f fileSecrets) Set(name string, value []byte) error {
	at, ok := f.at(name)
	if !ok {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(at), 0o700); err != nil {
		return err
	}
	return os.WriteFile(at, value, 0o600)
}

func (f fileSecrets) Delete(name string) error {
	if at, ok := f.at(name); ok {
		os.Remove(at)
	}
	return nil
}
