package cli

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/docs"
	"github.com/kalverra/good-vibes/internal/gitx"
	"github.com/kalverra/good-vibes/internal/templates"
)

func (c *command) docsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "docs",
		Short: "Work with living docs",
	}
	cmd.AddCommand(
		c.docsListCmd(),
		c.docsGetCmd(),
		c.docsLintCmd(),
		c.docsIndexCmd(),
		c.docsStaleCmd(),
		c.docsTemplateCmd(),
	)
	return cmd
}

// docsTree loads config and builds the docs tree for the project.
func (c *command) docsTree() (*docs.Tree, config.Loaded, string, error) {
	loaded, dir, err := c.load()
	if err != nil {
		return nil, config.Loaded{}, "", err
	}
	return docs.NewTree(dir, loaded.Config.Docs), loaded, dir, nil
}

func (c *command) docsListCmd() *cobra.Command {
	var typeName string
	var tag string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List docs with their id, path, and summary",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			tree, _, _, err := c.docsTree()
			if err != nil {
				return err
			}
			scan, err := tree.Scan()
			if err != nil {
				return err
			}
			for _, broken := range scan.Broken {
				writef(c.app.Stderr, "warning: %s: %v\n", broken.Rel, broken.Err)
			}
			listed := make([]*docs.Doc, 0, len(scan.Docs))
			for _, doc := range scan.Docs {
				if typeName != "" && doc.Meta.Type != typeName {
					continue
				}
				if tag != "" && !slices.Contains(doc.Meta.Tags, tag) {
					continue
				}
				listed = append(listed, doc)
			}
			if len(listed) == 0 {
				writef(c.app.Stdout, "no docs\n")
				return nil
			}
			w := tabwriter.NewWriter(c.app.Stdout, 0, 0, 2, ' ', 0)
			writef(w, "ID\tPATH\tSUMMARY\n")
			for _, doc := range listed {
				writef(w, "%s\t%s\t%s\n", doc.Meta.ID, doc.Rel, doc.Meta.Summary)
			}
			return w.Flush()
		},
	}
	cmd.Flags().StringVar(&typeName, "type", "", "only docs of this type")
	cmd.Flags().StringVar(&tag, "tag", "", "only docs with this tag")
	return cmd
}

func (c *command) docsGetCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "get <id>[#heading]",
		Short: "Print one doc, or one section of it",
		Long: "Prints the doc body without its front matter. Add #heading to print a\n" +
			"single section. Matching ignores heading case.",
		Args: cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			tree, _, _, err := c.docsTree()
			if err != nil {
				return err
			}
			scan, err := tree.Scan()
			if err != nil {
				return err
			}
			id, heading, _ := strings.Cut(args[0], "#")
			doc, err := scan.Find(id)
			if err != nil {
				return err
			}
			if heading == "" {
				writeText(c.app.Stdout, doc.Body)
				return nil
			}
			section, ok := doc.Section(heading)
			if !ok {
				return fmt.Errorf("%s has no %q section", doc.Rel, heading)
			}
			writeText(c.app.Stdout, section)
			return nil
		},
	}
}

func (c *command) docsLintCmd() *cobra.Command {
	var all bool
	cmd := &cobra.Command{
		Use:   "lint",
		Short: "Check doc front matter, types, sections, and sources",
		Long: "Changed docs must pass. Docs this change did not touch are only warnings by\n" +
			"default. Changed files come from git; --all checks every doc as changed.",
		Args: cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			tree, loaded, dir, err := c.docsTree()
			if err != nil {
				return err
			}
			scan, err := tree.Scan()
			if err != nil {
				return err
			}
			changed, err := c.changedDocs(scan, dir, all)
			if err != nil {
				return err
			}
			findings := scan.Lint(loaded.Config.Docs, docs.LintOptions{Changed: changed})
			return c.printDocFindings(dir, findings)
		},
	}
	cmd.Flags().BoolVar(&all, "all", false, "treat every doc as changed, for CI")
	return cmd
}

