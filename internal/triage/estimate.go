package triage

// Size is a T-shirt size of the triage estimate.
type Size string

// The sizes, plus SizeUnknown for a clock the triage cannot estimate.
const (
	SizeXS      Size = "XS"
	SizeS       Size = "S"
	SizeM       Size = "M"
	SizeL       Size = "L"
	SizeXL      Size = "XL"
	SizeUnknown Size = "unknown"
)

// Band is the fixed width of one size in working days. MinDays is exclusive, MaxDays inclusive;
// MaxDays == 0 on the last band (XL) means unbounded.
type Band struct {
	Size             Size
	MinDays, MaxDays float64
	Appetite         string
}

// Bands is the only source of the band limits; every other file reads them from here.
var Bands = []Band{
	{SizeXS, 0, 1, "part of Small"},
	{SizeS, 1, 2, "Small"},
	{SizeM, 2, 4, "Medium"},
	{SizeL, 4, 6, "Large"},
	{SizeXL, 6, 0, "above Large"},
}

// ClockKind names one of the three clocks an issue is estimated on.
type ClockKind string

const (
	ClockDev   ClockKind = "dev"
	ClockAgent ClockKind = "agent"
	ClockLead  ClockKind = "lead"
)

// ClockKinds lists the clocks in the order an Estimate carries them.
var ClockKinds = []ClockKind{ClockDev, ClockAgent, ClockLead}

// ClockEstimate is the size of one clock with the reason for it.
type ClockEstimate struct {
	Clock  ClockKind
	Size   Size
	Reason string
}

// Estimate holds one ClockEstimate per clock, in the order of ClockKinds.
type Estimate []ClockEstimate

// ParseSize accepts only the six known values, case-sensitive.
func ParseSize(s string) (Size, bool) {
	switch v := Size(s); v {
	case SizeXS, SizeS, SizeM, SizeL, SizeXL, SizeUnknown:
		return v, true
	}
	return "", false
}
