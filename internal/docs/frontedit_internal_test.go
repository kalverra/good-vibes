package docs

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSetFrontMatterKeyReplacesKeyAndBlock(t *testing.T) {
	t.Parallel()
	before := `---
# keep this comment
id: flow
summary: |
  ` + "```mermaid" + `
  flowchart LR
    A --> B
  ` + "```" + `
tags: [flow]
---

# Flow

Body stays put.
`
	want := `---
# keep this comment
id: flow
summary: Use the flow.
tags: [flow]
---

# Flow

Body stays put.
`

	assert.Equal(t, want, string(setFrontMatterKey([]byte(before), "summary", "Use the flow.")))
}

func TestSetFrontMatterKeyInsertsMissingKey(t *testing.T) {
	t.Parallel()
	before := `---
id: flow
---

# Flow
`
	want := `---
id: flow
title: The flow
---

# Flow
`

	assert.Equal(t, want, string(setFrontMatterKey([]byte(before), "title", "The flow")))
}

func TestSetFrontMatterKeyKeepsCRLF(t *testing.T) {
	t.Parallel()
	before := "---\r\nid: flow\r\nsummary: Old.\r\n---\r\n\r\n# Flow\r\n"
	want := "---\r\nid: flow\r\nsummary: New.\r\n---\r\n\r\n# Flow\r\n"

	assert.Equal(t, want, string(setFrontMatterKey([]byte(before), "summary", "New.")))
}

func TestSetFrontMatterKeyWithoutFrontMatter(t *testing.T) {
	t.Parallel()
	const content = "# Flow\n\nNo front matter.\n"

	assert.Equal(t, content, string(setFrontMatterKey([]byte(content), "summary", "New.")))
}
