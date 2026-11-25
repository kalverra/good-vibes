package analyze

import (
	"os"
	"path/filepath"
	"slices"
	"sort"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/lens"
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
		Checks: inventoryChecks(cfg),
		Lenses: inventoryLenses(projectDir, cfg),
		Guards: []GuardFile{},
	}
	for _, path := range guardFiles {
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
		configured := cfg.Lenses[name]
		entry := InventoryLens{
			Name:     name,
			Title:    configured.Title,
			Stages:   configured.StagesOrDefault(),
			Guidance: configured.Guidance,
		}
		body, err := lens.ReadGuidance(projectDir, configured.Guidance)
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
