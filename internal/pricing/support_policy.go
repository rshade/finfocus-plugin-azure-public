package pricing

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/rs/zerolog"
	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/rshade/finfocus-plugin-azure-public/internal/logging"
)

const (
	aksSupportPolicyRuleID = "azure-aks-support"
	azureNativeAKSType     = "azure-native:containerservice:managedcluster"

	hoursPerDay       = 24
	versionPartsMinor = 2
	versionPartsPatch = 3

	aksPlanNoteOn      = "cluster is on the Long Term Support plan"
	aksPlanNoteOff     = "cluster is not on the Long Term Support plan"
	aksPlanNoteUnknown = "Long Term Support plan is not known at preview"
)

var (
	_ pluginsdk.Plugin                  = (*SupportPolicyPlugin)(nil)
	_ pluginsdk.PolicySourceProvider    = (*SupportPolicyPlugin)(nil)
	_ pluginsdk.PluginInfoProvider      = (*SupportPolicyPlugin)(nil)
	_ pluginsdk.RecommendationsProvider = (*SupportPolicyPlugin)(nil)
)

// SupportPolicyPlugin wraps Calculator to serve PolicySourceService for the
// azure-aks-support rule when enabled by process configuration. Calculator
// itself does not implement PolicySourceProvider so the SDK leaves the service
// unregistered when the policy is off.
type SupportPolicyPlugin struct {
	*Calculator

	severity    finfocusv1.PolicySeverity
	horizonDays int
	now         func() time.Time
}

// NewSupportPolicyPlugin wraps calc to serve PolicySourceService with the
// given failure severity and upgrade horizon in whole UTC days.
// When clock is nil, time.Now is used.
func NewSupportPolicyPlugin(
	calc *Calculator,
	severity finfocusv1.PolicySeverity,
	horizonDays int,
	clock func() time.Time,
) *SupportPolicyPlugin {
	if clock == nil {
		clock = time.Now
	}
	return &SupportPolicyPlugin{
		Calculator:  calc,
		severity:    severity,
		horizonDays: horizonDays,
		now:         clock,
	}
}

// SupportPolicyPluginInfo returns the plugin metadata advertised when the
// optional AKS support policy service is enabled. It allocates a fresh
// capability slice so PluginCapabilities is never mutated.
func SupportPolicyPluginInfo() *pluginsdk.PluginInfo {
	info := PluginInfo()
	caps := make([]finfocusv1.PluginCapability, 0, len(info.Capabilities)+1)
	caps = append(caps, info.Capabilities...)
	caps = append(caps, finfocusv1.PluginCapability_PLUGIN_CAPABILITY_POLICY_SOURCE)
	info.Capabilities = caps
	return info
}

// GetPluginInfo returns plugin metadata including PLUGIN_CAPABILITY_POLICY_SOURCE.
func (p *SupportPolicyPlugin) GetPluginInfo(
	ctx context.Context,
	_ *finfocusv1.GetPluginInfoRequest,
) (*finfocusv1.GetPluginInfoResponse, error) {
	log := logging.RequestLogger(ctx, p.policyLogger())
	log.Info().Msg("handling GetPluginInfo request")

	info := SupportPolicyPluginInfo()
	return &finfocusv1.GetPluginInfoResponse{
		Name:         info.Name,
		Version:      info.Version,
		SpecVersion:  info.SpecVersion,
		Providers:    info.Providers,
		Metadata:     info.Metadata,
		Capabilities: info.Capabilities,
	}, nil
}

type policyOutcomeCounts struct {
	pass          int
	fail          int
	notApplicable int
	unknown       int
}

