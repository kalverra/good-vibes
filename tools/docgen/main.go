// Command docgen prints the reference tables in docs/reference from the CLI
// tree and the config schema. It is a repo-only tool: each table it prints
// replaces the body of a region marked in a doc and registered under
// [docs.generated] in good-vibes.toml.
//
//	docgen commands --group setup
//	docgen config-keys
//	docgen names commands
//	docgen sample toml
//	docgen sample sh
//	docgen example ./internal/markdown ExampleCodeSpans
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"go/ast"
	"go/doc"
	"go/parser"
	"go/printer"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/kalverra/good-vibes/internal/cli"
	"github.com/kalverra/good-vibes/internal/config"
)

// defaultsPath is the config file whose comments and defaults the key table
// documents. It is read from the project root, where a generator runs.
const defaultsPath = "internal/config/defaults.toml"

// extraBegin and extraEnd fence the key-table rows in defaults.toml that have
// no uncommented key line of their own.
const (
	extraBegin = "# docgen:keys-begin"
	extraEnd   = "# docgen:keys-end"
)

// tableGroup selects the commands for one doc table. The Changes table covers
// two CLI groups, and Git hooks has no CLI group, so the doc names its tables
// rather than exposing cobra group ids directly.
type tableGroup struct {
	groupIDs []string
	names    []string
	exclude  []string
}

// tomlExample matches a commented-out TOML key. A commented example interrupts
// the prose block above the next key, so the example never becomes that key's
// meaning.
var tomlExample = regexp.MustCompile(`^[A-Za-z0-9_.-]+\s*=`)

// outputComment matches the comment that names an example's expected output.
// go/doc reads it separately, so the rendered body drops it.
var outputComment = regexp.MustCompile(`^(?:Output|Unordered output):`)

// tableGroups maps each doc table name to the CLI commands it lists.
var tableGroups = map[string]tableGroup{
	// hooks shares the setup CLI group but has its own table in the docs.
	"setup":   {groupIDs: []string{"setup"}, exclude: []string{"hooks"}},
	"changes": {groupIDs: []string{"flow", "runs"}},
	"docs":    {groupIDs: []string{"docs"}},
	"hooks":   {names: []string{"hooks"}},
}

// keyRow is one rendered row of the config key table.
type keyRow struct {
	Key     string
	Default string
	Meaning string
}

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout); err != nil {
		if findings, ok := errors.AsType[*findingsError](err); ok {
			fmt.Fprintln(os.Stderr, findings)
		} else {
			fmt.Fprintln(os.Stderr, "docgen:", err)
		}
		os.Exit(1)
	}
}

// findingsError is a sample check that has its own finding lines. main prints
// it without the docgen prefix so a fence check can read each "line N:" line.
type findingsError struct {
	text string
}

func (e *findingsError) Error() string {
	return e.text
}

// run dispatches one generator. Stdout carries the region body and errors go
// to the caller, so a failed run never writes a partial table. Stdin carries a
// sample for the sample command.
func run(args []string, stdin io.Reader, stdout io.Writer) error {
	if len(args) == 0 {
		return errors.New(
			"usage: docgen commands --group <name> | docgen config-keys | " +
				"docgen names <vocabulary> | docgen sample <language> | " +
				"docgen example <dir> <ExampleName>",
		)
	}
	switch args[0] {
	case "commands":
		return runCommands(args[1:], stdout)
	case "config-keys":
		return runConfigKeys(args[1:], stdout)
	case "names":
		return runNames(args[1:], stdout)
	case "sample":
		return runSample(args[1:], stdin)
	case "example":
		return runExample(args[1:], stdout)
	default:
		return fmt.Errorf(
			"unknown generator %q; want commands, config-keys, names, sample, or example",
			args[0],
		)
	}
}

// runSample checks one fenced code sample read from stdin. A check prints no
// output on success and one reason on failure, so a doc fence gets a useful
// finding without running anything.
func runSample(args []string, stdin io.Reader) error {
	if len(args) == 0 {
		return errors.New("usage: docgen sample toml|sh")
	}
	if len(args) > 1 {
		return fmt.Errorf("sample takes one language, got %q", strings.Join(args, " "))
	}
	switch args[0] {
	case "toml":
		return runSampleTOML(stdin)
	case "sh":
		return runSampleSH(stdin)
	default:
		return fmt.Errorf("unknown sample language %q; want toml or sh", args[0])
	}
}

