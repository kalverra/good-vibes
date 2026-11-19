package docs_test

import (
	"testing"

	"github.com/kalverra/good-vibes/internal/docs"
)

func TestScanForPaths(t *testing.T) {
	t.Parallel()

	livingDir := &docs.Doc{
		Rel: "docs/concepts/living-docs.md",
		Meta: docs.FrontMatter{
			ID:      "living-docs",
			Title:   "Living docs",
			Type:    "concept",
			Summary: "Living docs summary.",
			Covers:  []string{"internal/docs"},
		},
	}
	livingFile := &docs.Doc{
		Rel: "docs/reference/lint.md",
		Meta: docs.FrontMatter{
			ID:      "lint-ref",
			Title:   "Lint reference",
			Type:    "reference",
			Summary: "Lint summary.",
			Covers:  []string{"internal/docs/lint.go"},
		},
	}
	otherDoc := &docs.Doc{
		Rel: "docs/concepts/config.md",
		Meta: docs.FrontMatter{
			ID:      "config",
			Title:   "Config",
			Type:    "concept",
			Summary: "Config summary.",
			Covers:  []string{"internal/config"},
		},
	}
	adrDirectAndRelated := &docs.Doc{
		Rel: "docs/decisions/adr-direct.md",
		Meta: docs.FrontMatter{
			ID:      "adr-direct",
			Title:   "Direct ADR",
			Type:    "decision",
			Summary: "Direct ADR summary.",
			Touched: []string{"internal/docs"},
			Related: []string{"living-docs"},
		},
	}
	adrTransitive := &docs.Doc{
		Rel: "docs/decisions/adr-transitive.md",
		Meta: docs.FrontMatter{
			ID:      "adr-transitive",
			Title:   "Transitive ADR",
			Type:    "decision",
			Summary: "Transitive ADR summary.",
			Touched: []string{"internal/old-docs"},
			Related: []string{"living-docs"},
		},
	}
	adrUnrelated := &docs.Doc{
		Rel: "docs/decisions/adr-unrelated.md",
		Meta: docs.FrontMatter{
			ID:      "adr-unrelated",
			Title:   "Unrelated ADR",
			Type:    "decision",
			Summary: "Unrelated ADR summary.",
			Touched: []string{"internal/config"},
			Related: []string{"config"},
		},
	}
	noFM := &docs.Doc{
		Rel:           "README.md",
		NoFrontMatter: true,
	}

	scan := docs.Scan{
		Docs: []*docs.Doc{
			adrUnrelated,
			adrTransitive,
			adrDirectAndRelated,
			otherDoc,
			livingFile,
			livingDir,
			noFM,
		},
	}

	t.Run("querying a file hits dir covers, file covers, direct touched, and transitive related", func(t *testing.T) {
		t.Parallel()
		got := scan.ForPaths([]string{"internal/docs/lint.go"})
		if len(got.Living) != 2 {
			t.Fatalf("got %d living docs, want 2: %+v", len(got.Living), got.Living)
		}
		if got.Living[0].Doc.Meta.ID != "living-docs" || got.Living[0].Match != "covers internal/docs" {
			t.Errorf(
				"living[0] = (%s, %s), want (living-docs, covers internal/docs)",
				got.Living[0].Doc.Meta.ID,
				got.Living[0].Match,
			)
		}
		if got.Living[1].Doc.Meta.ID != "lint-ref" || got.Living[1].Match != "covers internal/docs/lint.go" {
			t.Errorf(
				"living[1] = (%s, %s), want (lint-ref, covers internal/docs/lint.go)",
				got.Living[1].Doc.Meta.ID,
				got.Living[1].Match,
			)
		}
		if len(got.Decisions) != 2 {
			t.Fatalf("got %d decisions, want 2: %+v", len(got.Decisions), got.Decisions)
		}
		if got.Decisions[0].Doc.Meta.ID != "adr-direct" || got.Decisions[0].Match != "touched internal/docs" {
			t.Errorf(
				"decisions[0] = (%s, %s), want (adr-direct, touched internal/docs)",
				got.Decisions[0].Doc.Meta.ID,
				got.Decisions[0].Match,
			)
		}
		if got.Decisions[1].Doc.Meta.ID != "adr-transitive" || got.Decisions[1].Match != "related living-docs" {
			t.Errorf(
				"decisions[1] = (%s, %s), want (adr-transitive, related living-docs)",
				got.Decisions[1].Doc.Meta.ID,
				got.Decisions[1].Match,
			)
		}
	})

	t.Run("querying a directory hits file covers", func(t *testing.T) {
		t.Parallel()
		got := scan.ForPaths([]string{"internal/docs"})
		if len(got.Living) != 2 {
			t.Fatalf("got %d living docs, want 2: %+v", len(got.Living), got.Living)
		}
	})

	t.Run("empty or unmatched paths return empty result", func(t *testing.T) {
		t.Parallel()
		if got := scan.ForPaths(nil); len(got.Living) != 0 || len(got.Decisions) != 0 {
			t.Fatalf("expected empty result for nil, got %+v", got)
		}
		if got := scan.ForPaths([]string{"internal/unknown"}); len(got.Living) != 0 || len(got.Decisions) != 0 {
			t.Fatalf("expected empty result for unknown path, got %+v", got)
		}
	})
}
