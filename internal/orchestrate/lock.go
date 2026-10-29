package orchestrate

import (
	"errors"
	"os"
)

// ErrLocked reports that another live process holds a change's run claim.
var ErrLocked = errors.New("change is locked")

// LockOwner names the process holding a change's claim. A zero PID means the
// claim file could not be read, which happens only for a file the owner has
// not written yet.
type LockOwner struct {
	PID     int    `json:"pid"`
	Host    string `json:"host"`
	Started string `json:"started"`
}

// Lock is one process's claim on a change's run state, the thing that keeps
// two processes from driving one change. The claim also ends when the process
// exits, so a crashed run never leaves it held.
type Lock struct {
	file *os.File
}
