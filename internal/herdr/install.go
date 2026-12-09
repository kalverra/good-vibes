package herdr

import (
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// ModName is the folder Herdr reads the good-vibes mod from.
const ModName = "good-vibes"

// mainFile is written last so the app never reloads a half-written mod.
const mainFile = "main.js"

// recordFile holds the version and per-file hashes of the installed mod. Its
// leading dot keeps the app from reloading when the record changes.
const recordFile = ".gv-install.json"

// checkTimeout bounds herdr-app check, which opens a hidden window. A loaded
// machine (a full test suite, a busy app) can take well over a minute to
// materialize it, so the bound only catches a check that never returns.
const checkTimeout = 90 * time.Second

// isGenerated reports whether the Herdr app or the OS writes a file, so the
// install state should ignore it.
func isGenerated(name string) bool {
	switch name {
	case ".DS_Store", "gpui-kit.d.ts", "herdr.d.ts", "jsconfig.json":
		return true
	}
	return false
}

// modContent embeds the bundled mod. Never run `herdr-app check` on
// internal/herdr/mod itself: it writes herdr.d.ts, gpui-kit.d.ts, and
// jsconfig.json into the folder it checks, and this directive would embed them.
// The `mod` verify check installs into a temp home and checks that copy.
//
//go:embed mod
var modContent embed.FS

// ModState is how the installed mod compares with this binary's copy.
type ModState string

const (
	// StateMissing means no mod folder exists.
	StateMissing ModState = "missing"
	// StateCurrent means the installed files match this binary.
	StateCurrent ModState = "current"
	// StateOutdated means the installed files are an older, unedited copy.
	StateOutdated ModState = "outdated"
	// StateEdited means the installed files differ from the install record.
	StateEdited ModState = "edited"
)

// installRecord is the on-disk record of what Install wrote.
type installRecord struct {
	Version string            `json:"version"`
	Files   map[string]string `json:"files"`
}

// ModDir returns the folder Herdr reads the good-vibes mod from.
func ModDir() (string, error) {
	home, err := AppHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "mods", ModName), nil
}

// Install writes the embedded mod into ModDir and records version and a hash
// of each file. Files on disk that no longer match the record were edited by
// hand, so Install refuses to replace them unless force is set.
func Install(version string, force bool) error {
	dir, err := ModDir()
	if err != nil {
		return err
	}
	return installInto(dir, version, force, writeModFileContent)
}

// modFileWriter writes one mod file. It is a seam for tests.
type modFileWriter func(path string, data []byte) error

// installInto is Install for a known folder and a write seam.
func installInto(dir, version string, force bool, write modFileWriter) error {
	state, err := stateOf(dir)
	if err != nil {
		return err
	}
	if state == StateEdited && !force {
		return fmt.Errorf(
			"the good-vibes mod at %s was edited; rerun with --force to replace it",
			dir,
		)
	}
	previous, _, err := readRecord(dir)
	if err != nil {
		return err
	}
	files, err := embeddedFiles()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("create mod folder: %w", err)
	}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if name == mainFile {
			continue
		}
		if err := writeInto(dir, name, files[name], write); err != nil {
			return err
		}
	}
	if data, ok := files[mainFile]; ok {
		if err := writeInto(dir, mainFile, data, write); err != nil {
			return err
		}
	}
	// Remove files the previous install wrote that this binary no longer
	// ships. Doing it after main.js keeps the old build intact during the
	// reload window.
	if err := removeObsolete(dir, files, previous, force); err != nil {
		return err
	}
	record := installRecord{Version: version, Files: make(map[string]string, len(files))}
	for name, data := range files {
		record.Files[name] = hash(data)
	}
	encoded, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return fmt.Errorf("encode install record: %w", err)
	}
	encoded = append(encoded, '\n')
	if err := write(filepath.Join(dir, recordFile), encoded); err != nil {
		return fmt.Errorf("write install record: %w", err)
	}
	return nil
}

// writeModFileContent writes one file with permissions the app can read.
func writeModFileContent(name string, data []byte) error {
	return os.WriteFile(name, data, 0o600)
}

