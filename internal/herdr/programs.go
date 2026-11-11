package herdr

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// programName is the programs.json key for good-vibes.
const programName = "good-vibes"

// programEntryJSON is the entry setup merges into programs.json. The icon path
// is relative to the app home, like every other programs.json icon.
const programEntryJSON = `{"name":"` + programName + `","icon":"mods/` + ModName + `/icon.svg","tint":true,"match":["` + programName + `"]}`

// AppHome returns the Herdr desktop app's home folder.
func AppHome() (string, error) {
	if root := os.Getenv("HERDR_APP_HOME"); root != "" {
		return root, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find home directory: %w", err)
	}
	return filepath.Join(home, ".config", "herdr-app"), nil
}

// ProgramsPath returns the app's programs.json path.
func ProgramsPath() (string, error) {
	home, err := AppHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "programs.json"), nil
}

// MergePrograms adds or replaces only the good-vibes entry in programs.json,
// keeping every other key. It creates the file when it is missing. A file that
// is not valid JSON is left alone and reported as a warning, so setup can
// still succeed.
func MergePrograms() (string, error) {
	path, err := ProgramsPath()
	if err != nil {
		return "", err
	}
	return mergePrograms(path)
}

// RemovePrograms deletes only the good-vibes entry from programs.json. A
// missing file or entry is not an error. A file that is not valid JSON is left
// alone and reported as a warning.
func RemovePrograms() (string, error) {
	path, err := ProgramsPath()
	if err != nil {
		return "", err
	}
	return removePrograms(path)
}

func mergePrograms(path string) (string, error) {
	doc, exists, warning, err := readPrograms(path)
	if err != nil || warning != "" {
		return warning, err
	}
	if !exists {
		doc = map[string]json.RawMessage{}
	}
	programs, warning := programsOf(path, doc)
	if warning != "" {
		return warning, nil
	}
	programs[programName] = json.RawMessage(programEntryJSON)
	return "", writePrograms(path, doc, programs)
}

func removePrograms(path string) (string, error) {
	doc, exists, warning, err := readPrograms(path)
	if err != nil || warning != "" {
		return warning, err
	}
	if !exists {
		return "", nil
	}
	programs, warning := programsOf(path, doc)
	if warning != "" {
		return warning, nil
	}
	if _, ok := programs[programName]; !ok {
		return "", nil
	}
	delete(programs, programName)
	return "", writePrograms(path, doc, programs)
}

// readPrograms reads programs.json. A missing file reports exists=false. A
// file this package cannot treat as a JSON object is left untouched and
// reported as a warning.
func readPrograms(path string) (map[string]json.RawMessage, bool, string, error) {
	data, err := os.ReadFile(path) //nolint:gosec // path from AppHome
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, false, "", nil
		}
		return nil, false, "", fmt.Errorf("read programs file: %w", err)
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(data, &doc); err != nil || doc == nil {
		// A file we cannot read as an object is a warning, not a failure:
		// setup still installs the mod and leaves the person's file alone.
		return nil, true, path + " is not valid JSON; left it alone", nil //nolint:nilerr // reported as a warning
	}
	return doc, true, "", nil
}

// programsOf decodes the programs object from the top-level document. A
// missing or null value is an empty table. Any other shape is left alone.
func programsOf(path string, doc map[string]json.RawMessage) (map[string]json.RawMessage, string) {
	raw, ok := doc["programs"]
	if !ok || len(bytes.TrimSpace(raw)) == 0 {
		return map[string]json.RawMessage{}, ""
	}
	var programs map[string]json.RawMessage
	if err := json.Unmarshal(raw, &programs); err != nil {
		return nil, path + " has an unexpected programs value; left it alone"
	}
	if programs == nil {
		return map[string]json.RawMessage{}, ""
	}
	return programs, ""
}

// writePrograms writes the document with programs replaced by the given table.
func writePrograms(path string, doc, programs map[string]json.RawMessage) error {
	encoded, err := json.Marshal(programs)
	if err != nil {
		return fmt.Errorf("encode programs: %w", err)
	}
	doc["programs"] = encoded
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return fmt.Errorf("encode programs file: %w", err)
	}
	data = append(data, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return fmt.Errorf("create app folder: %w", err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("write programs file: %w", err)
	}
	return nil
}
