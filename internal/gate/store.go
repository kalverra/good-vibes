package gate

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/kalverra/good-vibes/internal/fsx"
)

// Record is one passing check the gate can reuse. A record never describes a
// failure, so a flaky failure always runs again.
type Record struct {
	// Check is the configured check's name.
	Check string `json:"check"`
	// Command is the command the pass ran.
	Command string `json:"command"`
	// DurationMS is how long the original run took.
	DurationMS int64 `json:"duration_ms"`
	// Source says who ran the check, such as "gate" or "agent".
	Source string `json:"source,omitempty"`
	// FinishedAt is when the pass finished, in RFC 3339.
	FinishedAt string `json:"finished_at,omitempty"`
	// Output is the tail of the passing run's output.
	Output string `json:"output,omitempty"`
	// Changed are the sorted paths a fixing check's original run wrote or
	// deleted. An ordinary check leaves it empty.
	Changed []string `json:"changed,omitempty"`
}

// Store keeps passing check results so a gate on an unchanged tree can reuse
// them. A nil store turns reuse off.
type Store interface {
	Lookup(key string) (Record, bool)
	Record(key string, rec Record) error
}

// MemoryStore keeps passing results for one process. The final gate uses it so
// a pass earned by a fresh run answers the next attempt without touching disk;
// a new process starts empty, which makes a resume prove every opted-in check
// fresh again. It is safe for concurrent use by parallel checks.
type MemoryStore struct {
	mu      sync.Mutex
	records map[string]Record
}

// NewMemoryStore returns an empty in-process store.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{records: map[string]Record{}}
}

// Lookup returns one record, or a miss.
func (s *MemoryStore) Lookup(key string) (Record, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	record, ok := s.records[key]
	return record, ok
}

// Record keeps one passing check's result.
func (s *MemoryStore) Record(key string, record Record) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.records == nil {
		s.records = map[string]Record{}
	}
	s.records[key] = record
	return nil
}

// FileStore keeps one JSON record per key under Dir. Each record is written
// atomically, so parallel checks and an agent-run command never see or leave a
// partial file.
type FileStore struct {
	Dir string
}

// NewFileStore returns a store rooted at one run's check folder.
func NewFileStore(dir string) *FileStore {
	return &FileStore{Dir: dir}
}

// Lookup reads one record. A missing or unreadable file is a miss, because a
// pass the gate cannot read is a pass it cannot trust.
func (s *FileStore) Lookup(key string) (Record, bool) {
	path, err := s.path(key)
	if err != nil {
		return Record{}, false
	}
	content, err := os.ReadFile(path) //nolint:gosec // path is a validated key under Dir
	if err != nil {
		return Record{}, false
	}
	var record Record
	if err := json.Unmarshal(content, &record); err != nil {
		return Record{}, false
	}
	return record, true
}

// Record writes one passing check's result.
func (s *FileStore) Record(key string, record Record) error {
	path, err := s.path(key)
	if err != nil {
		return err
	}
	content, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return fmt.Errorf("encode check record: %w", err)
	}
	content = append(content, '\n')
	if err := fsx.WriteFileAtomic(path, content); err != nil {
		return fmt.Errorf("write check record: %w", err)
	}
	return nil
}

// path turns one key into a record file. Keys are always hex digests, so a
// hand-written file cannot escape the store folder.
func (s *FileStore) path(key string) (string, error) {
	if !isDigest(key) {
		return "", fmt.Errorf("invalid check key %q", key)
	}
	return filepath.Join(s.Dir, key+".json"), nil
}

// isDigest reports whether key is a lowercase hex SHA-256 digest.
func isDigest(key string) bool {
	if len(key) != 64 {
		return false
	}
	for _, char := range key {
		if (char < '0' || char > '9') && (char < 'a' || char > 'f') {
			return false
		}
	}
	return true
}
