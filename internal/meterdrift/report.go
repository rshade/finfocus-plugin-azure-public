package meterdrift

import (
	"fmt"
	"sort"
	"strings"
)

// Report renders check results as deterministic Markdown with no timestamps.
// Each status that has entries gets a heading, problem statuses include a
// Markdown table naming each entry, and pipes in cells are escaped.
func Report(results []Result) string {
	grouped := map[Status][]Result{
		StatusMissing:      nil,
		StatusDuplicate:    nil,
		StatusInconclusive: nil,
		StatusOK:           nil,
	}
	for _, r := range results {
		grouped[r.Status] = append(grouped[r.Status], r)
	}

	var b strings.Builder
	b.WriteString("# Azure Meter Drift Report\n\n")
	fmt.Fprintf(
		&b,
		"Checked %d items: %d ok, %d missing, %d duplicate, %d inconclusive.\n",
		len(results),
		len(grouped[StatusOK]),
		len(grouped[StatusMissing]),
		len(grouped[StatusDuplicate]),
		len(grouped[StatusInconclusive]),
	)

	writeProblemSection(&b, "Missing", grouped[StatusMissing])
	writeProblemSection(&b, "Duplicate", grouped[StatusDuplicate])
	writeProblemSection(&b, "Inconclusive", grouped[StatusInconclusive])

	if okCount := len(grouped[StatusOK]); okCount > 0 {
		fmt.Fprintf(&b, "\n## OK (%d)\n\n%d checks passed.\n", okCount, okCount)
	}
	return b.String()
}

func writeProblemSection(b *strings.Builder, heading string, rows []Result) {
	if len(rows) == 0 {
		return
	}
	ordered := append([]Result(nil), rows...)
	sortResults(ordered)

	fmt.Fprintf(b, "\n## %s (%d)\n\n", heading, len(ordered))
	b.WriteString("| Case | Region | Service | Product | SKU | Meter | Unit | Problem |\n")
	b.WriteString("| --- | --- | --- | --- | --- | --- | --- | --- |\n")
	for _, r := range ordered {
		fmt.Fprintf(
			b,
			"| %s | %s | %s | %s | %s | %s | %s | %s |\n",
			escapeCell(r.Case),
			escapeCell(r.Meter.Region),
			escapeCell(r.Meter.Service),
			escapeCell(r.Meter.Product),
			escapeCell(r.Meter.SkuName),
			escapeCell(r.Meter.MeterName),
			escapeCell(r.Meter.Unit),
			escapeCell(r.Detail),
		)
	}
}

func sortResults(rows []Result) {
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		for _, pair := range [][2]string{
			{a.Case, b.Case},
			{boolOrder(a.IsQuote), boolOrder(b.IsQuote)},
			{a.Meter.Region, b.Meter.Region},
			{a.Meter.Service, b.Meter.Service},
			{a.Meter.Product, b.Meter.Product},
			{a.Meter.SkuName, b.Meter.SkuName},
			{a.Meter.MeterName, b.Meter.MeterName},
			{a.Meter.Unit, b.Meter.Unit},
			{a.Detail, b.Detail},
		} {
			if pair[0] != pair[1] {
				return pair[0] < pair[1]
			}
		}
		return false
	})
}

func boolOrder(v bool) string {
	if v {
		return "1"
	}
	return "0"
}

func escapeCell(value string) string {
	s := strings.ToValidUTF8(value, "?")
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "|", `\|`)
	return strings.TrimSpace(s)
}
