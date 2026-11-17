package implement

import (
	"fmt"
	"strings"

	"github.com/kalverra/good-vibes/internal/change"
)

// buildPrompt renders the text a harness session receives. The prompt carries
// the phase tasks, the rules, the proposal, the design, and the latest handoff.
func buildPrompt(slug, proposalBody, designBody string, phase change.Phase, handoff *change.Handoff) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Implement phase %d of the change %q\n\n", phase.Number, slug)
	b.WriteString("You are the implementation session for this good-vibes change. Follow the\n")
	b.WriteString("`gv-implement` skill at .agents/skills/gv-implement/SKILL.md, or run\n")
	b.WriteString("`good-vibes guide implement` when this repo has no such file.\n\n")

	fmt.Fprintf(&b, "## %s\n\n", phase.Name)
	for _, task := range phase.Tasks {
		box := "[ ]"
		if task.Done {
			box = "[x]"
		}
		fmt.Fprintf(&b, "- %s %s\n", box, task.Text)
	}

	b.WriteString("\n## Rules\n\n")
	b.WriteString("- Work through the tasks above in order and keep the repository green after each one.\n")
	fmt.Fprintf(&b, "- Tick a task in changes/%s/design.md only after its tests pass.\n", slug)
	b.WriteString("- Stop when this phase is done. Do not start the next phase.\n")
	fmt.Fprintf(&b, "- Write changes/%s/handoffs/phase-%d.md when the phase is done.\n", slug, phase.Number)
	fmt.Fprintf(&b, "- Run `good-vibes check %s` before you finish.\n", slug)
	b.WriteString("- Leave status and commits to the binary. Do not run `good-vibes done`")
	b.WriteString(" or commit unless the user asks.\n")

	b.WriteString("\n## Proposal\n\n")
	b.WriteString(strings.TrimSpace(proposalBody))
	b.WriteString("\n\n## Design\n\n")
	b.WriteString(strings.TrimSpace(designBody))
	b.WriteString("\n\n## Latest handoff\n\n")
	if handoff == nil {
		b.WriteString("None. This is the first session for this change.\n")
	} else {
		fmt.Fprintf(&b, "From %s:\n\n", handoff.Name)
		b.WriteString(strings.TrimSpace(handoff.Body))
		b.WriteString("\n")
	}
	return b.String()
}
