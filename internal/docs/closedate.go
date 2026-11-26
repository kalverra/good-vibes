package docs

import (
	"bytes"
	"fmt"
	"os"
	"strings"

	"github.com/kalverra/good-vibes/internal/fsx"
)

// CloseDate is one decision doc id and the date to write to its closed field.
type CloseDate struct {
	ID   string
	Date string
}

// MissingClosed returns the decision docs that carry no closed date, in scan
// order, so the docs dates command can plan a backfill without touching an ADR
// that already has one.
func (s Scan) MissingClosed() []*Doc {
	missing := make([]*Doc, 0)
	for _, doc := range s.Docs {
		if doc.NoFrontMatter || doc.Meta.Type != "decision" {
			continue
		}
		if strings.TrimSpace(doc.Meta.Closed) != "" {
			continue
		}
		missing = append(missing, doc)
	}
	return missing
}

// SetClosedDates writes each date to its decision doc's closed key and returns
// the project-relative paths it changed. It reads every file before writing
// any, so a read failure leaves the tree alone. A doc that already carries a
// date keeps it, and every other key and the body stay byte for byte.
func (s Scan) SetClosedDates(dates []CloseDate) ([]string, error) {
	type update struct {
		doc     *Doc
		content []byte
	}
	updates := make([]update, 0, len(dates))
	for _, date := range dates {
		date.Date = strings.TrimSpace(date.Date)
		if !validCloseDate(date.Date) {
			return nil, fmt.Errorf("closed date %q for %s is not a YYYY-MM-DD date", date.Date, date.ID)
		}
		doc, err := s.Find(date.ID)
		if err != nil {
			return nil, err
		}
		if doc.Meta.Type != "decision" {
			return nil, fmt.Errorf("doc %q is not a decision", date.ID)
		}
		if strings.TrimSpace(doc.Meta.Closed) != "" {
			continue
		}
		content, err := os.ReadFile(doc.Path)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", doc.Rel, err)
		}
		updated := setFrontMatterKey(content, "closed", date.Date)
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