// writeInto writes one embedded file under dir.
func writeInto(dir, name string, data []byte, write modFileWriter) error {
	target := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
		return fmt.Errorf("create mod folder: %w", err)
	}
	if err := write(target, data); err != nil {
		return fmt.Errorf("write %s: %w", target, err)
	}
	return nil
}

// embeddedFiles reads every file under the embedded mod folder by slash path.
func embeddedFiles() (map[string][]byte, error) {
	files := make(map[string][]byte)
	err := fs.WalkDir(modContent, "mod", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		data, err := modContent.ReadFile(name)
		if err != nil {
			return err
		}
		rel := strings.TrimPrefix(name, "mod/")
		if isGenerated(path.Base(rel)) {
			return nil
		}
		files[rel] = data
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("read embedded mod: %w", err)
	}
	files["feed.js"] = pinConst(files["feed.js"], binaryLine, executablePath())
	renderer, toolPath := rendererPath()
	files["mermaid.js"] = pinConst(files["mermaid.js"], mmdcLine, renderer)
	files["mermaid.js"] = pinConst(files["mermaid.js"], mmdcPathLine, toolPath)
	return files, nil
}

// The marked constant lines setup replaces. Each embedded file keeps the
// default, so an unresolved value leaves the file exactly as shipped.
const (
	// binaryLine names the good-vibes program in feed.js.
	binaryLine = `const BINARY = "good-vibes"; // @good-vibes-binary`
	// mmdcLine names the Mermaid renderer in mermaid.js.
	mmdcLine = `const MMDC = "mmdc"; // @good-vibes-mmdc`
	// mmdcPathLine holds the PATH setup ran with in mermaid.js.
	mmdcPathLine = `const MMDC_PATH = ""; // @good-vibes-mmdc-path`
)

// pinConst replaces one marked constant line with a JSON-quoted value. The line
// itself names the constant, so the marker only has to keep the replacement
// anchored to the declaration setup means to change. An empty value, or one
// JSON cannot quote, leaves the embedded default.
func pinConst(source []byte, line, value string) []byte {
	if value == "" {
		return source
	}
	quoted, err := json.Marshal(value)
	if err != nil {
		return source
	}
	declaration, _, ok := strings.Cut(line, " = ")
	if !ok {
		return source
	}
	pinned := declaration + " = " + string(quoted) + ";"
	return bytes.Replace(source, []byte(line), []byte(pinned), 1)
}

// rendererPath returns mmdc's absolute path and the PATH setup ran with. Both
// are empty when mmdc is not on PATH.
//
// The absolute path alone is not enough: a package-manager launcher often runs
// another runtime, such as node, through PATH. The app does not inherit the
// shell's PATH, so the captured one travels with the renderer.
func rendererPath() (string, string) {
	found, err := exec.LookPath("mmdc")
	if err != nil {
		return "", ""
	}
	if abs, err := filepath.Abs(found); err == nil {
		found = abs
	}
	return found, os.Getenv("PATH")
}

// executablePath is this binary's real path, or "" when it cannot be found.
func executablePath() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if realPath, err := filepath.EvalSymlinks(exe); err == nil {
		return realPath
	}
	return exe
}

// State reports how the installed mod compares with this binary's copy.
func State() (ModState, error) {
	dir, err := ModDir()
	if err != nil {
		return "", err
	}
	return stateOf(dir)
}

// stateOf is State for a known folder.
func stateOf(dir string) (ModState, error) {
	if _, err := os.Stat(dir); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return StateMissing, nil
		}
		return "", fmt.Errorf("stat mod folder: %w", err)
	}
	record, ok, err := readRecord(dir)
	if err != nil {
		return "", err
	}
	if !ok {
		// A folder we did not install, or a damaged record, is not safe to
		// overwrite without --force.
		return StateEdited, nil
	}
	disk, err := diskHashes(dir)
	if err != nil {
		return "", err
	}
	if !maps.Equal(disk, record.Files) {
		return StateEdited, nil
	}
	embedded, err := embeddedFiles()
	if err != nil {
		return "", err
	}
	if len(embedded) != len(record.Files) {
		return StateOutdated, nil
	}
	for name, data := range embedded {
		if record.Files[name] != hash(data) {
			return StateOutdated, nil
		}
	}
	return StateCurrent, nil
}

