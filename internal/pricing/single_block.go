package pricing

import (
	"maps"
	"strings"
)

const (
	firstBlockEntry  = "0"
	secondBlockEntry = "1"
)

// isSingleBlock reports whether name is a nested block that Pulumi sends as an
// object and Terraform as a list of one. Real lists such as zones and
// agentPoolProfiles also have numeric keys, so the names are fixed.
func isSingleBlock(name string) bool {
	switch name {
	case tagSKU, "autoscaleConfiguration", "highAvailability", "storage", "model":
		return true
	default:
		return false
	}
}

// singleBlockKey returns the object key (sku.capacity) and the block name for a
// Terraform block key (sku.0.capacity).
func singleBlockKey(key string) (string, string, bool) {
	block, rest, _ := strings.Cut(key, ".")
	entry, field, nested := strings.Cut(rest, ".")
	if !nested || entry != firstBlockEntry || !isSingleBlock(block) {
		return "", "", false
	}
	return block + "." + field, block, true
}

func hasIndexedBlock(tags map[string]string) bool {
	for key := range tags {
		if _, _, ok := singleBlockKey(key); ok {
			return true
		}
	}
	return false
}

// withSingleBlockTags returns tags with sku.0.capacity also present as
// sku.capacity, for each block isSingleBlock names. A key that is already there
// wins, and a block with a second entry is left as the list it is. tags is not
// modified.
func withSingleBlockTags(tags map[string]string) map[string]string {
	if !hasIndexedBlock(tags) {
		return tags
	}
	out := maps.Clone(tags)
	for key, value := range tags {
		objectKey, block, ok := singleBlockKey(key)
		if !ok || hasSecondEntry(tags, block) {
			continue
		}
		if _, exists := tags[objectKey]; !exists {
			out[objectKey] = value
		}
	}
	return out
}

func hasSecondEntry(tags map[string]string, block string) bool {
	second := block + "." + secondBlockEntry
	for key := range tags {
		if key == second || strings.HasPrefix(key, second+".") {
			return true
		}
	}
	return false
}
