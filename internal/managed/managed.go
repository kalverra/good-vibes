// Package managed owns the copies good-vibes writes into a project: the repo
// skills under .agents/skills and the managed block in AGENTS.md. Each copy
// carries an inline stamp so a repo can tell which binary wrote its text.
package managed

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"golang.org/x/mod/semver"

	"github.com/kalverra/good-vibes/internal/frontmatter"
	"github.com/kalverra/good-vibes/internal/templates"
)

// Kind tells one managed copy apart from another.
type Kind int

const (
	// KindSkill is a repo skill at .agents/skills/gv-<step>/SKILL.md.
	KindSkill Kind = iota
	// KindAgentsBlock is the block init owns in AGENTS.md.
	KindAgentsBlock
)

// Paths and markers shared with the commands that write the copies.
const (
	// AgentsFile is the file that holds the managed instructions block.
	AgentsFile = "AGENTS.md"
	// ClaudeFile is the file Claude Code reads. Its managed block imports
	// AgentsFile instead of repeating the instructions.
	ClaudeFile = "CLAUDE.md"
	// AgentsBlockBegin and AgentsBlockEnd mark the text init owns.
	AgentsBlockBegin = "<!-- good-vibes:begin -->"
	AgentsBlockEnd   = "<!-- good-vibes:end -->"
	// HarnessSkillsRoot is where a copied harness skill lives when the harness
	// cannot link the repo skill folder.
	HarnessSkillsRoot = ".claude/skills"

	skillsRoot = ".agents/skills"
)

// Stamp line shapes. A skill carries a plain comment after its front matter.
// The AGENTS.md block carries the version in its managed notice.
const (
	skillStampPrefix = "<!-- good-vibes "
	stampSuffix      = " -->"
	noticePrefix     = "<!-- Managed by good-vibes"
	noticeSuffix     = ". Edits inside this block are overwritten. -->"
)

// Copy is one file or block good-vibes writes into a repo.
type Copy struct {
	// Path is the project-relative slash path. The AGENTS.md copy names the
	// file; Want holds only the block body.
	Path string
	// Kind says whether Want is a whole skill file or the AGENTS.md block body.
	Kind Kind
	// Want is this binary's rendering, without a stamp.
	Want []byte
}

// Copies lists every copy this binary would write, in name order with the
// AGENTS.md block last. The AGENTS.md block is the block body, not the whole
// file.
func Copies() ([]Copy, error) {
	names := templates.SkillNames()
	copies := make([]Copy, 0, len(names)+1)
	for _, skill := range names {
		content, err := templates.Render(templates.SkillFile(skill), templates.Data{})
		if err != nil {
			return nil, err
		}
		copies = append(copies, Copy{
			Path: path.Join(skillsRoot, templates.SkillName(skill), "SKILL.md"),
			Kind: KindSkill,
			Want: content,
		})
	}
	agents, err := templates.Render(templates.TemplateAgents, templates.Data{})
	if err != nil {
		return nil, err
	}
	copies = append(copies, Copy{
		Path: AgentsFile,
		Kind: KindAgentsBlock,
		Want: bytes.TrimSpace(agents),
	})
	return copies, nil
}

// Stamp returns content with this version's stamp line. A skill gets a comment
// after its front matter; the AGENTS.md block body gets the version in its
// managed notice. An empty version is written as dev.
func Stamp(content []byte, version string) []byte {
	label := versionLabel(version)
	if header, body, ok := frontmatter.Split(content); ok {
		stamped := append([]byte(skillStamp(label)+"\n"), body...)
		return frontmatter.Join(header, stamped)
	}
	notice := agentsNotice(label)
	out := make([]byte, 0, len(notice)+2+len(content))
	out = append(out, notice...)
	out = append(out, '\n', '\n')
	out = append(out, content...)
	return out
}

// WrapBlock wraps a stamped AGENTS.md block body in the markers good-vibes
// owns, with one trailing newline.
func WrapBlock(stamped []byte) []byte {
	out := make([]byte, 0, len(AgentsBlockBegin)+len(stamped)+len(AgentsBlockEnd)+3)
	out = append(out, AgentsBlockBegin...)
	out = append(out, '\n')
	out = append(out, bytes.TrimSpace(stamped)...)
	out = append(out, '\n')
	out = append(out, AgentsBlockEnd...)
	out = append(out, '\n')
	return out
}

