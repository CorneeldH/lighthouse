package forge

import "errors"

// ErrNotSupported is returned by a forge that has no such operation.
var ErrNotSupported = errors.New("not supported on this forge")

// FeatureStatus is whether a security feature is on.
type FeatureStatus string

const (
	StatusOn      FeatureStatus = "on"
	StatusOff     FeatureStatus = "off"
	StatusUnknown FeatureStatus = "unknown"
)

// SecurityFeature names one security feature that can be enabled.
type SecurityFeature string

const (
	FeatureAlerts          SecurityFeature = "alerts"
	FeatureSecurityUpdates SecurityFeature = "security-updates"
	FeatureCodeQL          SecurityFeature = "codeql"
)

// FeatureState is the status of one feature; Reason says why it is unknown, "" otherwise.
type FeatureState struct {
	Status FeatureStatus
	Reason string
}

// SecurityState is what the forge reports about the security settings of the repository.
type SecurityState struct {
	Visibility      string // "public", "private" or "internal"
	Admin           bool
	Alerts          FeatureState
	SecurityUpdates FeatureState
	CodeQL          FeatureState
	CodeQLState     string // raw `state` of default setup: "configured" or "not-configured"; "" when unknown
}

// SecurityRequest asks to enable one feature.
type SecurityRequest struct {
	Feature   SecurityFeature
	Languages []string // FeatureCodeQL only
}
