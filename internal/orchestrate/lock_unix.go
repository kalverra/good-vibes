//go:build unix

package orchestrate

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/kalverra/good-vibes/internal/fsx"
)

// Lock takes an exclusive claim on a change. It fails with ErrLocked when
// another live process holds one, and names that owner. The claim ends at
// Release or when the process exits. The file stays after release so the next
// owner can truncate it in place; removing it would let two processes lock two
// different files at the same path.
func (s *Store) Lock(slug string) (*Lock, error) {
	if err := validateSlug(slug); err != nil {
		return nil, err
	}
	if err := fsx.MkdirAll(s.Root); err != nil {
		return nil, fmt.Errorf("create runs folder: %w", err)
	}
	path := filepath.Join(s.Root, slug+".lock")
	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o644) //nolint:gosec // path is inside the runs folder
	if err != nil {
		return nil, fmt.Errorf("open run lock: %w", err)
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		owner := readOwner(file)
		_ = file.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, lockedError(slug, owner)
		}
		return nil, fmt.Errorf("lock change %q: %w", slug, err)
	}
	owner := LockOwner{
		PID:     os.Getpid(),
		Host:    hostname(),
		Started: s.now().UTC().Format(time.RFC3339),
	}
	if err := writeOwner(file, owner); err != nil {
		_ = file.Close()
		return nil, err
	}
	return &Lock{file: file}, nil
}

// Release drops the claim. It unlocks before closing so the claim is gone as
// soon as Release returns; a close alone left it held in a parallel test run on
// macOS. Calling it twice is safe.
func (l *Lock) Release() error {
	if l == nil || l.file == nil {
		return nil
	}
	file := l.file
	l.file = nil
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_UN); err != nil {
		_ = file.Close()
		return fmt.Errorf("unlock run lock: %w", err)
	}
	return file.Close()
}

// readOwner reads the claim contents without disturbing the file offset.
func readOwner(file *os.File) LockOwner {
	var owner LockOwner
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return owner
	}
	content, err := io.ReadAll(file)
	if err != nil {
		return owner
	}
	_ = json.Unmarshal(content, &owner)
	return owner
}

// writeOwner replaces the claim contents in place. A rename would break the
// flock, which belongs to the open file, not to the path.
func writeOwner(file *os.File, owner LockOwner) error {
	content, err := json.Marshal(owner)
	if err != nil {
		return fmt.Errorf("encode run lock: %w", err)
	}
	content = append(content, '\n')
	if err := file.Truncate(0); err != nil {
		return fmt.Errorf("truncate run lock: %w", err)
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return fmt.Errorf("seek run lock: %w", err)
	}
	if _, err := file.Write(content); err != nil {
		return fmt.Errorf("write run lock: %w", err)
	}
	return nil
}

// lockedError explains who holds a change's claim.
func lockedError(slug string, owner LockOwner) error {
	if owner.PID == 0 {
		return fmt.Errorf(
			"%w: change %q is driven by another good-vibes process",
			ErrLocked,
			slug,
		)
	}
	host := owner.Host
	if host == "" {
		host = "this host"
	}
	return fmt.Errorf(
		"%w: change %q is driven by pid %d on %s since %s; wait for it to finish",
		ErrLocked,
		slug,
		owner.PID,
		host,
		owner.Started,
	)
}

// hostname returns this machine's name for the claim message.
func hostname() string {
	name, err := os.Hostname()
	if err != nil {
		return ""
	}
	return name
}
