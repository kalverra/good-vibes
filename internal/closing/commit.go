package closing

import (
	"fmt"
	"strings"
)

// CloseCommitBody is the body of the commit that closes a change: it names the
// ADR written, the replaced ADRs it moved, and the change folder removed.
// adrPath, changeRel, and moved are project-relative.
func CloseCommitBody(adrPath, changeRel string, moved []string) string {
	body := fmt.Sprintf("Write %s and remove %s/.", adrPath, changeRel)
	if len(moved) == 0 {
		return body
	}
	return body + "\n\nMoved into replaced/: " + strings.Join(moved, ", ") + "."
}
