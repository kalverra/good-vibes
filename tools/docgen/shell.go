package main

import (
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/kalverra/good-vibes/internal/cli"
)

// sampleVersion makes the version flag exist, as it does in the built binary.
// A sample only proves the flag parses, so the value never matters.
const sampleVersion = "dev"

// shellLine is one logical shell command: the sample line it starts on, after
// any backslash continuations are joined.
type shellLine struct {
	line  int
	words []string
}

// runSampleSH checks every good-vibes command line in a shell sample. A line
// whose first command word is not good-vibes passes untouched, so a fence may
// mix git, brew, or mise beside the CLI.
func runSampleSH(stdin io.Reader) error {
	data, err := io.ReadAll(stdin)
	if err != nil {
		return fmt.Errorf("read sample: %w", err)
	}
	findings := shellSample(newSampleRoot, string(data))
	if len(findings) > 0 {
		return &findingsError{text: strings.Join(findings, "\n")}
	}
	return nil
}

// newSampleRoot builds the CLI tree a sample parses against.
func newSampleRoot() *cobra.Command {
	return cli.New(cli.App{Version: sampleVersion})
}

// shellSample parses each command line against a fresh tree and returns one
// "line N:" finding per line that fails. Find and ParseFlags reach the same
// command, flag, and argument errors a run would, without calling PreRunE or
// RunE, so nothing runs. A fresh tree per line keeps a flag from one line out
// of the next, as in a sample that shows --merge and then --checkout.
func shellSample(newRoot func() *cobra.Command, sample string) []string {
	var findings []string
	for _, line := range splitShellSample(sample) {
		if reason := checkShellLine(newRoot(), line.words); reason != "" {
			findings = append(findings, fmt.Sprintf("line %d: %s", line.line, reason))
		}
	}
	return findings
}

// checkShellLine parses one command line and returns the first reason it fails,
// or "" when it passes or is not a good-vibes command.
func checkShellLine(root *cobra.Command, words []string) string {
	command := commandWords(words)
	if len(command) == 0 || command[0] != root.Name() {
		return ""
	}
	// Cobra adds these only when a command runs, so add them here to accept
	// the flags a user really gets.
	root.InitDefaultHelpFlag()
	root.InitDefaultVersionFlag()
	cmd, flags, err := root.Find(command[1:])
	if err != nil {
		return err.Error()
	}
	cmd.InitDefaultHelpFlag()
	cmd.InitDefaultVersionFlag()
	flags = swapPlaceholders(cmd, flags)
	if err := cmd.ParseFlags(flags); err != nil {
		return err.Error()
	}
	args := flags
	if !cmd.DisableFlagParsing {
		args = cmd.Flags().Args()
	}
	if err := cmd.ValidateArgs(args); err != nil {
		return err.Error()
	}
	if err := cmd.ValidateRequiredFlags(); err != nil {
		return err.Error()
	}
	if err := cmd.ValidateFlagGroups(); err != nil {
		return err.Error()
	}
	return deprecation(cmd)
}

// commandWords drops leading NAME=value words, so an environment prefix such as
// DEBUG=1 does not hide the command.
func commandWords(words []string) []string {
	for len(words) > 0 && isAssignment(words[0]) {
		words = words[1:]
	}
	return words
}

// isAssignment reports whether a word is a shell environment assignment.
func isAssignment(word string) bool {
	name, _, ok := strings.Cut(word, "=")
	if !ok || name == "" {
		return false
	}
	for i, r := range name {
		switch {
		case r == '_', r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z':
		case r >= '0' && r <= '9' && i > 0:
		default:
			return false
		}
	}
	return true
}

// swapPlaceholders replaces each doc placeholder with a value its flag or
// argument validator accepts: x for a positional, and a typed sample for a flag
// value, so --teams <n> parses as an integer.
func swapPlaceholders(cmd *cobra.Command, args []string) []string {
	out := make([]string, len(args))
	copy(out, args)
	var value *pflag.Flag
	for i, arg := range out {
		if value != nil {
			if isPlaceholder(arg) {
				out[i] = placeholderValue(value)
			}
			value = nil
			continue
		}
		if arg == "--" {
			break
		}
		if isPlaceholder(arg) {
			out[i] = "x"
			continue
		}
		name, assigned, hasValue := strings.Cut(arg, "=")
		if hasValue && isPlaceholder(assigned) {
			if flag := lookupFlag(cmd, name); flag != nil {
				out[i] = name + "=" + placeholderValue(flag)
			}
			continue
		}
		flag := lookupFlag(cmd, name)
		if flag == nil || flag.Value.Type() == "bool" || flag.NoOptDefVal != "" {
			continue
		}
		value = flag
	}
	return out
}

// lookupFlag finds the flag an argument names. It returns nil for a word that
// is not a flag or that the command does not know, so ParseFlags reports the
// unknown flag.
func lookupFlag(cmd *cobra.Command, arg string) *pflag.Flag {
	flags := cmd.Flags()
	switch {
	case strings.HasPrefix(arg, "--"):
		return flags.Lookup(strings.TrimPrefix(arg, "--"))
	case strings.HasPrefix(arg, "-") && len(arg) == 2:
		return flags.ShorthandLookup(strings.TrimPrefix(arg, "-"))
	default:
		return nil
	}
}

