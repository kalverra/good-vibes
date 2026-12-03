package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/kalverra/good-vibes/internal/templates"
)

// hookManagerFile is one file a hook manager may use, with the name
// `good-vibes hooks print` takes for it. lefthook accepts two file names.
type hookManagerFile struct {
	manager string
	path    string
}

// hookManagerFiles lists the files update reads for the hook notice.
var hookManagerFiles = []hookManagerFile{
	{manager: templates.HookLefthook, path: "lefthook.yml"},
	{manager: templates.HookLefthook, path: ".lefthook.yml"},
	{manager: templates.HookPreCommit, path: ".pre-commit-config.yaml"},
	{manager: templates.HookHusky, path: ".husky/pre-commit"},
}

// hookNotices names each hook manager file that runs the read-only check but
// not the fix step. It reads only; update never edits a manager file.
func hookNotices(dir string) []string {
	var notices []string
	for _, file := range hookManagerFiles {
		content, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(file.path))) //nolint:gosec // project file
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			continue
		}
		commands := string(content)
		if !strings.Contains(commands, "good-vibes check") ||
			strings.Contains(commands, "good-vibes fix") {
			continue
		}
		notices = append(notices, fmt.Sprintf(
			"%s runs good-vibes check but not good-vibes fix; run good-vibes hooks print %s and merge the new snippet",
			file.path, file.manager,
		))
	}
	return notices
}