// NeedsWrite reports whether an existing copy must be written from this
// binary. An equal body with a stamp is current, so an update leaves it alone;
// an equal body without a stamp gains one, and a differing body is replaced.
func NeedsWrite(existing []byte, entry Copy) bool {
	if !bytes.Equal(Body(existing, entry.Kind), entry.Want) {
		return true
	}
	return StampVersion(existing, entry.Kind) == ""
}

// Body returns a repo copy without its stamp line, ready to compare with Want.
// A copy with no stamp line comes back unchanged.
func Body(content []byte, kind Kind) []byte {
	switch kind {
	case KindSkill:
		return stripSkillStamp(content)
	case KindAgentsBlock:
		return bytes.TrimSpace(stripNotice(content))
	default:
		return content
	}
}

// StampVersion returns the version recorded in a copy's stamp, or "" when the
// copy has none. A legacy AGENTS.md notice without a version returns "".
func StampVersion(content []byte, kind Kind) string {
	return copyStamp(content, kind)
}

// State is where one managed copy stands relative to the running binary.
type State int

const (
	// Absent means the repo has no managed copies of this kind.
	Absent State = iota
	// Current means the body equals this binary's copy.
	Current
	// Missing means some repo copies exist but this one does not.
	Missing
	// Older means the body differs and the copy was written by an older
	// version, or carries no stamp.
	Older
	// Newer means the body differs and the copy was written by a newer version.
	Newer
	// Differs means the body differs and at least one side is not semver.
	Differs
	// Edited means the body differs but the stamp matches this binary.
	Edited
)

// String returns the rule suffix and message name for a state.
func (s State) String() string {
	switch s {
	case Absent:
		return "absent"
	case Current:
		return "current"
	case Missing:
		return "missing"
	case Older:
		return "older"
	case Newer:
		return "newer"
	case Differs:
		return "differs"
	case Edited:
		return "edited"
	default:
		return "unknown"
	}
}

// Result is one copy and the state Inspect found for it.
type Result struct {
	Copy  Copy
	State State
	// Stamp is the version recorded in the repo copy, empty when it has none.
	Stamp string
}

// Report is what Inspect found for every copy this binary ships, plus any
// copied harness skills it inspected.
type Report struct {
	// BinaryVersion is the version used for comparison, normalized for display.
	BinaryVersion string
	// Results holds one entry per inspected copy.
	Results []Result
}

// WithState returns the results in one state.
func (r Report) WithState(state State) []Result {
	var results []Result
	for _, result := range r.Results {
		if result.State == state {
			results = append(results, result)
		}
	}
	return results
}

// HasState reports whether any copy is in the given state.
func (r Report) HasState(state State) bool {
	return len(r.WithState(state)) > 0
}

// IsHarnessPath reports whether a project-relative path is a copied harness
// skill rather than a repo skill.
func IsHarnessPath(name string) bool {
	return strings.HasPrefix(name, HarnessSkillsRoot+"/")
}

// Inspect compares the repo's copies with this binary. It reads the body first,
// so a matching copy is current whatever its stamp says, and reads the stamp
// only to tell an older copy from a newer one. Symlinked harness copies are
// skipped; copied ones are inspected under the same states.
func Inspect(dir, version string) (Report, error) {
	copies, err := Copies()
	if err != nil {
		return Report{}, err
	}
	report := Report{BinaryVersion: versionLabel(version)}
	copiesPresent := hasSkillDirs(dir) || hasAgentsBlock(dir)
	for _, entry := range copies {
		result, ok, err := inspectCopy(dir, entry, version, copiesPresent)
		if err != nil {
			return Report{}, err
		}
		if ok {
			report.Results = append(report.Results, result)
		}
	}
	harness, err := inspectHarness(dir, copies, version)
	if err != nil {
		return Report{}, err
	}
	report.Results = append(report.Results, harness...)
	return report, nil
}

