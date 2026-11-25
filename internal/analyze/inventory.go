package analyze

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/docshape"
	"github.com/kalverra/good-vibes/internal/frontmatter"
)

// lensGuidanceShortBytes bounds the guidance that rides in every reviewer
// prompt. A longer body still loads; the inventory just reports it as long.
const lensGuidanceShortBytes = 1200

// Inventory lists what already guards the repo, so a suggestion does not repeat
// a rule that is already configured.
type Inventory struct {
	Checks []InventoryCheck `json:"checks"`
	Lenses []InventoryLens  `json:"lenses"`
	Guards []GuardFile      `json:"guards"`
}

// InventoryCheck is one configured gate check and the gates that run it.
type InventoryCheck struct {
	Name  string   `json:"name"`
	Run   string   `json:"run"`
	Paths []string `json:"paths,omitempty"`
	Fix   bool     `json:"fix"`
	Gates []string `json:"gates"`
}

// InventoryLens is one configured lens and whether its guidance loaded.
type InventoryLens struct {
	Name          string   `json:"name"`
	Title         string   `json:"title"`
	Stages        []string `json:"stages"`
	Guidance      string   `json:"guidance"`
	GuidanceBytes int      `json:"guidance_bytes"`
	Short         bool     `json:"short"`
	Error         string   `json:"error,omitempty"`
}

// GuardFile is a known guard file and whether the project has it.
type GuardFile struct {
	Path    string `json:"path"`
	Present bool   `json:"present"`
}

// guardFiles are the config and hook files a repo commonly uses to guard rules.
// The list stays short; the agent reads a present file itself when it needs its
// contents.
var guardFiles = []string{
	".golangci.yaml",
	".golangci.yml",
	".pre-commit-config.yaml",
	".husky/pre-commit",
	".husky/pre-push",
	".git/hooks/pre-commit",
	".git/hooks/pre-push",
	"eslint.config.js",
	"eslint.config.mjs",
	"eslint.config.cjs",
	".eslintrc",
	".eslintrc.json",
	".eslintrc.js",
	".eslintrc.yml",
	".eslintrc.yaml",
	"ruff.toml",
	".ruff.toml",
	"rumdl.toml",
	"lefthook.yml",
}

// buildInventory lists the configured checks, the configured lenses, and the
// known guard files. A lens whose guidance fails to load is reported with its
// error; it never stops the digest.
func buildInventory(projectDir string, cfg config.Config) Inventory {
	inventory := Inventory{
		Checks: []InventoryCheck{},
		Lenses: []InventoryLens{},
		Guards: []GuardFile{},
	}
	inventory.Checks = inventoryChecks(cfg)
	inventory.Lenses = inventoryLenses(projectDir, cfg)
	names := make(map[string]bool, len(guardFiles)*2)
	for _, path := range guardFiles {
		if names[path] {
			continue
		}
		names[path] = true
		_, err := os.Stat(filepath.Join(projectDir, path))
		inventory.Guards = append(inventory.Guards, GuardFile{
			Path:    path,
			Present: err == nil,
		})
	}
	sort.Slice(inventory.Guards, func(i, j int) bool {
		return inventory.Guards[i].Path < inventory.Guards[j].Path
	})
	return inventory
}

// inventoryChecks merges the per-turn and final gates by name and command.
func inventoryChecks(cfg config.Config) []InventoryCheck {
	byKey := make(map[string]*InventoryCheck)
	add := func(check config.CheckConfig, gateName string) {
		key := check.Name + "\x00" + check.Run
		entry := byKey[key]
		if entry == nil {
			entry = &InventoryCheck{
				Name:  check.Name,
				Run:   check.Run,
				Paths: append([]string(nil), check.Paths...),
				Fix:   check.Fix,
				Gates: []string{},
			}
			byKey[key] = entry
		}
		if slices.Contains(entry.Gates, gateName) {
			return
		}
		entry.Gates = append(entry.Gates, gateName)
	}
	for _, check := range cfg.Implement.Verify.Checks {
		add(check, "verify")
	}
	for _, check := range cfg.Implement.Final.Verify.Checks {
		add(check, "final")
	}

	checks := make([]InventoryCheck, 0, len(byKey))
	for _, entry := range byKey {
		checks = append(checks, *entry)
	}
	sort.Slice(checks, func(i, j int) bool {
		if checks[i].Name != checks[j].Name {
			return checks[i].Name < checks[j].Name
		}
		return checks[i].Run < checks[j].Run
	})
	return checks
}

// inventoryLenses loads each configured lens's guidance and sorts by name.
func inventoryLenses(projectDir string, cfg config.Config) []InventoryLens {
	names := make([]string, 0, len(cfg.Lenses))
	for name := range cfg.Lenses {
		names = append(names, name)
	}
	sort.Strings(names)

	lenses := make([]InventoryLens, 0, len(names))
	for _, name := range names {
		lens := cfg.Lenses[name]
		entry := InventoryLens{
			Name:     name,
			Title:    lens.Title,
			Stages:   lens.StagesOrDefault(),
			Guidance: lens.Guidance,
		}
		body, err := readInventoryGuidance(projectDir, lens.Guidance)
		if err != nil {
			entry.Error = err.Error()
		} else {
			entry.GuidanceBytes = len(body)
			entry.Short = len(body) <= lensGuidanceShortBytes
		}
		lenses = append(lenses, entry)
	}
	return lenses
}

// readInventoryGuidance reads one guidance file the way the lens loader does,
// but reports the error to the caller instead of stopping the digest.
func readInventoryGuidance(projectDir, guidance string) (string, error) {
	if strings.TrimSpace(guidance) == "" {
		return "", errors.New("guidance path is empty")
	}
	path, err := resolveInventoryPath(projectDir, guidance)
	if err != nil {
		return "", err
	}
	content, err := os.ReadFile(path) //nolint:gosec // the path comes from project config
	if err != nil {
		return "", fmt.Errorf("read guidance %s: %w", guidance, err)
	}
	body := content
	if _, after, ok := frontmatter.Split(content); ok {
		body = after
	}
	text := strings.TrimSpace(string(body))
	switch {
	case text == "":
		return "", fmt.Errorf("guidance %s is empty", guidance)
	case !docshape.FitsInHint(text):
		return "", fmt.Errorf("guidance %s contains %q, which would end the scaffold comment", guidance, "-->")
	}
	return text, nil
}

// resolveInventoryPath turns a guidance path into a filesystem path under the
// home folder, absolute, or the project.
func resolveInventoryPath(projectDir, guidance string) (string, error) {
	if guidance == "~" || strings.HasPrefix(guidance, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("find home folder for %s: %w", guidance, err)
		}
		if guidance == "~" {
			return home, nil
		}
		return filepath.Join(home, strings.TrimPrefix(guidance, "~/")), nil
	}
	if filepath.IsAbs(guidance) {
		return guidance, nil
	}
	return filepath.Join(projectDir, guidance), nil
}
