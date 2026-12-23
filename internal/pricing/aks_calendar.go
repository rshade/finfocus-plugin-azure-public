package pricing

import "time"

// aksSupportCalendar maps an AKS Kubernetes minor version to its last day of
// AKS community support (inclusive, UTC).
//
// Source: Microsoft, "Supported Kubernetes versions in Azure Kubernetes Service (AKS)",
// https://learn.microsoft.com/azure/aks/supported-kubernetes-versions (read 2026-12-23).
// That page states that a bare month means its last calendar day.
//
// How to update: add a row when Microsoft publishes a support-end month for a
// minor version, using the last day of that month unless an exact day is given.
// Leave versions with a TBD or unpublished date (such as 1.38) out of this table.
//
//nolint:gochecknoglobals // Static calendar table; immutable after init.
var aksSupportCalendar = map[string]time.Time{
	"1.29": time.Date(2025, time.March, 31, 0, 0, 0, 0, time.UTC),
	"1.30": time.Date(2025, time.August, 22, 0, 0, 0, 0, time.UTC),
	"1.31": time.Date(2025, time.November, 1, 0, 0, 0, 0, time.UTC),
	"1.32": time.Date(2026, time.March, 31, 0, 0, 0, 0, time.UTC),
	"1.33": time.Date(2026, time.July, 31, 0, 0, 0, 0, time.UTC),
	"1.34": time.Date(2026, time.November, 30, 0, 0, 0, 0, time.UTC),
	"1.35": time.Date(2027, time.March, 31, 0, 0, 0, 0, time.UTC),
	"1.36": time.Date(2027, time.June, 30, 0, 0, 0, 0, time.UTC),
	"1.37": time.Date(2027, time.October, 31, 0, 0, 0, 0, time.UTC),
}

func aksLastSupportedDay(minor string) (time.Time, bool) {
	day, ok := aksSupportCalendar[minor]
	return day, ok
}