// inspectCopy reads and classifies one repo copy. ok is false when the copy is
// a symlink, which Inspect follows and skips.
func inspectCopy(dir string, entry Copy, version string, copiesPresent bool) (Result, bool, error) {
	full := filepath.Join(dir, filepath.FromSlash(entry.Path))
	info, err := os.Lstat(full)
	if errors.Is(err, fs.ErrNotExist) {
		return Result{Copy: entry, State: missingState(copiesPresent)}, true, nil
	}
	if err != nil {
		return Result{}, false, fmt.Errorf("check %s: %w", entry.Path, err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return Result{}, false, nil
	}
	content, err := os.ReadFile(full) //nolint:gosec // project file
	if err != nil {
		return Result{}, false, fmt.Errorf("read %s: %w", entry.Path, err)
	}
	if entry.Kind == KindAgentsBlock {
		block, ok, err := blockBody(content)
		if err != nil {
			return Result{}, false, fmt.Errorf("%s: %w", entry.Path, err)
		}
		if !ok {
			return Result{Copy: entry, State: missingState(copiesPresent)}, true, nil
		}
		content = block
	}
	return classify(entry, content, version), true, nil
}

// missingState reports Absent before any managed copy exists and Missing once
// the repo has at least one good-vibes skill folder.
func missingState(copiesPresent bool) State {
	if copiesPresent {
		return Missing
	}
	return Absent
}

// blockBody extracts the managed block from AGENTS.md. ok is false when the
// file has no block at all.
func blockBody(content []byte) ([]byte, bool, error) {
	begin := bytes.Index(content, []byte(AgentsBlockBegin))
	end := bytes.Index(content, []byte(AgentsBlockEnd))
	switch {
	case begin >= 0 && end > begin:
		start := begin + len(AgentsBlockBegin)
		return content[start:end], true, nil
	case begin >= 0 || end >= 0:
		return nil, false, errors.New("incomplete good-vibes block: keep both markers or remove both")
	}
	return nil, false, nil
}

// classify compares one repo copy with this binary's copy.
func classify(entry Copy, content []byte, version string) Result {
	stamp := copyStamp(content, entry.Kind)
	if bytes.Equal(Body(content, entry.Kind), entry.Want) {
		return Result{Copy: entry, State: Current, Stamp: stamp}
	}
	if stamp == "" {
		return Result{Copy: entry, State: Older}
	}
	if !isComparable(stamp) || !isComparable(version) {
		return Result{Copy: entry, State: Differs, Stamp: stamp}
	}
	result := Result{Copy: entry, Stamp: stamp}
	switch semver.Compare(versionLabel(stamp), versionLabel(version)) {
	case -1:
		result.State = Older
	case 1:
		result.State = Newer
	default:
		result.State = Edited
	}
	return result
}

// inspectHarness inspects a copied harness skill folder, skipping a symlinked
// root, skill folder, or file. update --harness refreshes these copies.
func inspectHarness(dir string, copies []Copy, version string) ([]Result, error) {
	root := filepath.Join(dir, filepath.FromSlash(HarnessSkillsRoot))
	info, err := os.Lstat(root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("check %s: %w", HarnessSkillsRoot, err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return nil, nil
	}
	var results []Result
	for _, entry := range copies {
		if entry.Kind != KindSkill {
			continue
		}
		name := path.Base(path.Dir(entry.Path))
		skillDir := filepath.Join(root, name)
		dirInfo, err := os.Lstat(skillDir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("check %s: %w", path.Join(HarnessSkillsRoot, name), err)
		}
		if dirInfo.Mode()&os.ModeSymlink != 0 || !dirInfo.IsDir() {
			continue
		}
		file := filepath.Join(skillDir, "SKILL.md")
		fileInfo, err := os.Lstat(file)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("check %s: %w", path.Join(HarnessSkillsRoot, name, "SKILL.md"), err)
		}
		if fileInfo.Mode()&os.ModeSymlink != 0 || !fileInfo.Mode().IsRegular() {
			continue
		}
		content, err := os.ReadFile(file) //nolint:gosec // project file
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", path.Join(HarnessSkillsRoot, name, "SKILL.md"), err)
		}
		harnessCopy := entry
		harnessCopy.Path = path.Join(HarnessSkillsRoot, name, "SKILL.md")
		results = append(results, classify(harnessCopy, content, version))
	}
	return results, nil
}