// EvaluatePolicies evaluates the azure-aks-support rule for each resource in
// req in order without making any outbound HTTP requests.
func (p *SupportPolicyPlugin) EvaluatePolicies(
	ctx context.Context,
	req *finfocusv1.EvaluatePoliciesRequest,
) (*finfocusv1.EvaluatePoliciesResponse, error) {
	if err := pluginsdk.ValidateEvaluatePoliciesRequest(req); err != nil {
		return nil, err
	}

	now := p.currentTimeUTC()
	cutoff := now.Add(time.Duration(p.horizonDays) * hoursPerDay * time.Hour)

	resources := req.GetResources()
	results := make([]*finfocusv1.PolicyResult, len(resources))
	var counts policyOutcomeCounts
	for i, resource := range resources {
		res, outcome := p.evaluateResource(resource, now, cutoff)
		results[i] = res
		switch outcome {
		case finfocusv1.PolicyOutcome_POLICY_OUTCOME_PASS:
			counts.pass++
		case finfocusv1.PolicyOutcome_POLICY_OUTCOME_FAIL:
			counts.fail++
		case finfocusv1.PolicyOutcome_POLICY_OUTCOME_NOT_APPLICABLE:
			counts.notApplicable++
		case finfocusv1.PolicyOutcome_POLICY_OUTCOME_UNSPECIFIED:
			counts.unknown++
		}
	}

	log := logging.RequestLogger(ctx, p.policyLogger())
	log.Info().
		Int("resource_count", len(resources)).
		Int("pass_count", counts.pass).
		Int("fail_count", counts.fail).
		Int("not_applicable_count", counts.notApplicable).
		Int("unknown_count", counts.unknown).
		Msg("handling EvaluatePolicies request")

	return &finfocusv1.EvaluatePoliciesResponse{Results: results}, nil
}

func (p *SupportPolicyPlugin) policyLogger() zerolog.Logger {
	if p == nil || p.Calculator == nil {
		return zerolog.Nop()
	}
	return p.logger
}

func (p *SupportPolicyPlugin) currentTimeUTC() time.Time {
	if p != nil && p.now != nil {
		return p.now().UTC()
	}
	return time.Now().UTC()
}

func (p *SupportPolicyPlugin) evaluateResource(
	resource *finfocusv1.ResourceDescriptor,
	now, cutoff time.Time,
) (*finfocusv1.PolicyResult, finfocusv1.PolicyOutcome) {
	if !acceptedAzureProvider(resource.GetProvider()) {
		return policyOutcomeResult(
			finfocusv1.PolicyOutcome_POLICY_OUTCOME_NOT_APPLICABLE,
			finfocusv1.PolicySeverity_POLICY_SEVERITY_UNSPECIFIED,
			"provider is not Azure",
		), finfocusv1.PolicyOutcome_POLICY_OUTCOME_NOT_APPLICABLE
	}
	if !isAzureNativeAKSManagedCluster(resource.GetResourceType()) {
		return policyOutcomeResult(
			finfocusv1.PolicyOutcome_POLICY_OUTCOME_NOT_APPLICABLE,
			finfocusv1.PolicySeverity_POLICY_SEVERITY_UNSPECIFIED,
			"resource is not an azure-native AKS managed cluster",
		), finfocusv1.PolicyOutcome_POLICY_OUTCOME_NOT_APPLICABLE
	}

	version, ok := aksPolicyKubernetesVersion(resource)
	if !ok {
		return &finfocusv1.PolicyResult{}, finfocusv1.PolicyOutcome_POLICY_OUTCOME_UNSPECIFIED
	}
	minor, ok := parseKubernetesMinorVersion(version)
	if !ok {
		return &finfocusv1.PolicyResult{}, finfocusv1.PolicyOutcome_POLICY_OUTCOME_UNSPECIFIED
	}
	lastDay, ok := aksLastSupportedDay(minor)
	if !ok {
		return &finfocusv1.PolicyResult{}, finfocusv1.PolicyOutcome_POLICY_OUTCOME_UNSPECIFIED
	}

	endInstant := lastDay.AddDate(0, 0, 1)
	lastDayStr := lastDay.Format(time.DateOnly)

	if !now.Before(endInstant) {
		msg := fmt.Sprintf(
			"Kubernetes version %s left AKS community support on %s; %s",
			version,
			lastDayStr,
			aksSupportPlanNote(resource),
		)
		return policyOutcomeResult(
			finfocusv1.PolicyOutcome_POLICY_OUTCOME_FAIL,
			p.severity,
			msg,
		), finfocusv1.PolicyOutcome_POLICY_OUTCOME_FAIL
	}
	if !endInstant.After(cutoff) {
		msg := fmt.Sprintf(
			"Kubernetes version %s leaves AKS community support on %s; %s",
			version,
			lastDayStr,
			aksSupportPlanNote(resource),
		)
		return policyOutcomeResult(
			finfocusv1.PolicyOutcome_POLICY_OUTCOME_FAIL,
			p.severity,
			msg,
		), finfocusv1.PolicyOutcome_POLICY_OUTCOME_FAIL
	}

	msg := fmt.Sprintf(
		"Kubernetes version %s is within AKS community support through %s",
		version,
		lastDayStr,
	)
	return policyOutcomeResult(
		finfocusv1.PolicyOutcome_POLICY_OUTCOME_PASS,
		finfocusv1.PolicySeverity_POLICY_SEVERITY_UNSPECIFIED,
		msg,
	), finfocusv1.PolicyOutcome_POLICY_OUTCOME_PASS
}

