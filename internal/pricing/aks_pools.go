package pricing

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	aksAgentPoolProfilesTag    = "agentPoolProfiles"
	aksAgentPoolProfilesPrefix = aksAgentPoolProfilesTag + "."
	aksDefaultPoolCount        = 1
)

// aksAgentPoolProfiles parses inline agentPoolProfiles.<i>.* entries from the
// merged tag view in numeric index order and rejects missing vmSize values or
// truncated dotted tag sets.
func aksAgentPoolProfiles(tags map[string]string) ([]aksPool, error) {
	indices := aksAgentPoolIndices(tags)
	expected := countCollapsedPoolEntries(tags[aksAgentPoolProfilesTag])
	if len(indices) == 0 {
		if expected > 0 {
			return nil, status.Errorf(
				codes.InvalidArgument,
				"agentPoolProfiles incomplete: expected %d pools, got 0",
				expected,
			)
		}
		return nil, nil
	}

	if indices[len(indices)-1]+1 != len(indices) {
		return nil, status.Errorf(
			codes.InvalidArgument,
			"agentPoolProfiles incomplete: expected contiguous indices 0..%d",
			indices[len(indices)-1],
		)
	}

	pools := make([]aksPool, 0, len(indices))
	for _, index := range indices {
		pool, err := aksAgentPoolAt(tags, index)
		if err != nil {
			return nil, err
		}
		pools = append(pools, pool)
	}

	if expected > len(pools) {
		return nil, status.Errorf(
			codes.InvalidArgument,
			"agentPoolProfiles incomplete: expected %d pools, got %d",
			expected,
			len(pools),
		)
	}
	return pools, nil
}

func aksAgentPoolIndices(tags map[string]string) []int {
	seen := make(map[int]struct{})
	for key := range tags {
		rest, ok := strings.CutPrefix(key, aksAgentPoolProfilesPrefix)
		if !ok {
			continue
		}
		indexStr, field, ok := strings.Cut(rest, ".")
		if !ok || field == "" {
			continue
		}
		index, err := strconv.Atoi(indexStr)
		if err != nil || index < 0 || strconv.Itoa(index) != indexStr {
			continue
		}
		seen[index] = struct{}{}
	}
	indices := make([]int, 0, len(seen))
	for index := range seen {
		indices = append(indices, index)
	}
	sort.Ints(indices)
	return indices
}

func aksAgentPoolAt(tags map[string]string, index int) (aksPool, error) {
	prefix := fmt.Sprintf("%s%d.", aksAgentPoolProfilesPrefix, index)
	vmSizeKey := prefix + "vmSize"
	vmSize := pulumiTag(tags, vmSizeKey)
	if vmSize == "" {
		return aksPool{}, status.Errorf(codes.InvalidArgument, "missing %s", vmSizeKey)
	}

	name := pulumiTag(tags, prefix+"name")
	if name == "" {
		name = fmt.Sprintf("pool_%d", index+1)
	}

	windows, err := aksAgentPoolWindows(tags, prefix+"osType")
	if err != nil {
		return aksPool{}, err
	}
	priority, err := aksAgentPoolPriority(tags, prefix+"scaleSetPriority")
	if err != nil {
		return aksPool{}, err
	}
	count, note, err := aksAgentPoolCount(tags, prefix, name)
	if err != nil {
		return aksPool{}, err
	}

	return aksPool{
		name:     name,
		sku:      vmSize,
		count:    count,
		windows:  windows,
		priority: priority,
		note:     note,
	}, nil
}

func aksAgentPoolWindows(tags map[string]string, key string) (bool, error) {
	raw := pulumiTag(tags, key)
	if raw == "" || strings.EqualFold(raw, "Linux") {
		return false, nil
	}
	if strings.EqualFold(raw, "Windows") {
		return true, nil
	}
	return false, status.Errorf(codes.InvalidArgument, "unsupported %s %q", key, raw)
}

func aksAgentPoolPriority(tags map[string]string, key string) (string, error) {
	raw := pulumiTag(tags, key)
	if raw == "" || strings.EqualFold(raw, "Regular") {
		return "", nil
	}
	if strings.EqualFold(raw, vmPrioritySpot) {
		return vmPrioritySpot, nil
	}
	return "", status.Errorf(codes.InvalidArgument, "unsupported %s %q", key, raw)
}

func aksAgentPoolCount(tags map[string]string, prefix, name string) (int, string, error) {
	autoScaling := strings.EqualFold(pulumiTag(tags, prefix+"enableAutoScaling"), "true")

	countVal, hasCount, err := parseOptionalNonNegativeInt(tags, prefix+"count")
	if err != nil {
		return 0, "", err
	}
	minVal, hasMin, err := parseOptionalNonNegativeInt(tags, prefix+"minCount")
	if err != nil {
		return 0, "", err
	}
	maxVal, hasMax, err := parseOptionalNonNegativeInt(tags, prefix+"maxCount")
	if err != nil {
		return 0, "", err
	}

	var count int
	var notes []string
	switch {
	case hasCount:
		count = countVal
	case autoScaling && hasMin:
		count = minVal
	default:
		count = aksDefaultPoolCount
		notes = append(notes, fmt.Sprintf("pool %s count not set; priced at Azure's default of 1 node", name))
	}

	if autoScaling {
		notes = append(notes, aksAutoscaleNote(name, count, minVal, hasMin, maxVal, hasMax))
	}
	return count, strings.Join(notes, "; "), nil
}

func aksAutoscaleNote(name string, count, minVal int, hasMin bool, maxVal int, hasMax bool) string {
	switch {
	case hasMin && hasMax:
		return fmt.Sprintf("pool %s autoscales %d-%d nodes; priced at %d", name, minVal, maxVal, count)
	case hasMin:
		return fmt.Sprintf("pool %s autoscales from %d nodes; priced at %d", name, minVal, count)
	case hasMax:
		return fmt.Sprintf("pool %s autoscales up to %d nodes; priced at %d", name, maxVal, count)
	default:
		return fmt.Sprintf("pool %s autoscales; priced at %d", name, count)
	}
}

func parseOptionalNonNegativeInt(tags map[string]string, key string) (int, bool, error) {
	raw := pulumiTag(tags, key)
	if raw == "" {
		return 0, false, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < 0 {
		return 0, true, status.Errorf(codes.InvalidArgument, "invalid %s %q", key, raw)
	}
	return value, true, nil
}

// countCollapsedPoolEntries counts top-level comma-separated entries in the
// collapsed agentPoolProfiles tag while ignoring commas inside nested map[...].
func countCollapsedPoolEntries(raw string) int {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "[]" || trimmed == formattedNil || trimmed == pulumiUnknownValue {
		return 0
	}
	depth := 0
	count := 1
	for _, r := range trimmed {
		switch r {
		case '[':
			depth++
		case ']':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				count++
			}
		}
	}
	return count
}