// hasSkillDirs reports whether the repo has at least one good-vibes skill
// folder.
func hasSkillDirs(dir string) bool {
	entries, err := os.ReadDir(filepath.Join(dir, filepath.FromSlash(skillsRoot)))
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if entry.IsDir() && strings.HasPrefix(entry.Name(), templates.SkillPrefix) {
			return true
		}
	}
	return false
}

// hasAgentsBlock reports whether AGENTS.md holds a complete managed block. A
// repo with no skill folder and no block uses the guide stubs, so its copies
// are absent.
func hasAgentsBlock(dir string) bool {
	content, err := os.ReadFile(filepath.Join(dir, AgentsFile)) //nolint:gosec // project file
	if err != nil {
		return false
	}
	_, ok, err := blockBody(content)
	return err == nil && ok
}

// stripSkillStamp removes one skill stamp line from the body of a file.
func stripSkillStamp(content []byte) []byte {
	header, body, ok := frontmatter.Split(content)
	if !ok {
		return content
	}
	line, rest, found := cutLine(body)
	if !found {
		return content
	}
	if _, ok := skillStampVersion(string(line)); !ok {
		return content
	}
	return frontmatter.Join(header, rest)
}

// stripNotice removes the managed notice line from an AGENTS.md block body.
func stripNotice(content []byte) []byte {
	content = bytes.TrimLeft(content, " \t\r\n")
	line, rest, ok := cutLine(content)
	if !ok {
		return content
	}
	if _, isNotice := noticeVersion(string(line)); !isNotice {
		return content
	}
	return rest
}

// copyStamp returns the version recorded in a repo copy, if any.
func copyStamp(content []byte, kind Kind) string {
	switch kind {
	case KindSkill:
		_, body, ok := frontmatter.Split(content)
		if !ok {
			return ""
		}
		line, _, ok := cutLine(body)
		if !ok {
			return ""
		}
		version, _ := skillStampVersion(string(line))
		return version
	case KindAgentsBlock:
		content = bytes.TrimLeft(content, " \t\r\n")
		line, _, ok := cutLine(content)
		if !ok {
			return ""
		}
		version, _ := noticeVersion(string(line))
		return version
	}
	return ""
}

// skillStampVersion parses a skill stamp comment line.
func skillStampVersion(line string) (string, bool) {
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, skillStampPrefix) || !strings.HasSuffix(line, stampSuffix) {
		return "", false
	}
	return strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(line, skillStampPrefix), stampSuffix)), true
}

// noticeVersion parses an AGENTS.md managed notice line. A notice from an
// older release carries no version and still counts as a notice.
func noticeVersion(line string) (string, bool) {
	line = strings.TrimSpace(line)
	if strings.HasPrefix(line, noticePrefix) && strings.HasSuffix(line, noticeSuffix) {
		version := strings.TrimSuffix(strings.TrimPrefix(line, noticePrefix), noticeSuffix)
		return strings.TrimSpace(version), true
	}
	if strings.HasPrefix(line, "<!-- Managed by ") &&
		strings.Contains(line, "good-vibes") &&
		strings.HasSuffix(line, "-->") {
		return "", true
	}
	return "", false
}

// skillStamp renders one skill stamp line.
func skillStamp(version string) string {
	return skillStampPrefix + version + stampSuffix
}

// agentsNotice renders the managed notice for the AGENTS.md block.
func agentsNotice(version string) string {
	return noticePrefix + " " + version + noticeSuffix
}

// versionLabel normalizes a semver version for display and comparison. A
// release tag keeps its v prefix, and a build Go cannot stamp keeps its text.
func versionLabel(version string) string {
	version = strings.TrimSpace(version)
	if version == "" {
		return "dev"
	}
	canonical := "v" + strings.TrimPrefix(version, "v")
	if semver.IsValid(canonical) {
		return canonical
	}
	return version
}

// isComparable reports whether a version can be ordered with semver.
func isComparable(version string) bool {
	return semver.IsValid(versionLabel(version))
}

// cutLine splits the first line from content. ok is false when content has no
// newline, so a lone line has no rest to keep.
func cutLine(content []byte) (line, rest []byte, ok bool) {
	line, rest, ok = bytes.Cut(content, []byte("\n"))
	if !ok {
		return nil, nil, false
	}
	if len(line) > 0 && line[len(line)-1] == '\r' {
		line = line[:len(line)-1]
	}
	return line, rest, true
}