func policyOutcomeResult(
	outcome finfocusv1.PolicyOutcome,
	severity finfocusv1.PolicySeverity,
	message string,
) *finfocusv1.PolicyResult {
	return &finfocusv1.PolicyResult{
		Result: &finfocusv1.PolicyResult_Evaluation{
			Evaluation: &finfocusv1.PolicyEvaluation{
				Outcomes: []*finfocusv1.PolicyRuleOutcome{
					{
						RuleId:   aksSupportPolicyRuleID,
						Outcome:  outcome,
						Severity: severity,
						Message:  message,
					},
				},
			},
		},
	}
}

func isAzureNativeAKSManagedCluster(resourceType string) bool {
	return strings.ToLower(strings.TrimSpace(resourceType)) == azureNativeAKSType
}

// aksPolicyKubernetesVersion reads kubernetesVersion from attributes when that
// key is present, otherwise from tags. A present attribute that is null, empty,
// unknown, or not a string never falls back to tags.
func aksPolicyKubernetesVersion(resource *finfocusv1.ResourceDescriptor) (string, bool) {
	if attrs := resource.GetAttributes(); attrs != nil {
		if val, present := attrs.GetFields()[aksKubernetesVersionTag]; present {
			sv, ok := val.GetKind().(*structpb.Value_StringValue)
			if !ok || sv.StringValue == "" || sv.StringValue == pulumiUnknownValue {
				return "", false
			}
			return sv.StringValue, true
		}
	}
	raw, present := resource.GetTags()[aksKubernetesVersionTag]
	if !present || raw == "" || raw == pulumiUnknownValue {
		return "", false
	}
	return raw, true
}

// parseKubernetesMinorVersion accepts only MAJOR.MINOR or MAJOR.MINOR.PATCH
// with plain decimal digits and no leading zeros on multi-digit components.
func parseKubernetesMinorVersion(version string) (string, bool) {
	parts := strings.Split(version, ".")
	if len(parts) != versionPartsMinor && len(parts) != versionPartsPatch {
		return "", false
	}
	for _, part := range parts {
		if !isPlainDecimalDigits(part) {
			return "", false
		}
	}
	return parts[0] + "." + parts[1], true
}

func isPlainDecimalDigits(s string) bool {
	if len(s) == 0 {
		return false
	}
	if len(s) > 1 && s[0] == '0' {
		return false
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func aksSupportPlanNote(resource *finfocusv1.ResourceDescriptor) string {
	if attrs := resource.GetAttributes(); attrs != nil {
		if val, present := attrs.GetFields()[aksSupportPlanTag]; present {
			sv, ok := val.GetKind().(*structpb.Value_StringValue)
			if !ok {
				return aksPlanNoteOff
			}
			return classifySupportPlan(sv.StringValue)
		}
	}
	return classifySupportPlan(resource.GetTags()[aksSupportPlanTag])
}

func classifySupportPlan(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == pulumiUnknownValue {
		return aksPlanNoteUnknown
	}
	if strings.EqualFold(trimmed, aksSupportPlanLTS) {
		return aksPlanNoteOn
	}
	return aksPlanNoteOff
}
