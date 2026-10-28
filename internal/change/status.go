package change

// Status is a change's lifecycle state, stored in proposal front matter.
type Status string

// Statuses in lifecycle order. Rejected leaves the flow at any point.
const (
	StatusProposed     Status = "proposed"
	StatusAccepted     Status = "accepted"
	StatusDesigned     Status = "designed"
	StatusImplementing Status = "implementing"
	StatusDone         Status = "done"
	StatusRejected     Status = "rejected"
)

// Valid reports whether s is a known status.
func (s Status) Valid() bool {
	switch s {
	case StatusProposed, StatusAccepted, StatusDesigned, StatusImplementing, StatusDone, StatusRejected:
		return true
	}
	return false
}

// NeedsAcceptance reports whether the change has moved past proposal, so the
// acceptance gate applies.
func (s Status) NeedsAcceptance() bool {
	return s.Valid() && s != StatusProposed && s != StatusRejected
}

// RequiresDesign reports whether a change at this status must have a design.
func (s Status) RequiresDesign() bool {
	switch s {
	case StatusDesigned, StatusImplementing, StatusDone:
		return true
	}
	return false
}

// String returns the status name.
func (s Status) String() string {
	return string(s)
}

// AllStatuses lists statuses in lifecycle order, with rejected last.
func AllStatuses() []Status {
	return []Status{
		StatusProposed,
		StatusAccepted,
		StatusDesigned,
		StatusImplementing,
		StatusDone,
		StatusRejected,
	}
}
