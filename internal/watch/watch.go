// Package watch renders a read-only frame of one run view and its log tail.
// It never changes a run.
package watch

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// defaultTail is how many log lines a tail keeps when none is requested.
const defaultTail = 12

// Tail is the newest transcript in a run folder and its last lines.
type Tail struct {
	Name  string
	Lines []string
}

// LoadTail reads the tail of the newest transcript in the run folder. A
// missing or unreadable log leaves the tail empty.
func LoadTail(runDir string, lines int) Tail {
	if lines <= 0 {
		lines = defaultTail
	}
	name, path := newestLog(runDir)
	if path == "" {
		return Tail{}
	}
	content, err := os.ReadFile(path) //nolint:gosec // path is inside the run folder
	if err != nil {
		return Tail{Name: name}
	}
	all := strings.Split(strings.TrimRight(string(content), "\n"), "\n")
	if len(all) > lines {
		all = all[len(all)-lines:]
	}
	if len(all) == 1 && all[0] == "" {
		return Tail{Name: name}
	}
	return Tail{Name: name, Lines: all}
}

// newestLog returns the name and path of the newest transcript in dir. It reads
// only the top level; a missing folder has no log.
func newestLog(dir string) (string, string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", ""
	}
	type candidate struct {
		name    string
		path    string
		modTime time.Time
	}
	var found []candidate
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".log") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		found = append(found, candidate{
			name:    entry.Name(),
			path:    filepath.Join(dir, entry.Name()),
			modTime: info.ModTime(),
		})
	}
	if len(found) == 0 {
		return "", ""
	}
	sort.Slice(found, func(i, j int) bool {
		if found[i].modTime.Equal(found[j].modTime) {
			return found[i].name > found[j].name
		}
		return found[i].modTime.After(found[j].modTime)
	})
	return found[0].name, found[0].path
}