// readRecord reads the install record. A missing or unreadable record reports
// ok=false so the caller treats the folder as foreign.
func readRecord(dir string) (installRecord, bool, error) {
	data, err := os.ReadFile(filepath.Join(dir, recordFile)) //nolint:gosec // folder from ModDir
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return installRecord{}, false, nil
		}
		return installRecord{}, false, fmt.Errorf("read install record: %w", err)
	}
	var record installRecord
	if err := json.Unmarshal(data, &record); err != nil {
		// A damaged record means we cannot prove the folder is ours.
		return installRecord{}, false, nil //nolint:nilerr // a damaged record is treated as an edited mod
	}
	if len(record.Files) == 0 {
		return installRecord{}, false, nil
	}
	return record, true, nil
}

// removeObsolete deletes files the previous install wrote that this binary no
// longer ships. With force it also deletes unrecorded files, so replacing a
// hand-edited mod leaves the folder matching the new record.
func removeObsolete(dir string, keep map[string][]byte, previous installRecord, force bool) error {
	remove := map[string]bool{}
	for name := range previous.Files {
		if _, ok := keep[name]; !ok {
			remove[name] = true
		}
	}
	if force {
		disk, err := diskHashes(dir)
		if err != nil {
			return err
		}
		for name := range disk {
			if _, ok := keep[name]; !ok {
				remove[name] = true
			}
		}
	}
	for name := range remove {
		rel := filepath.FromSlash(name)
		if !filepath.IsLocal(rel) {
			continue
		}
		target := filepath.Join(dir, rel)
		if err := os.Remove(target); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("remove old mod file %s: %w", target, err)
		}
	}
	return nil
}

// diskHashes hashes every file in the mod folder except the install record and
// files the Herdr app writes.
func diskHashes(dir string) (map[string]string, error) {
	hashes := map[string]string{}
	err := filepath.WalkDir(dir, func(target string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(dir, target)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if rel == recordFile || isGenerated(rel) {
			return nil
		}
		data, err := os.ReadFile(target) //nolint:gosec // folder from ModDir
		if err != nil {
			return err
		}
		hashes[rel] = hash(data)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("read installed mod: %w", err)
	}
	return hashes, nil
}

// hash returns a SHA-256 hex digest.
func hash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// Remove deletes the installed mod. A mod edited by hand is kept unless force
// is set. A missing mod is not an error.
func Remove(force bool) error {
	dir, err := ModDir()
	if err != nil {
		return err
	}
	state, err := stateOf(dir)
	if err != nil {
		return err
	}
	switch state {
	case StateMissing:
		return nil
	case StateEdited:
		if !force {
			return fmt.Errorf(
				"the good-vibes mod at %s was edited; rerun with --force to remove it",
				dir,
			)
		}
	}
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("remove mod folder: %w", err)
	}
	return nil
}

// Check validates the installed mod with herdr-app check. It returns a line to
// print: the checked folder, or a note that the check was skipped because
// herdr-app is not on PATH. A failed check returns the tool's output.
func Check() (string, error) {
	dir, err := ModDir()
	if err != nil {
		return "", err
	}
	if _, err := exec.LookPath("herdr-app"); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return "herdr-app is not on PATH; skipped the mod check", nil
		}
		return "", fmt.Errorf("find herdr-app: %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), checkTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "herdr-app", "check", dir) //nolint:gosec // fixed binary, folder from ModDir
	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output
	if err := cmd.Run(); err != nil {
		text := strings.TrimSpace(output.String())
		if text == "" {
			text = err.Error()
		}
		return "", fmt.Errorf("herdr-app check failed: %s", text)
	}
	return "checked " + dir, nil
}
