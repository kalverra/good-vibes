package change

import "time"

// RenderADR exposes renderADR to tests in package change_test, so the record
// reader can be checked against the exact ADR `done` writes.
func RenderADR(
	c *Change,
	proposal *Proposal,
	closeout []string,
	docsChecked string,
	provenance DoneProvenance,
	closed time.Time,
) ([]byte, error) {
	return renderADR(c, proposal, closeout, docsChecked, provenance, closed)
}
