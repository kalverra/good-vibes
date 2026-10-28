package docs

import (
	"fmt"
	"time"
)

// LastChangeFunc reports the newest commit date for project-relative paths. ok
// is false when none of the paths has a commit.
type LastChangeFunc func(paths []string) (date time.Time, ok bool, err error)

// Stale reports docs whose sources changed after last_verified. Problems are
// warnings: a stale doc is a prompt to re-read it, not a broken build.
func (s Scan) Stale(lastChange LastChangeFunc) []Finding {
	if lastChange == nil {
		return nil
	}
	findings := make([]Finding, 0)
	for _, doc := range s.Docs {
		if doc.Meta.LastVerified == "" || len(doc.Meta.Sources) == 0 {
			continue
		}
		verified, err := time.Parse(DateLayout, doc.Meta.LastVerified)
		if err != nil {
			continue // lint reports the bad date
		}
		files := sourceFiles(s.ProjectDir, doc.Meta.Sources)
		if len(files) == 0 {
			continue // lint reports sources that match nothing
		}
		changed, ok, err := lastChange(files)
		if err != nil {
			findings = append(findings, Finding{
				Path:     doc.Path,
				Rel:      doc.Rel,
				Rule:     "stale",
				Severity: SeverityWarn,
				Message:  fmt.Sprintf("could not read git history: %v", err),
			})
			continue
		}
		if !ok || !changed.After(verified) {
			continue
		}
		findings = append(findings, Finding{
			Path:     doc.Path,
			Rel:      doc.Rel,
			Rule:     "stale",
			Severity: SeverityWarn,
			Message: fmt.Sprintf(
				"sources changed on %s, after last_verified %s",
				changed.Format(DateLayout),
				doc.Meta.LastVerified,
			),
		})
	}
	return findings
}