// placeholderValue renders a placeholder of the flag's own type. An enum or
// another value set is not known here, so x may pass a flag whose real values
// are narrower.
func placeholderValue(flag *pflag.Flag) string {
	kind := flag.Value.Type()
	switch {
	case kind == "bool":
		return "true"
	case strings.HasPrefix(kind, "int"), strings.HasPrefix(kind, "uint"),
		strings.HasPrefix(kind, "float"), kind == "count":
		return "1"
	case kind == "duration":
		return "1s"
	default:
		return "x"
	}
}

// isPlaceholder reports whether a word is a doc placeholder such as <slug> or
// <n>: one angle-bracketed word with no spaces.
func isPlaceholder(word string) bool {
	inner, ok := strings.CutPrefix(word, "<")
	if !ok {
		return false
	}
	inner, ok = strings.CutSuffix(inner, ">")
	if !ok {
		return false
	}
	return inner != "" && placeholderName(inner)
}

// placeholderName reports whether every rune could start or continue a
// placeholder name.
func placeholderName(name string) bool {
	for _, r := range name {
		switch {
		case r == '-', r == '_', r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		default:
			return false
		}
	}
	return true
}

// deprecation names a deprecated command or a deprecated flag the line set.
// Cobra only prints a warning, so a sample that teaches one would still pass.
func deprecation(cmd *cobra.Command) string {
	if cmd.Deprecated != "" {
		return fmt.Sprintf("command %q is deprecated, %s", cmd.Name(), cmd.Deprecated)
	}
	var reason string
	cmd.Flags().Visit(func(flag *pflag.Flag) {
		if reason == "" && flag.Deprecated != "" {
			reason = fmt.Sprintf("flag --%s has been deprecated, %s", flag.Name, flag.Deprecated)
		}
	})
	return reason
}

// splitShellSample joins backslash continuations and splits every command into
// words. A line number counts from one, so a finding names the sample's own
// line.
func splitShellSample(sample string) []shellLine {
	lines := strings.Split(sample, "\n")
	var out []shellLine
	for i := 0; i < len(lines); i++ {
		start := i
		joined := strings.TrimSuffix(lines[i], "\r")
		for continues(joined) && i+1 < len(lines) {
			joined = strings.TrimSuffix(joined, "\\") + strings.TrimSuffix(lines[i+1], "\r")
			i++
		}
		if words := splitShellWords(joined); len(words) > 0 {
			out = append(out, shellLine{line: start + 1, words: words})
		}
	}
	return out
}

// continues reports whether a line ends in an unescaped backslash, so the next
// physical line belongs to the same command.
func continues(line string) bool {
	count := 0
	for i := len(line) - 1; i >= 0 && line[i] == '\\'; i-- {
		count++
	}
	return count%2 == 1
}

// splitShellWords splits one shell command into words, honoring quotes and
// escapes. It stops at an unquoted comment, pipe, ampersand, semicolon, or
// redirect, because the rest of the line is another command or output a sample
// does not check. An angle-bracketed placeholder is a word, so <slug> is not
// read as a redirect.
func splitShellWords(line string) []string {
	var words []string
	var word strings.Builder
	inWord := false
	var quote byte
	flush := func() {
		if inWord {
			words = append(words, word.String())
			word.Reset()
			inWord = false
		}
	}
	for i := 0; i < len(line); i++ {
		ch := line[i]
		switch {
		case quote != 0:
			switch {
			case ch == quote:
				quote = 0
			case ch == '\\' && quote == '"' && i+1 < len(line):
				i++
				word.WriteByte(line[i])
			default:
				word.WriteByte(ch)
			}
			inWord = true
		case ch == '\'' || ch == '"':
			quote = ch
			inWord = true
		case ch == '\\':
			if i+1 < len(line) {
				i++
				word.WriteByte(line[i])
				inWord = true
			}
		case ch == ' ' || ch == '\t':
			flush()
		case ch == '#':
			if !inWord {
				return words
			}
			word.WriteByte(ch)
		case ch == '|' || ch == '&' || ch == ';' || ch == '>' || ch == '<':
			if ch == '<' {
				if placeholder, width := placeholderAt(line[i:]); width > 0 {
					word.WriteString(placeholder)
					inWord = true
					i += width - 1
					continue
				}
			}
			if !isFileDescriptor(word.String(), inWord) {
				flush()
			}
			return words
		default:
			word.WriteByte(ch)
			inWord = true
		}
	}
	flush()
	return words
}

// placeholderAt matches a placeholder at the start of s and returns it and its
// width, or a zero width when s starts with something else.
func placeholderAt(s string) (string, int) {
	end := strings.IndexByte(s, '>')
	if end <= 1 || !placeholderName(s[1:end]) {
		return "", 0
	}
	return s[:end+1], end + 1
}

// isFileDescriptor reports whether the pending word is only digits, as in 2>,
// so a redirect's file descriptor does not become an argument.
func isFileDescriptor(word string, inWord bool) bool {
	if !inWord || word == "" {
		return false
	}
	for _, r := range word {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
