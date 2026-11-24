package closing

import "fmt"

// CloseCommitBody is the body of the commit that closes a change: it names the
// ADR written and the change folder removed. changeRel is project-relative.
func CloseCommitBody(adrPath, changeRel string) string {
	return fmt.Sprintf("Write %s and remove %s/.", adrPath, changeRel)
}
