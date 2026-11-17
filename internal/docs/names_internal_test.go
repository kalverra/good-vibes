package docs

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kalverra/good-vibes/internal/config"
)

func TestNameInVocab(t *testing.T) {
	t.Parallel()
	listed := []string{"--all", "docs lint", "docs", "tickets.<system>.fetch", "docs.types.<name>.dir"}
	keys := []string{
		"implement.verify.checks",
		"implement.profiles.<name>.final.land",
		"docs.root",
		"docs.types.<name>.dir",
		"docs.types.<name>.template",
	}
	tests := []struct {
		label  string
		input  string
		vocab  config.Vocab
		listed []string
		want   bool
	}{
		{label: "flag", input: "--all", want: true},
		{label: "unknown flag", input: "--nope", want: false},
		{label: "command", input: "docs lint", want: true},
		{
			label: "command with args in exact mode",
			input: "docs lint --all",
			vocab: config.Vocab{Match: config.VocabMatchExact},
			want:  false,
		},
		{
			label: "command with args in prefix mode",
			input: "docs lint --all",
			vocab: config.Vocab{Match: config.VocabMatchPrefix},
			want:  true,
		},
		{
			label: "unknown subcommand in exact mode",
			input: "docs nonsense",
			vocab: config.Vocab{Match: config.VocabMatchExact},
			want:  false,
		},
		{
			label: "unknown subcommand in prefix mode",
			input: "docs nonsense",
			vocab: config.Vocab{Match: config.VocabMatchPrefix},
			want:  true,
		},
		{
			label: "command prefix without a boundary",
			input: "docsx",
			vocab: config.Vocab{Match: config.VocabMatchPrefix},
			want:  false,
		},
		{label: "wildcard key", input: "tickets.jira.fetch", want: true},
		{label: "wildcard key with a bad leaf", input: "tickets.jira.push", want: false},
		{label: "wildcard key with a concrete name", input: "docs.types.runbook.dir", want: true},
		{label: "wildcard key with an unknown leaf", input: "docs.types.runbook.file", want: false},
		{
			label:  "table name is a prefix",
			input:  "implement.verify",
			vocab:  config.Vocab{Match: config.VocabMatchPrefix},
			listed: keys,
			want:   true,
		},
		{
			label:  "stale key under a table",
			input:  "docs.root.nonsense",
			vocab:  config.Vocab{Match: config.VocabMatchPrefix},
			listed: keys,
			want:   false,
		},
		{
			label:  "table name with a dot is a prefix",
			input:  "docs.root",
			vocab:  config.Vocab{Match: config.VocabMatchPrefix},
			listed: keys,
			want:   true,
		},
		{
			label:  "wildcard suffix covers a table",
			input:  "implement.profiles.<name>.*",
			vocab:  config.Vocab{Match: config.VocabMatchPrefix},
			listed: keys,
			want:   true,
		},
		{
			label:  "wildcard table name stops at a boundary",
			input:  "docs.types.<name>",
			vocab:  config.Vocab{Match: config.VocabMatchPrefix},
			listed: keys,
			want:   true,
		},
		{
			label:  "missing leaf under a wildcard name",
			input:  "docs.types.<name>.missing",
			vocab:  config.Vocab{Match: config.VocabMatchPrefix},
			listed: keys,
			want:   false,
		},
		{
			label:  "file name that looks like a key",
			input:  "herdr.d.ts",
			vocab:  config.Vocab{Match: config.VocabMatchPrefix},
			listed: keys,
			want:   false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.label, func(t *testing.T) {
			t.Parallel()
			if tt.listed == nil {
				tt.listed = listed
			}
			assert.Equal(t, tt.want, nameInVocab(tt.vocab, tt.input, tt.listed))
		})
	}
}

func TestFileLine(t *testing.T) {
	t.Parallel()
	assert.Equal(t, 3, fileLine(&Doc{}, 3), "a doc with no front matter offset keeps its body line")
	assert.Equal(t, 10, fileLine(&Doc{BodyLine: 8}, 3), "body line 3 of a body starting at file line 8")
}

func TestListNames(t *testing.T) {
	t.Parallel()
	assert.Equal(t,
		[]string{"--all", "docs lint", "config show"},
		listNames("  --all\n\ndocs lint\r\nconfig show\n"))
}