// runSampleTOML loads the sample as one layer over the embedded defaults. Unknown
// keys, wrong types, and validation errors name the setting. A syntax error
// names the sample line, because config.LoadLayer reports the layer's line.
func runSampleTOML(stdin io.Reader) error {
	data, err := io.ReadAll(stdin)
	if err != nil {
		return fmt.Errorf("read sample: %w", err)
	}
	if _, err := config.LoadLayer(data, "sample"); err != nil {
		return &findingsError{text: err.Error()}
	}
	return nil
}

// runExample prints one Go example test as a generated region body: its code in
// a go fence, then the output it expects in a text fence. The example has to
// have an Output comment, because an example without one compiles under go test
// but never runs.
func runExample(args []string, stdout io.Writer) error {
	if len(args) != 2 {
		return errors.New("usage: docgen example <dir> <ExampleName>")
	}
	dir, name := args[0], args[1]
	fset := token.NewFileSet()
	files, err := parseTestFiles(fset, dir)
	if err != nil {
		return err
	}
	want := strings.TrimPrefix(name, "Example")
	for _, example := range doc.Examples(files...) {
		if example.Name != want {
			continue
		}
		return writeExample(stdout, fset, example)
	}
	return fmt.Errorf("no example %s in %s", name, dir)
}

// parseTestFiles parses every _test.go file in dir, skipping subdirectories. An
// example lives in the test package, so only test files can hold one.
func parseTestFiles(fset *token.FileSet, dir string) ([]*ast.File, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", dir, err)
	}
	var files []*ast.File
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		file, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", path, err)
		}
		files = append(files, file)
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("no _test.go files in %s", dir)
	}
	return files, nil
}

// writeExample renders one example as two fences. printer.CommentedNode keeps
// the comments inside the body, and the outer braces and one indent level go so
// the doc shows the statements a reader writes.
func writeExample(stdout io.Writer, fset *token.FileSet, example *doc.Example) error {
	if example.Output == "" && !example.EmptyOutput {
		return fmt.Errorf("example %s has no // Output: comment", example.Name)
	}
	var printed bytes.Buffer
	node, comments := exampleBody(example)
	comment := &printer.CommentedNode{Node: node, Comments: comments}
	cfg := printer.Config{Mode: printer.UseSpaces | printer.TabIndent, Tabwidth: 8}
	if err := cfg.Fprint(&printed, fset, comment); err != nil {
		return fmt.Errorf("print example %s: %w", example.Name, err)
	}
	body := stripBlock(printed.String())
	output := "Output:"
	if example.Output != "" {
		output += "\n" + strings.TrimRight(example.Output, "\n")
	}
	_, err := fmt.Fprintf(stdout, "```go\n%s```\n\n```text\n%s\n```\n", body, output)
	return err
}

// exampleBody returns the node to print and the comments inside it, with the
// output comment dropped. The block ends at that comment, so printer does not
// leave the blank line its removed comment occupied.
func exampleBody(example *doc.Example) (ast.Node, []*ast.CommentGroup) {
	block, ok := example.Code.(*ast.BlockStmt)
	if !ok {
		return example.Code, example.Comments
	}
	index, last := lastComment(block, example.Comments)
	if last == nil || !outputComment.MatchString(last.Text()) {
		return example.Code, example.Comments
	}
	trimmed := &ast.BlockStmt{Lbrace: block.Lbrace, List: block.List, Rbrace: last.Pos()}
	comments := make([]*ast.CommentGroup, 0, len(example.Comments)-1)
	comments = append(comments, example.Comments[:index]...)
	comments = append(comments, example.Comments[index+1:]...)
	return trimmed, comments
}

// lastComment returns the index and value of the last comment group inside a
// block, or nil when the block holds none.
func lastComment(block *ast.BlockStmt, comments []*ast.CommentGroup) (int, *ast.CommentGroup) {
	index, last := -1, (*ast.CommentGroup)(nil)
	for i, group := range comments {
		if group.Pos() < block.Pos() {
			continue
		}
		if group.End() > block.End() {
			break
		}
		index, last = i, group
	}
	return index, last
}

// stripBlock removes the outer braces of a printed function body and one indent
// level from the statements between them.
func stripBlock(printed string) string {
	lines := strings.Split(strings.TrimRight(printed, "\n"), "\n")
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	if len(lines) >= 2 && lines[0] == "{" && lines[len(lines)-1] == "}" {
		lines = lines[1 : len(lines)-1]
		for i, line := range lines {
			lines[i] = strings.TrimPrefix(line, "\t")
		}
	}
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\n") + "\n"
}

