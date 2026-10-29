//go:build !unix

package orchestrate

import "fmt"

// Lock is unavailable without flock. Releases target Linux and macOS, which
// build the Unix file; this stub keeps the package compiling elsewhere.
func (s *Store) Lock(slug string) (*Lock, error) {
	return nil, fmt.Errorf("lock change %q: run locks need a Unix-like system", slug)
}

// Release is unused on platforms without a claim, but keeps the type complete.
func (l *Lock) Release() error {
	return nil
}
