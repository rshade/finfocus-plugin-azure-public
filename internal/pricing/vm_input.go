package pricing

import (
	"fmt"
	"strconv"
	"strings"

	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// vmSKU reads the size the real Pulumi providers send. The descriptor Sku
// wins. Classic Linux and Windows VMs use size. Native VMs use
// hardwareProfile.vmSize, which today's core flattens to the tag
// hardwareProfile. Scale sets use sku.name or skuName when Sku is empty.
func vmSKU(resource *finfocusv1.ResourceDescriptor) string {
	if resource == nil {
		return ""
	}
	if sku := strings.TrimSpace(resource.GetSku()); sku != "" {
		return sku
	}
	tags := resource.GetTags()
	if sku := firstNonEmptyTag(
		tags,
		"sku",
		"vmSize",
		"armSkuName",
		"size",
		"hardwareProfile.vmSize",
		"sku.name",
		"skuName",
	); sku != "" {
		return sku
	}
	profile := strings.TrimSpace(tags["hardwareProfile"])
	if profile == "" || strings.Contains(profile, " ") || strings.Contains(profile, "map[") {
		return ""
	}
	return profile
}

// vmOSWindows reports a Windows guest. Classic uses the token. Native VMs use
// osProfile.windowsConfiguration (including the collapsed osProfile string).
// Native scale sets use the same block or storageProfile.osDisk.osType under
// virtualMachineProfile; its collapsed text is not read, because it cannot be
// told from a user string. Legacy VMs use osProfileWindowsConfig. An unset or
// empty-list block is not a Windows guest.
func vmOSWindows(resource *finfocusv1.ResourceDescriptor) bool {
	if resource == nil {
		return false
	}
	lower := strings.ToLower(resource.GetResourceType())
	if isWindowsVirtualMachineResourceType(lower) ||
		resourceSegment(lower, "compute/windowsvirtualmachinescaleset") {
		return true
	}
	tags := resource.GetTags()
	return hasBlockTag(tags, "osProfileWindowsConfig") ||
		hasBlockTag(tags, "osProfile.windowsConfiguration") ||
		hasBlockTag(tags, "osProfile.0.windowsConfiguration") ||
		hasBlockTag(tags, "virtualMachineProfile.osProfile.windowsConfiguration") ||
		strings.EqualFold(pulumiTag(tags, "virtualMachineProfile.storageProfile.osDisk.osType"), "Windows") ||
		collapsedProfileHasWindows(tags["osProfile"])
}

// hasBlockTag reports whether a nested block was set. A block whose only field
// is empty collapses to an empty string but still has a dotted child tag.
func hasBlockTag(tags map[string]string, key string) bool {
	if value := strings.TrimSpace(tags[key]); value != "" && value != formattedNil && value != "[]" {
		return true
	}
	for tag, value := range tags {
		if strings.HasPrefix(tag, key+".") && value != formattedNil {
			return true
		}
	}
	return false
}

// collapsedProfileHasWindows reads osProfile as the core prints it, such as
// map[linuxConfiguration:[map[...]] windowsConfiguration:[]]. A key follows
// "map[" or a space, unlike most values that hold the same text. Go prints map
// keys sorted, and no osProfile key sorts after windowsConfiguration, so the
// last match is the block. The text has no escaping: a value that itself holds
// a space and the key cannot be told from a block when no block follows it.
func collapsedProfileHasWindows(profile string) bool {
	const key = "windowsconfiguration:"
	lower := strings.ToLower(profile)
	start := max(strings.LastIndex(lower, "map["+key), strings.LastIndex(lower, " "+key))
	if start < 0 {
		return false
	}
	_, value, _ := strings.Cut(lower[start:], key)
	return !strings.HasPrefix(value, "[]") && !strings.HasPrefix(value, formattedNil)
}

// vmHybridLicense reports Windows_Server or Windows_Client on a Windows VM or
// scale set. Top-level licenseType wins over virtualMachineProfile.licenseType;
// the Pulumi unknown placeholder reads as not set. Those values are Hybrid
// Benefit: the licence is already paid, so the compute rate is the base (Linux)
// rate. The returned name is the note's license word.
func vmHybridLicense(resource *finfocusv1.ResourceDescriptor) (string, bool) {
	if !vmOSWindows(resource) {
		return "", false
	}
	raw := pulumiTag(resource.GetTags(), "licenseType", "virtualMachineProfile.licenseType")
	switch strings.ToLower(raw) {
	case "windows_server":
		return "Windows_Server", true
	case "windows_client":
		return "Windows_Client", true
	default:
		return "", false
	}
}

func azureHybridBenefitNote(license, effect string) string {
	return fmt.Sprintf(
		"licenseType %s is Azure Hybrid Benefit: the licence is already paid, %s",
		license,
		effect,
	)
}

func hybridBenefitNote(license string) string {
	return azureHybridBenefitNote(
		license,
		"so the compute rate is the base (Linux) rate. Confidence Medium "+
			"(Azure documentation, not verified against the Calculator)",
	)
}

// vmInstanceCount reads classic instances, then native sku.capacity.
// A missing count is one instance. The core drops sku.capacity when it
// collapses an object sku to its name.
func vmInstanceCount(tags map[string]string) (int, error) {
	raw := firstNonEmptyTag(tags, "instances", "sku.capacity")
	if raw == "" {
		return 1, nil
	}
	count, err := strconv.Atoi(raw)
	if err != nil || count < 0 {
		return 0, status.Errorf(codes.InvalidArgument, "unsupported instance count %q", raw)
	}
	return count, nil
}

func vmQuoteDetail(spot bool, service, sku, region, license string, count int) string {
	detail := vmBillingDetail(spot, service, sku, region)
	if count > 1 {
		detail = fmt.Sprintf("%s, %d instances", detail, count)
	}
	if license != "" {
		detail += ". " + hybridBenefitNote(license)
	}
	return detail
}

// vmPriorityRaw is the top-level priority, else the scale set profile priority.
// Top-level wins. virtualMachineProfile.priority is the native scale set path.
func vmPriorityRaw(tags map[string]string) string {
	if tags == nil {
		return ""
	}
	if priority := strings.TrimSpace(tags["priority"]); priority != "" && priority != formattedNil {
		return priority
	}
	return tags["virtualMachineProfile.priority"]
}
