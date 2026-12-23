package main

import (
	"fmt"
	"strconv"
	"strings"

	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
)

const (
	envSupportPolicy             = "FINFOCUS_PLUGIN_AZURE_PUBLIC_SUPPORT_POLICY"
	envSupportUpgradeHorizonDays = "FINFOCUS_SUPPORT_UPGRADE_HORIZON_DAYS"

	defaultSupportUpgradeHorizonDays = 90
	maxSupportUpgradeHorizonDays     = 36500
)

type supportPolicyConfig struct {
	enabled     bool
	severity    finfocusv1.PolicySeverity
	horizonDays int
}

func loadSupportPolicyConfig(getenv func(string) string) (supportPolicyConfig, error) {
	severity, enabled, err := parseSupportPolicy(getenv(envSupportPolicy))
	if err != nil {
		return supportPolicyConfig{}, err
	}
	if !enabled {
		return supportPolicyConfig{}, nil
	}
	horizonDays, err := parseSupportUpgradeHorizonDays(getenv(envSupportUpgradeHorizonDays))
	if err != nil {
		return supportPolicyConfig{}, err
	}
	return supportPolicyConfig{
		enabled:     true,
		severity:    severity,
		horizonDays: horizonDays,
	}, nil
}

func parseSupportPolicy(raw string) (finfocusv1.PolicySeverity, bool, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "off":
		return finfocusv1.PolicySeverity_POLICY_SEVERITY_UNSPECIFIED, false, nil
	case "advisory":
		return finfocusv1.PolicySeverity_POLICY_SEVERITY_ADVISORY, true, nil
	case "mandatory":
		return finfocusv1.PolicySeverity_POLICY_SEVERITY_MANDATORY, true, nil
	default:
		return finfocusv1.PolicySeverity_POLICY_SEVERITY_UNSPECIFIED, false, fmt.Errorf(
			"invalid %s %q: must be one of off, advisory, mandatory",
			envSupportPolicy,
			raw,
		)
	}
}

func parseSupportUpgradeHorizonDays(raw string) (int, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return defaultSupportUpgradeHorizonDays, nil
	}
	if strings.HasPrefix(trimmed, "-") || strings.HasPrefix(trimmed, "+") {
		return 0, fmt.Errorf(
			"invalid %s %q: must be whole days between 0 and %d",
			envSupportUpgradeHorizonDays,
			raw,
			maxSupportUpgradeHorizonDays,
		)
	}
	days, err := strconv.Atoi(trimmed)
	if err != nil || days < 0 || days > maxSupportUpgradeHorizonDays {
		return 0, fmt.Errorf(
			"invalid %s %q: must be whole days between 0 and %d",
			envSupportUpgradeHorizonDays,
			raw,
			maxSupportUpgradeHorizonDays,
		)
	}
	return days, nil
}
