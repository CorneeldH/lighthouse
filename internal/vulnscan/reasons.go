package vulnscan

// The ids of the reasons that block a push or a CI run. A blocking message ends with the tag
// [vuln-scan/<id>].
const (
	ReasonNewAdvisory         = "new-advisory"
	ReasonNoScanner           = "no-scanner"
	ReasonWrongVersion        = "wrong-version"
	ReasonDatabaseUnreachable = "database-unreachable"
	ReasonScanFailed          = "scan-failed"
	ReasonLockfileUnread      = "lockfile-unread"
	ReasonBadAccept           = "bad-accept"
)

// Reasons lists every reason id.
var Reasons = []string{
	ReasonNewAdvisory, ReasonNoScanner, ReasonWrongVersion, ReasonDatabaseUnreachable,
	ReasonScanFailed, ReasonLockfileUnread, ReasonBadAccept,
}

// CouldNotCheck says the scan could not be completed; that is a block, never a green light.
type CouldNotCheck struct {
	Reason, Msg string
}

func (e *CouldNotCheck) Error() string { return e.Msg }