// changedDocs returns the paths to check as changed.
func (c *command) changedDocs(scan docs.Scan, dir string, all bool) (map[string]bool, error) {
	if all {
		changed := make(map[string]bool, len(scan.Docs)+len(scan.Broken))
		for _, doc := range scan.Docs {
			changed[doc.Rel] = true
		}
		for _, broken := range scan.Broken {
			changed[broken.Rel] = true
		}
		return changed, nil
	}
	repo := gitx.New(dir)
	if !repo.IsRepo() {
		return nil, nil
	}
	return repo.ChangedFiles()
}

// printDocFindings reports findings and fails on errors.
func (c *command) printDocFindings(dir string, findings []docs.Finding) error {
	if len(findings) == 0 {
		writef(c.app.Stdout, "ok\n")
		return nil
	}
	errorsFound, warnings := 0, 0
	for _, finding := range findings {
		if finding.Severity == docs.SeverityError {
			errorsFound++
		} else {
			warnings++
		}
		writef(c.app.Stdout, "%s: %s: %s: %s\n",
			relative(dir, finding.Path), finding.Severity, finding.Rule, finding.Message)
	}
	writef(c.app.Stdout, "%d error(s), %d warning(s)\n", errorsFound, warnings)
	if errorsFound > 0 {
		return ErrFindings
	}
	return nil
}

func (c *command) docsIndexCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "index",
		Short: "Write llms.txt and, if configured, the site nav",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			tree, loaded, dir, err := c.docsTree()
			if err != nil {
				return err
			}
			written, err := tree.WriteIndex(filepath.Base(dir), loaded.Config.Docs.Nav)
			if err != nil {
				return err
			}
			for _, path := range written {
				writef(c.app.Stdout, "wrote %s\n", path)
			}
			return nil
		},
	}
}

func (c *command) docsStaleCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "stale",
		Short: "Warn about docs whose sources changed after last_verified",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			tree, _, dir, err := c.docsTree()
			if err != nil {
				return err
			}
			repo := gitx.New(dir)
			if !repo.IsRepo() {
				writef(c.app.Stdout, "not a git repository; nothing to check\n")
				return nil
			}
			scan, err := tree.Scan()
			if err != nil {
				return err
			}
			findings := scan.Stale(repo.LastChangeDate)
			if len(findings) == 0 {
				writef(c.app.Stdout, "docs are fresh\n")
				return nil
			}
			for _, finding := range findings {
				writef(c.app.Stdout, "%s: %s: %s\n", relative(dir, finding.Path), finding.Rule, finding.Message)
			}
			return nil
		},
	}
}

func (c *command) docsTemplateCmd() *cobra.Command {
	var id string
	var title string
	cmd := &cobra.Command{
		Use:   "template <type>",
		Short: "Print a starter doc for a type",
		Long: "Prints the configured template with front matter filled, ready to save\n" +
			"under the type's folder.",
		Args: cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			loaded, _, err := c.load()
			if err != nil {
				return err
			}
			typeName := args[0]
			docType, ok := loaded.Config.Docs.Types[typeName]
			if !ok {
				return fmt.Errorf(
					"unknown doc type %q; configured types: %s",
					typeName,
					docTypeList(loaded.Config.Docs),
				)
			}
			if docType.Template == "" {
				return fmt.Errorf("doc type %q has no template; set docs.types.%s.template", typeName, typeName)
			}
			if id == "" {
				return errors.New("--id is required")
			}
			if title == "" {
				title = titleFromSlug(id)
			}
			content, err := templates.Render(templates.DocFile(docType.Template), templates.Data{
				ID:    id,
				Title: title,
				Type:  typeName,
				Date:  c.app.Now().Format(docs.DateLayout),
			})
			if err != nil {
				return err
			}
			writeText(c.app.Stdout, string(content))
			return nil
		},
	}
	cmd.Flags().StringVar(&id, "id", "", "doc id (required)")
	cmd.Flags().StringVar(&title, "title", "", "doc title (default: derived from the id)")
	return cmd
}

// docTypeList lists configured doc types for error messages.
func docTypeList(cfg config.DocsConfig) string {
	names := make([]string, 0, len(cfg.Types))
	for name := range cfg.Types {
		names = append(names, name)
	}
	slices.Sort(names)
	if len(names) == 0 {
		return "none"
	}
	return strings.Join(names, ", ")
}

// writeText writes text and guarantees a trailing newline.
func writeText(w io.Writer, text string) {
	if !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	writef(w, "%s", text)
}
