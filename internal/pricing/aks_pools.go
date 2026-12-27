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

	aksDefaultNodePoolTag  = "defaultNodePool"
	aksDefaultNodePoolName = "default"
)

// Usage inputs that set an AKS node count, as GetPricingSpec names them.
const (
	aksTagPoolCountInput     = "node_pool_N_count"
	aksAgentPoolCountInput   = aksAgentPoolProfilesPrefix + "N.count"
	aksDefaultPoolCountInput = aksDefaultNodePoolTag + ".nodeCount"
)

// aksCountFields names the node count properties of one pool shape.
// zeroIsUnset is for the default pool: Azure requires at least one node there,
// and Terraform state writes 0 for a number that was not set.
type aksCountFields struct {
	count       string
	autoScaling []string
	zeroIsUnset bool
}

func aksAgentPoolCountFields() aksCountFields {
	return aksCountFields{count: "count", autoScaling: []string{"enableAutoScaling"}}
}

// aksDefaultPoolCountFields also reads enableAutoScaling, the name azurerm 3.x
// and pulumi-azure 5.x use.
func aksDefaultPoolCountFields() aksCountFields {
	return aksCountFields{
		count:       "nodeCount",
		autoScaling: []string{"autoScalingEnabled", "enableAutoScaling"},
		zeroIsUnset: true,
	}
}

// aksDefaultNodePool reads the default node pool of a classic Pulumi or
// Terraform cluster. Pulumi sends an object (defaultNodePool.vmSize), and
// Terraform a list of one block (defaultNodePool.0.vmSize). The provider
// schemas allow no Spot default pool, and name Windows only in osSku. A pool that
// a Terraform plan lists as unknown is refused, because the cluster has nodes.
func aksDefaultNodePool(tags map[string]string) ([]aksPool, error) {
	if !hasBlockTag(tags, aksDefaultNodePoolTag) {
		if terraformUnknown(tags, aksDefaultNodePoolTag) {
			return nil, status.Errorf(codes.InvalidArgument,
				"%s is not known until apply, so the cluster's nodes cannot be priced", aksDefaultNodePoolTag)
		}
		return nil, nil
	}
	prefix := aksDefaultNodePoolTag + "."
	if hasBlockTag(tags, prefix+"0") {
		prefix += "0."
	}

	vmSizeKey := prefix + "vmSize"
	vmSize := pulumiTag(tags, vmSizeKey)
	if vmSize == "" {
		return nil, status.Errorf(codes.InvalidArgument, "missing %s", vmSizeKey)
	}
	name := pulumiTag(tags, prefix+"name")
	if name == "" {
		name = aksDefaultNodePoolName
	}
	count, note, err := aksInlinePoolCount(tags, prefix, name, aksDefaultPoolCountFields())
	if err != nil {
		return nil, err
	}
	return []aksPool{{
		name:    name,
		sku:     vmSize,
		count:   count,
		windows: strings.HasPrefix(strings.ToLower(pulumiTag(tags, prefix+"osSku")), "windows"),
		note:    note,
	}}, nil
}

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
	count, note, err := aksInlinePoolCount(tags, prefix, name, aksAgentPoolCountFields())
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

// aksInlinePoolCount is the node count when set, else the autoscaling minimum,
// else one node with a note.
func aksInlinePoolCount(
	tags map[string]string,
	prefix, name string,
	fields aksCountFields,
) (int, string, error) {
	autoScaling := false
	for _, field := range fields.autoScaling {
		autoScaling = autoScaling || strings.EqualFold(pulumiTag(tags, prefix+field), "true")
	}

	countVal, hasCount, err := parseOptionalNonNegativeInt(tags, prefix+fields.count)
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

	if fields.zeroIsUnset {
		hasCount = countVal > 0
		hasMin = minVal > 0
		hasMax = maxVal > 0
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
