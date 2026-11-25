package docs

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/kalverra/good-vibes/internal/fsx"
)

// AreaStatus is the report `docs area` prints: one row per declared area, the
// ADR ids that have no area, and each area an ADR names that config does not
// declare.
type AreaStatus struct {
	Areas      []AreaCount      `json:"areas"`
	Unsorted   []string         `json:"unsorted"`
	Undeclared []UndeclaredArea `json:"undeclared"`
}

// AreaCount is one declared area and its live and replaced ADR counts.
type AreaCount struct {
	Name     string `json:"name"`
	Summary  string `json:"summary"`
	Live     int    `json:"live"`
	Replaced int    `json:"replaced"`
	// OverCap reports that Live passes docs.lint.area_max_live. A zero cap
	// never sets it.
	OverCap bool `json:"over_cap"`
}

// UndeclaredArea is an area name carried by ADRs but absent from docs.areas.
type UndeclaredArea struct {
	Name string   `json:"name"`
	IDs  []string `json:"ids"`
}

// AreaStatus builds the report from the scan. A replaced ADR still counts in
// its area, under Replaced; the live rule is the one the maps and lookup use.
func (s Scan) AreaStatus() AreaStatus {
	replaced := s.ReplacedBy()
	status := AreaStatus{
		Areas:      make([]AreaCount, 0, len(s.Areas)),
		Unsorted:   make([]string, 0),
		Undeclared: make([]UndeclaredArea, 0),
	}
	counts := make(map[string]*AreaCount, len(s.Areas))
	for _, name := range areaNameList(s.Areas) {
		counts[name] = &AreaCount{Name: name, Summary: s.Areas[name].Summary}
	}
	undeclared := make(map[string][]string)
	for _, doc := range s.Docs {
		if doc.NoFrontMatter || doc.Meta.Type != "decision" {
			continue
		}
		name := strings.TrimSpace(doc.Meta.Area)
		switch count, declared := counts[name]; {
		case name == "":
			status.Unsorted = append(status.Unsorted, doc.Meta.ID)
		case declared:
			if len(replaced[doc.Meta.ID]) > 0 {
				count.Replaced++
			} else {
				count.Live++
			}
		default:
			undeclared[name] = append(undeclared[name], doc.Meta.ID)
		}
	}
	for _, name := range areaNameList(s.Areas) {
		count := *counts[name]
		count.OverCap = s.AreaMaxLive > 0 && count.Live > s.AreaMaxLive
		status.Areas = append(status.Areas, count)
	}
	sort.Strings(status.Unsorted)
	for _, name := range areaNameList(undeclared) {
		ids := undeclared[name]
		sort.Strings(ids)
		status.Undeclared = append(status.Undeclared, UndeclaredArea{Name: name, IDs: ids})
	}
	return status
}

// SetArea rewrites the area line on each named decision doc to one declared
// area. It checks the area and every id before writing anything, then returns
// the project-relative paths it changed.
func (s Scan) SetArea(area string, ids []string) ([]string, error) {
	area = strings.TrimSpace(area)
	if err := s.requireDeclaredArea(area); err != nil {
		return nil, err
	}
	docs, err := s.decisionDocs(ids)
	if err != nil {
		return nil, err
	}
	return writeArea(docs, area)
}

// RenameArea rewrites every decision doc whose area is old to the declared new
// area. It merges onto an existing area and writes nothing when old names no
// ADR or the target is not declared.
func (s Scan) RenameArea(old, newArea string) ([]string, error) {
	old = strings.TrimSpace(old)
	newArea = strings.TrimSpace(newArea)
	if old == "" {
		return nil, errors.New("old area name must not be empty")
	}
	if err := s.requireDeclaredArea(newArea); err != nil {
		return nil, err
	}
	if old == newArea {
		return nil, fmt.Errorf("old and new area are both %q", old)
	}
	targets := make([]*Doc, 0)
	for _, doc := range s.Docs {
		if doc.NoFrontMatter || doc.Meta.Type != "decision" {
			continue
		}
		if strings.TrimSpace(doc.Meta.Area) == old {
			targets = append(targets, doc)
		}
	}
	return writeArea(targets, newArea)
}

// requireDeclaredArea rejects an empty or undeclared target area, naming the
// declared ones so the caller knows what to type.
func (s Scan) requireDeclaredArea(area string) error {
	if area == "" {
		return errors.New("area name must not be empty")
	}
	if len(s.Areas) == 0 {
		return errors.New("no areas are declared in docs.areas")
	}
	if _, ok := s.Areas[area]; !ok {
		return fmt.Errorf(
			"area %q is not declared in docs.areas; declared areas: %s",
			area,
			strings.Join(areaNameList(s.Areas), ", "),
		)
	}
	return nil
}

// decisionDocs resolves every id to a decision doc before any file is read or
// written. Duplicate ids collapse, so a repeated argument rewrites one file.
func (s Scan) decisionDocs(ids []string) ([]*Doc, error) {
	seen := make(map[string]bool, len(ids))
	docs := make([]*Doc, 0, len(ids))
	for _, raw := range ids {
		id := strings.TrimSpace(raw)
		if id == "" {
			return nil, errors.New("adr id must not be empty")
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		doc, err := s.Find(id)
		if err != nil {
			return nil, err
		}
		if doc.Meta.Type != "decision" {
			return nil, fmt.Errorf("doc %q is not a decision", id)
		}
		docs = append(docs, doc)
	}
	return docs, nil
}

// writeArea reads every target before writing any, so a read failure leaves the
// tree alone. It rewrites only the area key; every other front matter key and
// the body stay byte for byte.
func writeArea(docs []*Doc, area string) ([]string, error) {
	type update struct {
		doc     *Doc
		content []byte
	}
	updates := make([]update, 0, len(docs))
	for _, doc := range docs {
		content, err := os.ReadFile(doc.Path)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", doc.Rel, err)
		}
		updated := setFrontMatterKey(content, "area", area)
		if bytes.Equal(updated, content) {
			continue
		}
		updates = append(updates, update{doc: doc, content: updated})
	}
	written := make([]string, 0, len(updates))
	for _, update := range updates {
		if err := fsx.WriteFileAtomic(update.doc.Path, update.content); err != nil {
			return written, fmt.Errorf("write %s: %w", update.doc.Rel, err)
		}
		written = append(written, update.doc.Rel)
	}
	return written, nil
}

// areaNameList returns the keys of an area-keyed map in sorted order.
func areaNameList[V any](areas map[string]V) []string {
	names := make([]string, 0, len(areas))
	for name := range areas {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