// runCommands prints one command table.
func runCommands(args []string, stdout io.Writer) error {
	set := flag.NewFlagSet("commands", flag.ContinueOnError)
	set.SetOutput(io.Discard)
	group := set.String("group", "", "table to print")
	if err := set.Parse(args); err != nil {
		return err
	}
	if set.NArg() > 0 {
		return fmt.Errorf("commands takes no arguments, got %q", strings.Join(set.Args(), " "))
	}
	if *group == "" {
		return fmt.Errorf("--group is required; choose one of %s", strings.Join(groupNames(), ", "))
	}
	rows, err := commandRows(*group)
	if err != nil {
		return err
	}
	return writeTable(stdout, []string{"Command", "What it does"}, rows)
}

// runConfigKeys prints the config key table.
func runConfigKeys(args []string, stdout io.Writer) error {
	if len(args) > 0 {
		return fmt.Errorf("config-keys takes no arguments, got %q", strings.Join(args, " "))
	}
	rows, err := configKeyRows()
	if err != nil {
		return err
	}
	lines := make([]string, 0, len(rows))
	for _, info := range rows {
		lines = append(lines, row("`"+info.Key+"`", defaultCell(info.Default), info.Meaning))
	}
	return writeTable(stdout, []string{"Key", "Default", "Meaning"}, lines)
}

// runNames prints one vocabulary, one name per line, for [docs.names.vocab].
// The lists come from the same CLI tree and schema the reference tables use.
func runNames(args []string, stdout io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: docgen names commands|flags|config-keys")
	}
	if len(args) > 1 {
		return fmt.Errorf("names takes one vocabulary, got %q", strings.Join(args, " "))
	}
	var names []string
	switch args[0] {
	case "commands":
		names = commandNames()
	case "flags":
		names = flagNames()
	case "config-keys":
		keys, err := config.Keys()
		if err != nil {
			return err
		}
		names = keys
	default:
		return fmt.Errorf("unknown vocabulary %q; want commands, flags, or config-keys", args[0])
	}
	slices.Sort(names)
	names = slices.Compact(names)
	for _, name := range names {
		if _, err := fmt.Fprintln(stdout, name); err != nil {
			return err
		}
	}
	return nil
}

// commandNames lists every visible command path without the "good-vibes"
// prefix. Parent commands are listed too, so a doc may name a group such as
// `good-vibes docs` without a finding. Prefix matching then accepts a listed
// path followed by its arguments.
func commandNames() []string {
	root := cli.New(cli.App{})
	// Cobra adds these only when the root runs, so add them here to list the
	// commands a user really gets.
	root.InitDefaultHelpCmd()
	root.InitDefaultCompletionCmd()
	var names []string
	var walk func(cmd *cobra.Command, path []string)
	walk = func(cmd *cobra.Command, path []string) {
		if cmd.Hidden {
			return
		}
		if len(path) > 0 {
			names = append(names, strings.Join(path, " "))
		}
		for _, child := range cmd.Commands() {
			walk(child, append(slices.Clone(path), child.Name()))
		}
	}
	walk(root, nil)
	return names
}

// flagNames lists every local and persistent flag in the CLI tree, with its
// leading dashes. A flag inherited from a parent appears once.
func flagNames() []string {
	root := cli.New(cli.App{})
	// Cobra adds these only when the root runs, so add them here to list the
	// flags a user really gets, including --help and completion's flags.
	root.InitDefaultCompletionCmd()
	var names []string
	var walk func(cmd *cobra.Command)
	walk = func(cmd *cobra.Command) {
		cmd.InitDefaultHelpFlag()
		visit := func(flag *pflag.Flag) {
			if !flag.Hidden {
				names = append(names, "--"+flag.Name)
			}
		}
		cmd.LocalFlags().VisitAll(visit)
		cmd.PersistentFlags().VisitAll(visit)
		for _, child := range cmd.Commands() {
			walk(child)
		}
	}
	walk(root)
	return names
}

// defaultCell renders one default. A value from the config file is a literal, so
// it reads as code; a `per ...` row names a value that varies by table, so it
// stays prose.
func defaultCell(value string) string {
	if value == "" || strings.HasPrefix(value, "per ") {
		return value
	}
	return "`" + value + "`"
}

// groupNames lists the table names in a stable order for error messages.
func groupNames() []string {
	names := make([]string, 0, len(tableGroups))
	for name := range tableGroups {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// commandRows returns the markdown rows for one doc table.
func commandRows(group string) ([]string, error) {
	selection, ok := tableGroups[group]
	if !ok {
		return nil, fmt.Errorf("unknown group %q; choose one of %s", group, strings.Join(groupNames(), ", "))
	}
	root := cli.New(cli.App{})
	var rows []string
	for _, top := range root.Commands() {
		if !selected(top, selection) {
			continue
		}
		rows = append(rows, leafRows(top, nil)...)
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("group %q selected no commands", group)
	}
	return rows, nil
}

// selected reports whether a top-level command belongs to a table.
func selected(cmd *cobra.Command, selection tableGroup) bool {
	if slices.Contains(selection.exclude, cmd.Name()) {
		return false
	}
	return slices.Contains(selection.groupIDs, cmd.GroupID) || slices.Contains(selection.names, cmd.Name())
}

// leafRows walks a command tree and renders one row per runnable leaf. A parent
// command such as docs only groups its children, so it gets no row of its own.
func leafRows(cmd *cobra.Command, parents []string) []string {
	if cmd.Hidden || cmd.Name() == "help" || cmd.Name() == "completion" {
		return nil
	}
	path := make([]string, 0, len(parents)+1)
	path = append(path, parents...)
	path = append(path, cmd.Name())
	children := cmd.Commands()
	if len(children) > 0 {
		var rows []string
		// A runnable parent, such as docs area, is a command in its own right
		// and keeps its row above its subcommands.
		if cmd.RunE != nil || cmd.Run != nil {
			rows = append(rows, commandRow(path, cmd))
		}
		for _, child := range children {
			rows = append(rows, leafRows(child, path)...)
		}
		return rows
	}
	return []string{commandRow(path, cmd)}
}

// commandRow renders one command: its use, its flags, and its short help.
func commandRow(path []string, cmd *cobra.Command) string {
	name := "good-vibes " + cmd.Use
	if len(path) > 1 {
		name = "good-vibes " + strings.Join(path[:len(path)-1], " ") + " " + cmd.Use
	}
	name = strings.TrimSpace(name + " " + flagSummary(cmd))
	return row("`"+name+"`", cmd.Short)
}

// flagSummary lists a command's local flags in name order. A flag already
// spelled out in the Use string is skipped, so ticket's usage line does not
// repeat its own flags. Global flags such as --dir are documented once in the
// page's intro and never repeated per row.
func flagSummary(cmd *cobra.Command) string {
	var parts []string
	cmd.LocalFlags().VisitAll(func(flag *pflag.Flag) {
		if flag.Hidden || flag.Name == "help" || strings.Contains(cmd.Use, "--"+flag.Name) {
			return
		}
		parts = append(parts, flagLabel(flag))
	})
	return strings.Join(parts, " ")
}

// flagLabel renders one optional flag. Only the shape is generated; the prose
// names the values that matter, such as a flag's choices.
func flagLabel(flag *pflag.Flag) string {
	value := ""
	switch flag.Value.Type() {
	case "bool":
	case "int":
		value = " <n>"
	case "duration":
		value = " <duration>"
	default:
		value = " <name>"
	}
	return "[--" + flag.Name + value + "]"
}

// configKeyRows reads the config schema and the embedded defaults and returns
// the key table. Every schema key must get exactly one row; a key with no
// default line is documented by the fenced block at the end of defaults.toml.
func configKeyRows() ([]keyRow, error) {
	src, err := os.ReadFile(defaultsPath)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", defaultsPath, err)
	}
	keys, err := config.Keys()
	if err != nil {
		return nil, err
	}
	return buildKeyRows(string(src), keys)
}

// buildKeyRows assembles the table in schema order. Concrete keys take their
// default and meaning from the config file; a key with no uncommented line is
// covered by one extra row, which may cover a whole wildcard prefix.
func buildKeyRows(src string, keys []string) ([]keyRow, error) {
	scraped := scrapeDefaults(src)
	extras, err := extraRows(src)
	if err != nil {
		return nil, err
	}
	assignments := assignExtras(extras, keys)
	emitted := make([]bool, len(extras))
	rows := make([]keyRow, 0, len(keys))
	for _, key := range keys {
		if info, ok := scraped[key]; ok {
			rows = append(rows, info)
			continue
		}
		index, ok := assignments[key]
		if !ok {
			return nil, fmt.Errorf(
				"%s: no default line or docgen block row; add a comment and key here or a row to the block",
				key,
			)
		}
		if !emitted[index] {
			rows = append(rows, extras[index])
			emitted[index] = true
		}
	}
	for i, extra := range extras {
		if !emitted[i] {
			return nil, fmt.Errorf(
				"%s: docgen block row covers no config key; remove it or fix its spelling",
				extra.Key,
			)
		}
	}
	return rows, nil
}

// assignExtras maps each schema key to the extra row that covers it. The first
// row in block order wins, so a duplicate is reported as an unused row.
func assignExtras(extras []keyRow, keys []string) map[string]int {
	assignments := make(map[string]int, len(keys))
	for _, key := range keys {
		for i, extra := range extras {
			if covers(extra.Key, key) {
				assignments[key] = i
				break
			}
		}
	}
	return assignments
}

// covers reports whether a display key covers a schema key. A trailing ".*"
// covers every key below that prefix; every other key is an exact pattern
// match with `*` standing in for a wildcard placeholder.
func covers(display, key string) bool {
	if prefix, ok := strings.CutSuffix(display, ".*"); ok {
		return strings.HasPrefix(key, keyPattern(prefix)+".")
	}
	return keyPattern(display) == key
}

// keyPattern turns the placeholders a table shows into the schema's `*`
// wildcard. Placeholders are lowercase words between angle brackets.
func keyPattern(display string) string {
	segments := strings.Split(display, ".")
	for i, segment := range segments {
		if len(segment) > 2 && strings.HasPrefix(segment, "<") && strings.HasSuffix(segment, ">") {
			segments[i] = "*"
		}
	}
	return strings.Join(segments, ".")
}

// scrapeDefaults reads the uncommented keys and the comment block directly
// above each one. A blank line ends a block, so a section heading does not
// become the meaning of every key below it.
func scrapeDefaults(src string) map[string]keyRow {
	rows := make(map[string]keyRow)
	var table string
	var comment []string
	for raw := range strings.SplitSeq(src, "\n") {
		line := strings.TrimSpace(raw)
		switch {
		case line == "":
			comment = nil
		case strings.HasPrefix(line, "#"):
			text := strings.TrimSpace(strings.TrimPrefix(line, "#"))
			switch {
			case text == "":
				comment = nil
			case strings.HasPrefix(text, "[") || tomlExample.MatchString(text):
				// A commented-out table or key is an example, not prose
				// about the next setting.
				comment = nil
			default:
				comment = append(comment, text)
			}
		case strings.HasPrefix(line, "["):
			table = strings.Trim(line, "[]")
			comment = nil
		default:
			name, value, ok := strings.Cut(line, "=")
			if !ok {
				comment = nil
				continue
			}
			key := strings.TrimSpace(name)
			if table != "" {
				key = table + "." + key
			}
			rows[key] = keyRow{
				Key:     key,
				Default: displayDefault(strings.TrimSpace(value)),
				Meaning: strings.Join(comment, " "),
			}
			comment = nil
		}
	}
	return rows
}

// displayDefault strips the quotes around a TOML string and keeps every other
// value as written, including arrays and numbers. An empty string reads `""` so
// a blank cell never looks like a missing default.
func displayDefault(value string) string {
	if len(value) >= 2 && value[0] == '"' && value[len(value)-1] == '"' {
		value = value[1 : len(value)-1]
	}
	if value == "" {
		return `""`
	}
	return value
}

// extraRows reads the docgen block at the end of defaults.toml. Each line is
// `key | default | meaning`; the block describes keys whose line is commented
// out, such as a map key or a table that ships empty.
func extraRows(src string) ([]keyRow, error) {
	start := strings.Index(src, extraBegin)
	end := strings.Index(src, extraEnd)
	switch {
	case start < 0 && end < 0:
		return nil, nil
	case start < 0 || end < start:
		return nil, fmt.Errorf("%s: docgen block is missing its %s marker", defaultsPath, extraBegin)
	}
	body := src[start+len(extraBegin) : end]
	var rows []keyRow
	for number, raw := range strings.Split(body, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		line = strings.TrimSpace(strings.TrimPrefix(line, "#"))
		parts := strings.SplitN(line, "|", 3)
		if len(parts) != 3 {
			return nil, fmt.Errorf("%s: docgen row %d is not `key | default | meaning`", defaultsPath, number+1)
		}
		rows = append(rows, keyRow{
			Key:     strings.TrimSpace(parts[0]),
			Default: strings.TrimSpace(parts[1]),
			Meaning: strings.TrimSpace(parts[2]),
		})
	}
	return rows, nil
}

// writeTable prints a markdown table with each cell trimmed and pipes escaped.
func writeTable(stdout io.Writer, header, rows []string) error {
	var b strings.Builder
	b.WriteString("| " + strings.Join(header, " | ") + " |\n")
	b.WriteString("|" + strings.Repeat("---|", len(header)) + "\n")
	for _, line := range rows {
		b.WriteString(line + "\n")
	}
	_, err := io.WriteString(stdout, b.String())
	return err
}

// row renders one markdown table row.
func row(cells ...string) string {
	for i, cell := range cells {
		cells[i] = strings.Join(strings.Fields(strings.ReplaceAll(cell, "|", `\|`)), " ")
	}
	return "| " + strings.Join(cells, " | ") + " |"
}
