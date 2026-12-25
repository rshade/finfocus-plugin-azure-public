package pricing

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	plugintesting "github.com/rshade/finfocus-spec/sdk/go/testing"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func fixedClock(t time.Time) func() time.Time {
	return func() time.Time { return t }
}

func nativeAKSDescriptor(
	provider, resourceType string,
	attrs map[string]any,
	tags map[string]string,
) *finfocusv1.ResourceDescriptor {
	desc := &finfocusv1.ResourceDescriptor{
		Provider:     provider,
		ResourceType: resourceType,
		Tags:         tags,
	}
	if attrs != nil {
		s, err := structpb.NewStruct(attrs)
		if err != nil {
			panic(err)
		}
		desc.Attributes = s
	}
	return desc
}

func mustSingleOutcome(
	t *testing.T,
	resp *finfocusv1.EvaluatePoliciesResponse,
	req *finfocusv1.EvaluatePoliciesRequest,
) *finfocusv1.PolicyRuleOutcome {
	t.Helper()
	if err := pluginsdk.ValidateEvaluatePoliciesResponse(req, resp); err != nil {
		t.Fatalf("ValidateEvaluatePoliciesResponse() error = %v", err)
	}
	if len(resp.GetResults()) != 1 {
		t.Fatalf("len(results) = %d, want 1", len(resp.GetResults()))
	}
	eval := resp.GetResults()[0].GetEvaluation()
	if eval == nil {
		t.Fatalf("result[0].evaluation = nil, got %v", resp.GetResults()[0])
	}
	if len(eval.GetOutcomes()) != 1 {
		t.Fatalf("len(outcomes) = %d, want 1", len(eval.GetOutcomes()))
	}
	return eval.GetOutcomes()[0]
}

func TestAKSCalendar_RowsAndBoundaries_MatchPublishedDates(t *testing.T) {
	t.Parallel()

	wantRows := []struct {
		minor   string
		lastDay string
	}{
		{"1.29", "2025-03-31"},
		{"1.30", "2025-08-22"},
		{"1.31", "2025-11-01"},
		{"1.32", "2026-03-31"},
		{"1.33", "2026-07-31"},
		{"1.34", "2026-11-30"},
		{"1.35", "2027-03-31"},
		{"1.36", "2027-06-30"},
		{"1.37", "2027-10-31"},
	}

	if len(aksSupportCalendar) != len(wantRows) {
		t.Fatalf("len(aksSupportCalendar) = %d, want %d", len(aksSupportCalendar), len(wantRows))
	}

	for _, row := range wantRows {
		t.Run(row.minor, func(t *testing.T) {
			t.Parallel()

			lastDate, err := time.Parse(time.DateOnly, row.lastDay)
			if err != nil {
				t.Fatalf("parse date %q: %v", row.lastDay, err)
			}
			endInstant := lastDate.UTC().AddDate(0, 0, 1)
			lastNanosecond := endInstant.Add(-time.Nanosecond)

			desc := nativeAKSDescriptor(
				"azure",
				"azure-native:containerservice:ManagedCluster",
				map[string]any{"kubernetesVersion": row.minor},
				nil,
			)
			req := &finfocusv1.EvaluatePoliciesRequest{Resources: []*finfocusv1.ResourceDescriptor{desc}}

			// 23:59:59.999999999 UTC on the last supported day with horizon 0 -> PASS.
			passPlugin := NewSupportPolicyPlugin(
				NewCalculator(zerolog.Nop()),
				finfocusv1.PolicySeverity_POLICY_SEVERITY_ADVISORY,
				0,
				fixedClock(lastNanosecond),
			)
			passResp, err := passPlugin.EvaluatePolicies(context.Background(), req)
			if err != nil {
				t.Fatalf("EvaluatePolicies(last ns) error = %v", err)
			}
			passOutcome := mustSingleOutcome(t, passResp, req)
			if passOutcome.GetRuleId() != aksSupportPolicyRuleID {
				t.Fatalf("rule_id = %q, want %q", passOutcome.GetRuleId(), aksSupportPolicyRuleID)
			}
			if passOutcome.GetOutcome() != finfocusv1.PolicyOutcome_POLICY_OUTCOME_PASS {
				t.Fatalf(
					"outcome at %s = %s, want PASS",
					lastNanosecond.Format(time.RFC3339Nano),
					passOutcome.GetOutcome(),
				)
			}
			if passOutcome.GetSeverity() != finfocusv1.PolicySeverity_POLICY_SEVERITY_UNSPECIFIED {
				t.Fatalf("severity on PASS = %s, want UNSPECIFIED", passOutcome.GetSeverity())
			}
			if !strings.Contains(passOutcome.GetMessage(), row.minor) ||
				!strings.Contains(passOutcome.GetMessage(), row.lastDay) {
				t.Fatalf(
					"PASS message %q missing version %q or date %q",
					passOutcome.GetMessage(),
					row.minor,
					row.lastDay,
				)
			}

			// 00:00:00 UTC of the next day with horizon 0 -> FAIL ("left").
			failPlugin := NewSupportPolicyPlugin(
				NewCalculator(zerolog.Nop()),
				finfocusv1.PolicySeverity_POLICY_SEVERITY_MANDATORY,
				0,
				fixedClock(endInstant),
			)
			failResp, err := failPlugin.EvaluatePolicies(context.Background(), req)
			if err != nil {
				t.Fatalf("EvaluatePolicies(end instant) error = %v", err)
			}
			failOutcome := mustSingleOutcome(t, failResp, req)
			if failOutcome.GetOutcome() != finfocusv1.PolicyOutcome_POLICY_OUTCOME_FAIL {
				t.Fatalf("outcome at %s = %s, want FAIL", endInstant.Format(time.RFC3339Nano), failOutcome.GetOutcome())
			}
			if failOutcome.GetSeverity() != finfocusv1.PolicySeverity_POLICY_SEVERITY_MANDATORY {
				t.Fatalf("severity = %s, want MANDATORY", failOutcome.GetSeverity())
			}
			msg := failOutcome.GetMessage()
			for _, want := range []string{row.minor, row.lastDay, "left"} {
				if !strings.Contains(msg, want) {
					t.Fatalf("FAIL message %q missing %q", msg, want)
				}
			}
		})
	}

	for _, unlisted := range []string{"1.28", "1.38"} {
		t.Run("unlisted_"+unlisted, func(t *testing.T) {
			t.Parallel()

			plugin := NewSupportPolicyPlugin(
				NewCalculator(zerolog.Nop()),
				finfocusv1.PolicySeverity_POLICY_SEVERITY_MANDATORY,
				90,
				fixedClock(time.Date(2026, time.December, 23, 0, 0, 0, 0, time.UTC)),
			)
			req := &finfocusv1.EvaluatePoliciesRequest{
				Resources: []*finfocusv1.ResourceDescriptor{
					nativeAKSDescriptor(
						"azure",
						"azure-native:containerservice:ManagedCluster",
						map[string]any{"kubernetesVersion": unlisted},
						nil,
					),
				},
			}
			resp, err := plugin.EvaluatePolicies(context.Background(), req)
			if err != nil {
				t.Fatalf("EvaluatePolicies(%s) error = %v", unlisted, err)
			}
			if err := pluginsdk.ValidateEvaluatePoliciesResponse(req, resp); err != nil {
				t.Fatalf("ValidateEvaluatePoliciesResponse() error = %v", err)
			}
			if resp.GetResults()[0].GetResult() != nil {
				t.Fatalf(
					"unlisted version %s gave result %v, want empty PolicyResult{}",
					unlisted,
					resp.GetResults()[0],
				)
			}
		})
	}
}

func TestSupportPolicy_HorizonAndClock_EvaluatesUTCBoundaries(t *testing.T) {
	t.Parallel()

	// 1.35 last supported day is 2027-03-31 -> end instant is 2027-04-01 00:00:00 UTC.
	endInstant := time.Date(2027, time.April, 1, 0, 0, 0, 0, time.UTC)
	horizonDays := 90
	exactCutoffNow := endInstant.Add(-time.Duration(horizonDays) * 24 * time.Hour)
	oneNsBeforeCutoff := exactCutoffNow.Add(-time.Nanosecond)
	lastDayEnd := endInstant.Add(-time.Nanosecond)

	nonUTCLoc := time.FixedZone("UTC-5", -5*3600)
	nonUTCPositiveLoc := time.FixedZone("UTC+9", 9*3600)

	tests := []struct {
		name        string
		now         time.Time
		horizonDays int
		wantOutcome finfocusv1.PolicyOutcome
		wantSubstr  string
	}{
		{
			name:        "end instant exactly at now plus horizon fails with leaves",
			now:         exactCutoffNow,
			horizonDays: horizonDays,
			wantOutcome: finfocusv1.PolicyOutcome_POLICY_OUTCOME_FAIL,
			wantSubstr:  "leaves",
		},
		{
			name:        "end instant one nanosecond beyond now plus horizon passes",
			now:         oneNsBeforeCutoff,
			horizonDays: horizonDays,
			wantOutcome: finfocusv1.PolicyOutcome_POLICY_OUTCOME_PASS,
			wantSubstr:  "2027-03-31",
		},
		{
			name:        "horizon 0 at last nanosecond of last day passes",
			now:         lastDayEnd,
			horizonDays: 0,
			wantOutcome: finfocusv1.PolicyOutcome_POLICY_OUTCOME_PASS,
			wantSubstr:  "2027-03-31",
		},
		{
			name:        "horizon 0 at end instant fails with left",
			now:         endInstant,
			horizonDays: 0,
			wantOutcome: finfocusv1.PolicyOutcome_POLICY_OUTCOME_FAIL,
			wantSubstr:  "left",
		},
		{
			name:        "non-UTC negative offset at last nanosecond passes",
			now:         lastDayEnd.In(nonUTCLoc),
			horizonDays: 0,
			wantOutcome: finfocusv1.PolicyOutcome_POLICY_OUTCOME_PASS,
			wantSubstr:  "2027-03-31",
		},
		{
			name:        "non-UTC negative offset at end instant fails",
			now:         endInstant.In(nonUTCLoc),
			horizonDays: 0,
			wantOutcome: finfocusv1.PolicyOutcome_POLICY_OUTCOME_FAIL,
			wantSubstr:  "left",
		},
		{
			name:        "non-UTC positive offset at exact horizon fails with leaves",
			now:         exactCutoffNow.In(nonUTCPositiveLoc),
			horizonDays: horizonDays,
			wantOutcome: finfocusv1.PolicyOutcome_POLICY_OUTCOME_FAIL,
			wantSubstr:  "leaves",
		},
		{
			name:        "non-UTC positive offset one ns beyond horizon passes",
			now:         oneNsBeforeCutoff.In(nonUTCPositiveLoc),
			horizonDays: horizonDays,
			wantOutcome: finfocusv1.PolicyOutcome_POLICY_OUTCOME_PASS,
			wantSubstr:  "2027-03-31",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			plugin := NewSupportPolicyPlugin(
				NewCalculator(zerolog.Nop()),
				finfocusv1.PolicySeverity_POLICY_SEVERITY_ADVISORY,
				tt.horizonDays,
				fixedClock(tt.now),
			)
			req := &finfocusv1.EvaluatePoliciesRequest{
				Resources: []*finfocusv1.ResourceDescriptor{
					nativeAKSDescriptor(
						"azure",
						"azure-native:containerservice:ManagedCluster",
						map[string]any{"kubernetesVersion": "1.35.2"},
						nil,
					),
				},
			}
			resp, err := plugin.EvaluatePolicies(context.Background(), req)
			if err != nil {
				t.Fatalf("EvaluatePolicies() error = %v", err)
			}
			outcome := mustSingleOutcome(t, resp, req)
			if outcome.GetOutcome() != tt.wantOutcome {
				t.Fatalf("outcome = %s, want %s (msg=%q)", outcome.GetOutcome(), tt.wantOutcome, outcome.GetMessage())
			}
			if !strings.Contains(outcome.GetMessage(), tt.wantSubstr) {
				t.Fatalf("message %q missing %q", outcome.GetMessage(), tt.wantSubstr)
			}
			if !strings.Contains(outcome.GetMessage(), "1.35.2") {
				t.Fatalf("message %q missing version as given 1.35.2", outcome.GetMessage())
			}
		})
	}

	t.Run("clock is read once per call across a batch", func(t *testing.T) {
		t.Parallel()

		var calls atomic.Int32
		plugin := NewSupportPolicyPlugin(
			NewCalculator(zerolog.Nop()),
			finfocusv1.PolicySeverity_POLICY_SEVERITY_ADVISORY,
			90,
			func() time.Time {
				calls.Add(1)
				return time.Date(2026, time.December, 23, 0, 0, 0, 0, time.UTC)
			},
		)
		req := &finfocusv1.EvaluatePoliciesRequest{
			Resources: []*finfocusv1.ResourceDescriptor{
				nativeAKSDescriptor(
					"azure",
					"azure-native:containerservice:ManagedCluster",
					map[string]any{"kubernetesVersion": "1.30"},
					nil,
				),
				nativeAKSDescriptor(
					"azure",
					"azure-native:containerservice:ManagedCluster",
					map[string]any{"kubernetesVersion": "1.35"},
					nil,
				),
				nativeAKSDescriptor(
					"azure",
					"azure-native:containerservice:ManagedCluster",
					map[string]any{"kubernetesVersion": "1.37"},
					nil,
				),
			},
		}
		if _, err := plugin.EvaluatePolicies(context.Background(), req); err != nil {
			t.Fatalf("EvaluatePolicies() error = %v", err)
		}
		if got := calls.Load(); got != 1 {
			t.Fatalf("clock calls = %d, want 1", got)
		}
	})
}

func TestSupportPolicy_VersionReadingAndMalformedInputs_ReturnsUnknownWithoutFallback(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.December, 23, 0, 0, 0, 0, time.UTC)
	plugin := NewSupportPolicyPlugin(
		NewCalculator(zerolog.Nop()),
		finfocusv1.PolicySeverity_POLICY_SEVERITY_MANDATORY,
		90,
		fixedClock(now),
	)

	t.Run("valid versions from attributes, tags, and patch versions", func(t *testing.T) {
		t.Parallel()

		tests := []struct {
			name        string
			attrs       map[string]any
			tags        map[string]string
			wantVersion string
			wantDate    string
			wantOutcome finfocusv1.PolicyOutcome
		}{
			{
				name:        "patch version in attributes",
				attrs:       map[string]any{"kubernetesVersion": "1.30.12"},
				wantVersion: "1.30.12",
				wantDate:    "2025-08-22",
				wantOutcome: finfocusv1.PolicyOutcome_POLICY_OUTCOME_FAIL,
			},
			{
				name:        "patch zero in attributes",
				attrs:       map[string]any{"kubernetesVersion": "1.37.0"},
				wantVersion: "1.37.0",
				wantDate:    "2027-10-31",
				wantOutcome: finfocusv1.PolicyOutcome_POLICY_OUTCOME_PASS,
			},
			{
				name:        "tag used when attribute absent",
				tags:        map[string]string{"kubernetesVersion": "1.31.4"},
				wantVersion: "1.31.4",
				wantDate:    "2025-11-01",
				wantOutcome: finfocusv1.PolicyOutcome_POLICY_OUTCOME_FAIL,
			},
			{
				name:        "attribute wins over tag",
				attrs:       map[string]any{"kubernetesVersion": "1.37.1"},
				tags:        map[string]string{"kubernetesVersion": "1.29.0"},
				wantVersion: "1.37.1",
				wantDate:    "2027-10-31",
				wantOutcome: finfocusv1.PolicyOutcome_POLICY_OUTCOME_PASS,
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				t.Parallel()
				req := &finfocusv1.EvaluatePoliciesRequest{
					Resources: []*finfocusv1.ResourceDescriptor{
						nativeAKSDescriptor("azure", "azure-native:containerservice:ManagedCluster", tt.attrs, tt.tags),
					},
				}
				resp, err := plugin.EvaluatePolicies(context.Background(), req)
				if err != nil {
					t.Fatalf("EvaluatePolicies() error = %v", err)
				}
				outcome := mustSingleOutcome(t, resp, req)
				if outcome.GetOutcome() != tt.wantOutcome {
					t.Fatalf("outcome = %s, want %s", outcome.GetOutcome(), tt.wantOutcome)
				}
				if !strings.Contains(outcome.GetMessage(), tt.wantVersion) {
					t.Fatalf("message %q missing version %q", outcome.GetMessage(), tt.wantVersion)
				}
				if !strings.Contains(outcome.GetMessage(), tt.wantDate) {
					t.Fatalf("message %q missing date %q", outcome.GetMessage(), tt.wantDate)
				}
			})
		}
	})

	// Every unknown/malformed attribute case sets a valid tag alongside to prove
	// there is never a fallback to tags when the attribute key is present.
	validTag := map[string]string{"kubernetesVersion": "1.30"}
	unknownCases := []struct {
		name  string
		attrs map[string]any
		tags  map[string]string
	}{
		{name: "missing everywhere"},
		{name: "empty tag", tags: map[string]string{"kubernetesVersion": ""}},
		{name: "unknown placeholder in tag", tags: map[string]string{"kubernetesVersion": pulumiUnknownValue}},
		{name: "malformed v-prefix in tag", tags: map[string]string{"kubernetesVersion": "v1.30"}},
		{name: "malformed preview suffix in tag", tags: map[string]string{"kubernetesVersion": "1.30.0-preview"}},
		{name: "malformed x wildcard in tag", tags: map[string]string{"kubernetesVersion": "1.30.x"}},
		{name: "malformed leading zero major in tag", tags: map[string]string{"kubernetesVersion": "01.30"}},
		{name: "malformed leading zero minor in tag", tags: map[string]string{"kubernetesVersion": "1.030"}},
		{name: "malformed leading zero patch in tag", tags: map[string]string{"kubernetesVersion": "1.30.01"}},
		{
			name:  "attribute unknown placeholder no tag fallback",
			attrs: map[string]any{"kubernetesVersion": pulumiUnknownValue},
			tags:  validTag,
		},
		{name: "attribute null no tag fallback", attrs: map[string]any{"kubernetesVersion": nil}, tags: validTag},
		{
			name:  "attribute empty string no tag fallback",
			attrs: map[string]any{"kubernetesVersion": ""},
			tags:  validTag,
		},
		{
			name:  "attribute whitespace no tag fallback",
			attrs: map[string]any{"kubernetesVersion": "   "},
			tags:  validTag,
		},
		{
			name:  "attribute number 1.30 no tag fallback",
			attrs: map[string]any{"kubernetesVersion": 1.30},
			tags:  validTag,
		},
		{name: "attribute bool no tag fallback", attrs: map[string]any{"kubernetesVersion": true}, tags: validTag},
		{
			name:  "attribute object no tag fallback",
			attrs: map[string]any{"kubernetesVersion": map[string]any{"value": "1.30"}},
			tags:  validTag,
		},
		{
			name:  "attribute list no tag fallback",
			attrs: map[string]any{"kubernetesVersion": []any{"1.30"}},
			tags:  validTag,
		},
		{
			name:  "attribute v-prefix no tag fallback",
			attrs: map[string]any{"kubernetesVersion": "v1.30"},
			tags:  validTag,
		},
		{
			name:  "attribute preview suffix no tag fallback",
			attrs: map[string]any{"kubernetesVersion": "1.30.0-preview"},
			tags:  validTag,
		},
		{
			name:  "attribute x wildcard no tag fallback",
			attrs: map[string]any{"kubernetesVersion": "1.30.x"},
			tags:  validTag,
		},
		{
			name:  "attribute leading zero no tag fallback",
			attrs: map[string]any{"kubernetesVersion": "01.30"},
			tags:  validTag,
		},
		{
			name:  "attribute single component no tag fallback",
			attrs: map[string]any{"kubernetesVersion": "1"},
			tags:  validTag,
		},
		{
			name:  "attribute four components no tag fallback",
			attrs: map[string]any{"kubernetesVersion": "1.30.0.1"},
			tags:  validTag,
		},
		{
			name:  "attribute trailing dot no tag fallback",
			attrs: map[string]any{"kubernetesVersion": "1.30."},
			tags:  validTag,
		},
		{
			name:  "attribute plus sign no tag fallback",
			attrs: map[string]any{"kubernetesVersion": "+1.30"},
			tags:  validTag,
		},
		{
			name:  "attribute surrounding spaces no tag fallback",
			attrs: map[string]any{"kubernetesVersion": " 1.30 "},
			tags:  validTag,
		},
		{
			name:  "attribute unlisted 1.38 no tag fallback",
			attrs: map[string]any{"kubernetesVersion": "1.38"},
			tags:  validTag,
		},
		{
			name:  "attribute unlisted 1.28 no tag fallback",
			attrs: map[string]any{"kubernetesVersion": "1.28"},
			tags:  validTag,
		},
	}

	for _, tt := range unknownCases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			req := &finfocusv1.EvaluatePoliciesRequest{
				Resources: []*finfocusv1.ResourceDescriptor{
					nativeAKSDescriptor("azure", "azure-native:containerservice:ManagedCluster", tt.attrs, tt.tags),
				},
			}
			resp, err := plugin.EvaluatePolicies(context.Background(), req)
			if err != nil {
				t.Fatalf("EvaluatePolicies() error = %v", err)
			}
			if err := pluginsdk.ValidateEvaluatePoliciesResponse(req, resp); err != nil {
				t.Fatalf("ValidateEvaluatePoliciesResponse() error = %v", err)
			}
			if resp.GetResults()[0].GetResult() != nil {
				t.Fatalf("got result %v, want empty PolicyResult{} (unknown)", resp.GetResults()[0])
			}
		})
	}
}

func TestSupportPolicy_MessagesAndSupportPlan_ReportsPlanStatesAndSeverity(t *testing.T) {
	t.Parallel()

	// 2026-12-23 UTC with horizon 120 days:
	// - 1.32 (2026-03-31) -> left
	// - 1.35 (2027-03-31, end 2027-04-01 <= 2026-12-23 + 120d = 2027-04-22) -> leaves
	now := time.Date(2026, time.December, 23, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		name        string
		severity    finfocusv1.PolicySeverity
		attrs       map[string]any
		tags        map[string]string
		wantSubstrs []string
	}{
		{
			name:     "left and on LTS plan via attribute stays FAIL",
			severity: finfocusv1.PolicySeverity_POLICY_SEVERITY_MANDATORY,
			attrs: map[string]any{
				"kubernetesVersion": "1.32.3",
				"supportPlan":       "AKSLongTermSupport",
			},
			wantSubstrs: []string{"1.32.3", "left", "2026-03-31", "cluster is on the Long Term Support plan"},
		},
		{
			name:     "left and on LTS plan via tag stays FAIL",
			severity: finfocusv1.PolicySeverity_POLICY_SEVERITY_ADVISORY,
			tags: map[string]string{
				"kubernetesVersion": "1.32",
				"supportPlan":       "akslongtermsupport",
			},
			wantSubstrs: []string{"1.32", "left", "2026-03-31", "cluster is on the Long Term Support plan"},
		},
		{
			name:     "leaves and not on LTS plan when omitted",
			severity: finfocusv1.PolicySeverity_POLICY_SEVERITY_ADVISORY,
			attrs: map[string]any{
				"kubernetesVersion": "1.35.1",
			},
			wantSubstrs: []string{"1.35.1", "leaves", "2027-03-31", "not on the Long Term Support plan"},
		},
		{
			name:     "leaves and not on LTS plan when KubernetesOfficial",
			severity: finfocusv1.PolicySeverity_POLICY_SEVERITY_MANDATORY,
			attrs: map[string]any{
				"kubernetesVersion": "1.35",
				"supportPlan":       "KubernetesOfficial",
			},
			wantSubstrs: []string{"1.35", "leaves", "2027-03-31", "not on the Long Term Support plan"},
		},
		{
			name:     "left and supportPlan unknown placeholder in attribute does not fall back to tag",
			severity: finfocusv1.PolicySeverity_POLICY_SEVERITY_ADVISORY,
			attrs: map[string]any{
				"kubernetesVersion": "1.32",
				"supportPlan":       pulumiUnknownValue,
			},
			tags: map[string]string{
				"supportPlan": "AKSLongTermSupport",
			},
			wantSubstrs: []string{"1.32", "left", "2026-03-31", "not known at preview"},
		},
		{
			name:     "leaves and supportPlan unknown placeholder in tag",
			severity: finfocusv1.PolicySeverity_POLICY_SEVERITY_MANDATORY,
			tags: map[string]string{
				"kubernetesVersion": "1.35",
				"supportPlan":       pulumiUnknownValue,
			},
			wantSubstrs: []string{"1.35", "leaves", "2027-03-31", "not known at preview"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			plugin := NewSupportPolicyPlugin(
				NewCalculator(zerolog.Nop()),
				tt.severity,
				120,
				fixedClock(now),
			)
			req := &finfocusv1.EvaluatePoliciesRequest{
				Resources: []*finfocusv1.ResourceDescriptor{
					nativeAKSDescriptor("azure", "azure-native:containerservice:ManagedCluster", tt.attrs, tt.tags),
				},
			}
			resp, err := plugin.EvaluatePolicies(context.Background(), req)
			if err != nil {
				t.Fatalf("EvaluatePolicies() error = %v", err)
			}
			outcome := mustSingleOutcome(t, resp, req)
			if outcome.GetOutcome() != finfocusv1.PolicyOutcome_POLICY_OUTCOME_FAIL {
				t.Fatalf("outcome = %s, want FAIL", outcome.GetOutcome())
			}
			if outcome.GetSeverity() != tt.severity {
				t.Fatalf("severity = %s, want %s", outcome.GetSeverity(), tt.severity)
			}
			for _, sub := range tt.wantSubstrs {
				if !strings.Contains(outcome.GetMessage(), sub) {
					t.Fatalf("message %q missing %q", outcome.GetMessage(), sub)
				}
			}
		})
	}
}

func TestSupportPolicy_ScopeAndProviders_AppliesOnlyToAzureNativeManagedCluster(t *testing.T) {
	t.Parallel()

	plugin := NewSupportPolicyPlugin(
		NewCalculator(zerolog.Nop()),
		finfocusv1.PolicySeverity_POLICY_SEVERITY_ADVISORY,
		90,
		fixedClock(time.Date(2026, time.December, 23, 0, 0, 0, 0, time.UTC)),
	)

	covered := []struct {
		name         string
		provider     string
		resourceType string
	}{
		{"azure provider canonical casing", "azure", "azure-native:containerservice:ManagedCluster"},
		{"azure-native provider", "azure-native", "azure-native:containerservice:ManagedCluster"},
		{"mixed case provider and type", "Azure-Native", "AZURE-NATIVE:ContainerService:managedCluster"},
		{"uppercase azure provider", "AZURE", "azure-native:CONTAINERSERVICE:MANAGEDCLUSTER"},
	}
	for _, tt := range covered {
		t.Run("covered_"+tt.name, func(t *testing.T) {
			t.Parallel()
			req := &finfocusv1.EvaluatePoliciesRequest{
				Resources: []*finfocusv1.ResourceDescriptor{
					nativeAKSDescriptor(tt.provider, tt.resourceType, map[string]any{"kubernetesVersion": "1.29"}, nil),
				},
			}
			resp, err := plugin.EvaluatePolicies(context.Background(), req)
			if err != nil {
				t.Fatalf("EvaluatePolicies() error = %v", err)
			}
			outcome := mustSingleOutcome(t, resp, req)
			if outcome.GetOutcome() != finfocusv1.PolicyOutcome_POLICY_OUTCOME_FAIL {
				t.Fatalf("outcome = %s, want FAIL", outcome.GetOutcome())
			}
		})
	}

	notApplicable := []struct {
		name         string
		provider     string
		resourceType string
	}{
		{"classic AKS", "azure", "azure:containerservice/kubernetesCluster:KubernetesCluster"},
		{"canonical AKS", "azure", "containerservice/KubernetesCluster"},
		{"native AgentPool", "azure", "azure-native:containerservice:AgentPool"},
		{"classic node pool", "azure", "azure:containerservice/kubernetesClusterNodePool:KubernetesClusterNodePool"},
		{"native VM", "azure", "azure-native:compute:VirtualMachine"},
		{"classic VM", "azure", "azure:compute/linuxVirtualMachine:LinuxVirtualMachine"},
		{"storage account", "azure-native", "azure-native:storage:StorageAccount"},
		{"unaccepted slash ManagedCluster", "azure", "azure-native:containerservice/managedCluster:ManagedCluster"},
		{"unaccepted dated API module", "azure", "azure-native:containerservice/v20240101:ManagedCluster"},
		{"aws provider with native AKS type", "aws", "azure-native:containerservice:ManagedCluster"},
		{"gcp provider with native AKS type", "gcp", "azure-native:containerservice:ManagedCluster"},
		{"kubernetes provider", "kubernetes", "azure-native:containerservice:ManagedCluster"},
	}
	for _, tt := range notApplicable {
		t.Run("not_applicable_"+tt.name, func(t *testing.T) {
			t.Parallel()
			req := &finfocusv1.EvaluatePoliciesRequest{
				Resources: []*finfocusv1.ResourceDescriptor{
					nativeAKSDescriptor(tt.provider, tt.resourceType, map[string]any{"kubernetesVersion": "1.29"}, nil),
				},
			}
			resp, err := plugin.EvaluatePolicies(context.Background(), req)
			if err != nil {
				t.Fatalf("EvaluatePolicies() error = %v", err)
			}
			outcome := mustSingleOutcome(t, resp, req)
			if outcome.GetRuleId() != aksSupportPolicyRuleID {
				t.Fatalf("rule_id = %q, want %q", outcome.GetRuleId(), aksSupportPolicyRuleID)
			}
			if outcome.GetOutcome() != finfocusv1.PolicyOutcome_POLICY_OUTCOME_NOT_APPLICABLE {
				t.Fatalf("outcome = %s, want NOT_APPLICABLE", outcome.GetOutcome())
			}
			if outcome.GetSeverity() != finfocusv1.PolicySeverity_POLICY_SEVERITY_UNSPECIFIED {
				t.Fatalf("severity = %s, want UNSPECIFIED", outcome.GetSeverity())
			}
			if strings.TrimSpace(outcome.GetMessage()) == "" {
				t.Fatal("NOT_APPLICABLE message is empty")
			}
		})
	}
}

func TestSupportPolicy_BatchOrderValidationNoHTTPAndSafeLogging(t *testing.T) {
	t.Parallel()

	// Wire a failing HTTP server to prove EvaluatePolicies never makes HTTP calls.
	var httpCalls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		httpCalls.Add(1)
		http.Error(w, "no HTTP calls expected", http.StatusInternalServerError)
	}))
	t.Cleanup(server.Close)
	cached := newCalculatorTestCachedClient(t, server.URL)
	t.Cleanup(func() { cached.Close() })

	var logBuf bytes.Buffer
	logger := zerolog.New(&logBuf)
	now := time.Date(2026, time.December, 23, 0, 0, 0, 0, time.UTC)
	plugin := NewSupportPolicyPlugin(
		NewCalculator(logger, cached),
		finfocusv1.PolicySeverity_POLICY_SEVERITY_MANDATORY,
		120,
		fixedClock(now),
	)

	canaryAttr := "secret-attr-canary-xyz"
	canaryTag := "secret-tag-canary-abc"
	req := &finfocusv1.EvaluatePoliciesRequest{
		Resources: []*finfocusv1.ResourceDescriptor{
			nativeAKSDescriptor("azure", "azure-native:containerservice:ManagedCluster",
				map[string]any{"kubernetesVersion": "1.29", "note": canaryAttr},
				map[string]string{"owner": canaryTag}),
			nativeAKSDescriptor("azure", "azure-native:containerservice:ManagedCluster",
				map[string]any{"kubernetesVersion": "1.37"}, nil),
			nativeAKSDescriptor("azure", "azure:containerservice/kubernetesCluster:KubernetesCluster",
				map[string]any{"kubernetesVersion": "1.29"}, nil),
			nativeAKSDescriptor("azure", "azure-native:containerservice:ManagedCluster",
				map[string]any{"kubernetesVersion": "1.38"}, nil),
			nativeAKSDescriptor("azure-native", "azure-native:containerservice:ManagedCluster",
				map[string]any{"kubernetesVersion": "1.35"}, nil),
			nativeAKSDescriptor("aws", "aws:ec2/instance:Instance", nil, nil),
		},
	}

	resp, err := plugin.EvaluatePolicies(context.Background(), req)
	if err != nil {
		t.Fatalf("EvaluatePolicies() error = %v", err)
	}
	if err := pluginsdk.ValidateEvaluatePoliciesResponse(req, resp); err != nil {
		t.Fatalf("ValidateEvaluatePoliciesResponse() error = %v", err)
	}
	if got := httpCalls.Load(); got != 0 {
		t.Fatalf("HTTP calls = %d, want 0", got)
	}

	results := resp.GetResults()
	if len(results) != 6 {
		t.Fatalf("len(results) = %d, want 6", len(results))
	}
	if got := results[0].GetEvaluation().GetOutcomes()[0].GetOutcome(); got != finfocusv1.PolicyOutcome_POLICY_OUTCOME_FAIL {
		t.Fatalf("results[0] = %s, want FAIL", got)
	}
	if got := results[1].GetEvaluation().GetOutcomes()[0].GetOutcome(); got != finfocusv1.PolicyOutcome_POLICY_OUTCOME_PASS {
		t.Fatalf("results[1] = %s, want PASS", got)
	}
	if got := results[2].GetEvaluation().GetOutcomes()[0].GetOutcome(); got != finfocusv1.PolicyOutcome_POLICY_OUTCOME_NOT_APPLICABLE {
		t.Fatalf("results[2] = %s, want NOT_APPLICABLE", got)
	}
	if results[3].GetResult() != nil {
		t.Fatalf("results[3] = %v, want empty PolicyResult{}", results[3])
	}
	if got := results[4].GetEvaluation().GetOutcomes()[0].GetOutcome(); got != finfocusv1.PolicyOutcome_POLICY_OUTCOME_FAIL {
		t.Fatalf("results[4] = %s, want FAIL", got)
	}
	if got := results[5].GetEvaluation().GetOutcomes()[0].GetOutcome(); got != finfocusv1.PolicyOutcome_POLICY_OUTCOME_NOT_APPLICABLE {
		t.Fatalf("results[5] = %s, want NOT_APPLICABLE", got)
	}

	logged := logBuf.String()
	for _, secret := range []string{canaryAttr, canaryTag, "kubernetesVersion"} {
		if strings.Contains(logged, secret) {
			t.Fatalf("log output leaked %q: %s", secret, logged)
		}
	}
	var logEntry map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(logBuf.Bytes()), &logEntry); err != nil {
		t.Fatalf("unmarshal log line %q: %v", logged, err)
	}
	if logEntry["resource_count"] != float64(6) {
		t.Fatalf("resource_count = %v, want 6", logEntry["resource_count"])
	}
	if logEntry["fail_count"] != float64(2) || logEntry["pass_count"] != float64(1) ||
		logEntry["not_applicable_count"] != float64(2) || logEntry["unknown_count"] != float64(1) {
		t.Fatalf("unexpected log counts: %v", logEntry)
	}

	t.Run("empty batch is InvalidArgument", func(t *testing.T) {
		t.Parallel()
		_, err := plugin.EvaluatePolicies(context.Background(), &finfocusv1.EvaluatePoliciesRequest{})
		if status.Code(err) != codes.InvalidArgument {
			t.Fatalf("code = %s, want InvalidArgument (err=%v)", status.Code(err), err)
		}
		if !errors.Is(err, pluginsdk.ErrInvalidEvaluatePoliciesRequest) {
			t.Fatalf("error %v does not wrap ErrInvalidEvaluatePoliciesRequest", err)
		}
	})

	t.Run("101 resources is InvalidArgument", func(t *testing.T) {
		t.Parallel()
		resources := make([]*finfocusv1.ResourceDescriptor, 101)
		for i := range resources {
			resources[i] = nativeAKSDescriptor("azure", "azure-native:containerservice:ManagedCluster", nil, nil)
		}
		_, err := plugin.EvaluatePolicies(
			context.Background(),
			&finfocusv1.EvaluatePoliciesRequest{Resources: resources},
		)
		if status.Code(err) != codes.InvalidArgument {
			t.Fatalf("code = %s, want InvalidArgument (err=%v)", status.Code(err), err)
		}
		if !errors.Is(err, pluginsdk.ErrInvalidEvaluatePoliciesRequest) {
			t.Fatalf("error %v does not wrap ErrInvalidEvaluatePoliciesRequest", err)
		}
	})

	t.Run("empty provider is InvalidArgument", func(t *testing.T) {
		t.Parallel()
		_, err := plugin.EvaluatePolicies(context.Background(), &finfocusv1.EvaluatePoliciesRequest{
			Resources: []*finfocusv1.ResourceDescriptor{
				nativeAKSDescriptor("", "azure-native:containerservice:ManagedCluster", nil, nil),
			},
		})
		if status.Code(err) != codes.InvalidArgument {
			t.Fatalf("code = %s, want InvalidArgument (err=%v)", status.Code(err), err)
		}
	})
}

func TestSupportPolicy_SDKConformance_PassesRunPolicySourceConformance(t *testing.T) {
	t.Parallel()

	plugin := NewSupportPolicyPlugin(
		NewCalculator(zerolog.Nop()),
		finfocusv1.PolicySeverity_POLICY_SEVERITY_ADVISORY,
		90,
		fixedClock(time.Date(2026, time.December, 23, 0, 0, 0, 0, time.UTC)),
	)
	plugintesting.RunPolicySourceConformance(t, plugin)
}

func servePluginForTest(
	t *testing.T,
	plugin pluginsdk.Plugin,
	info *pluginsdk.PluginInfo,
) *grpc.ClientConn {
	t.Helper()

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	nop := zerolog.Nop()
	serveErr := make(chan error, 1)
	go func() {
		serveErr <- pluginsdk.Serve(ctx, pluginsdk.ServeConfig{
			Plugin:     plugin,
			PluginInfo: info,
			Listener:   lis,
			Logger:     &nop,
		})
	}()
	t.Cleanup(func() {
		cancel()
		err := <-serveErr
		if err != nil && !errors.Is(err, context.Canceled) {
			t.Errorf("Serve() error = %v", err)
		}
	})

	conn, err := grpc.NewClient(
		"passthrough:///"+lis.Addr().String(),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("grpc client: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func TestSupportPolicy_ServedOverGRPC_RespectsToggleAndPreservesCostRPCs(t *testing.T) {
	t.Parallel()

	aksRows := aksTestRows("USD", testAKSStandardRate, testAKSLTSRate)
	vmRows := d2sv5EastUSRows()

	t.Run("policy off leaves PolicySourceService Unimplemented and GetPluginInfo unchanged", func(t *testing.T) {
		t.Parallel()

		calc, _ := newCountingAKSCalc(t, aksRows, vmRows, http.StatusOK)
		conn := servePluginForTest(t, calc, PluginInfo())

		policyClient := finfocusv1.NewPolicySourceServiceClient(conn)
		_, err := policyClient.EvaluatePolicies(context.Background(), &finfocusv1.EvaluatePoliciesRequest{
			Resources: []*finfocusv1.ResourceDescriptor{
				nativeAKSDescriptor(
					"azure",
					"azure-native:containerservice:ManagedCluster",
					map[string]any{"kubernetesVersion": "1.29"},
					nil,
				),
			},
		})
		if status.Code(err) != codes.Unimplemented {
			t.Fatalf("EvaluatePolicies() code = %s, want Unimplemented (err=%v)", status.Code(err), err)
		}

		costClient := finfocusv1.NewCostSourceServiceClient(conn)
		gotInfo, err := costClient.GetPluginInfo(context.Background(), &finfocusv1.GetPluginInfoRequest{})
		if err != nil {
			t.Fatalf("GetPluginInfo() error = %v", err)
		}
		if !slices.Equal(gotInfo.GetCapabilities(), wantCapabilities()) {
			t.Fatalf("capabilities = %v, want %v", gotInfo.GetCapabilities(), wantCapabilities())
		}
		if len(gotInfo.GetSettings()) != 0 {
			t.Fatalf("settings = %v, want empty", gotInfo.GetSettings())
		}
		if _, ok := gotInfo.GetMetadata()["supports_policy_source"]; ok {
			t.Fatalf("unexpected supports_policy_source in metadata: %v", gotInfo.GetMetadata())
		}

		// Compare byte-for-byte with a plain Calculator via pluginsdk.NewServer.
		baselineClient := newDiscoveryClient(t, NewCalculator(zerolog.Nop()))
		wantInfo, err := baselineClient.GetPluginInfo(context.Background(), &finfocusv1.GetPluginInfoRequest{})
		if err != nil {
			t.Fatalf("baseline GetPluginInfo() error = %v", err)
		}
		if !proto.Equal(gotInfo, wantInfo) {
			t.Fatalf("GetPluginInfo differs from baseline:\ngot:  %v\nwant: %v", gotInfo, wantInfo)
		}
	})

	t.Run(
		"policy on serves PolicySourceService, adds capability, and preserves all cost RPCs and FOCUS billing account",
		func(t *testing.T) {
			t.Parallel()

			baseCapsBefore := slices.Clone(PluginCapabilities())
			calc, _ := newCountingAKSCalc(t, aksRows, vmRows, http.StatusOK)
			const billingAccount = "acct-policy-test-123"
			calc.SetBillingAccountID(billingAccount)
			wrapped := NewSupportPolicyPlugin(
				calc,
				finfocusv1.PolicySeverity_POLICY_SEVERITY_MANDATORY,
				90,
				fixedClock(time.Date(2026, time.December, 23, 0, 0, 0, 0, time.UTC)),
			)

			info := SupportPolicyPluginInfo()
			conn := servePluginForTest(t, wrapped, info)
			ctx := context.Background()

			// PluginCapabilities() must not have been mutated.
			if !slices.Equal(PluginCapabilities(), baseCapsBefore) {
				t.Fatalf("PluginCapabilities() mutated: got %v, want %v", PluginCapabilities(), baseCapsBefore)
			}

			costClient := finfocusv1.NewCostSourceServiceClient(conn)
			gotInfo, err := costClient.GetPluginInfo(ctx, &finfocusv1.GetPluginInfoRequest{})
			if err != nil {
				t.Fatalf("GetPluginInfo() error = %v", err)
			}
			wantCaps := append(wantCapabilities(), finfocusv1.PluginCapability_PLUGIN_CAPABILITY_POLICY_SOURCE)
			if !slices.Equal(gotInfo.GetCapabilities(), wantCaps) {
				t.Fatalf("capabilities = %v, want %v", gotInfo.GetCapabilities(), wantCaps)
			}
			if !slices.Equal(info.Capabilities, wantCaps) {
				t.Fatalf("SupportPolicyPluginInfo().Capabilities = %v, want %v", info.Capabilities, wantCaps)
			}
			if len(gotInfo.GetSettings()) != 0 {
				t.Fatalf("settings = %v, want empty", gotInfo.GetSettings())
			}
			if gotInfo.GetMetadata()["supports_policy_source"] != "true" {
				t.Fatalf(
					"metadata supports_policy_source = %q, want true",
					gotInfo.GetMetadata()["supports_policy_source"],
				)
			}

			// PolicySourceService answers.
			policyClient := finfocusv1.NewPolicySourceServiceClient(conn)
			policyReq := &finfocusv1.EvaluatePoliciesRequest{
				Resources: []*finfocusv1.ResourceDescriptor{
					nativeAKSDescriptor(
						"azure",
						"azure-native:containerservice:ManagedCluster",
						map[string]any{"kubernetesVersion": "1.30"},
						nil,
					),
				},
			}
			policyResp, err := policyClient.EvaluatePolicies(ctx, policyReq)
			if err != nil {
				t.Fatalf("EvaluatePolicies() error = %v", err)
			}
			outcome := mustSingleOutcome(t, policyResp, policyReq)
			if outcome.GetOutcome() != finfocusv1.PolicyOutcome_POLICY_OUTCOME_FAIL ||
				outcome.GetSeverity() != finfocusv1.PolicySeverity_POLICY_SEVERITY_MANDATORY {
				t.Fatalf("outcome = (%s, %s), want (FAIL, MANDATORY)", outcome.GetOutcome(), outcome.GetSeverity())
			}

			assertWrappedCostRPCs(t, ctx, costClient, billingAccount)
		},
	)
}

func assertWrappedCostRPCs(
	t *testing.T,
	ctx context.Context,
	costClient finfocusv1.CostSourceServiceClient,
	billingAccount string,
) {
	t.Helper()

	nameResp, err := costClient.Name(ctx, &finfocusv1.NameRequest{})
	if err != nil || nameResp.GetName() != "azure-public" {
		t.Fatalf("Name() = (%v, %v), want azure-public", nameResp, err)
	}

	aksDesc := &finfocusv1.ResourceDescriptor{
		Provider:     "azure",
		ResourceType: "azure-native:containerservice:ManagedCluster",
		Region:       testAKSRegion,
		Sku:          "Standard",
		Tags:         map[string]string{"kubernetesVersion": "1.30"},
	}

	supResp, err := costClient.Supports(ctx, &finfocusv1.SupportsRequest{Resource: aksDesc})
	if err != nil || !supResp.GetSupported() {
		t.Fatalf("Supports() = (%v, %v), want supported=true", supResp, err)
	}

	dryResp, err := costClient.DryRun(ctx, &finfocusv1.DryRunRequest{Resource: aksDesc})
	if err != nil || !dryResp.GetResourceTypeSupported() || !dryResp.GetConfigurationValid() {
		t.Fatalf("DryRun() = (%v, %v), want supported and valid", dryResp, err)
	}

	projResp, err := costClient.GetProjectedCost(ctx, &finfocusv1.GetProjectedCostRequest{Resource: aksDesc})
	if err != nil {
		t.Fatalf("GetProjectedCost() error = %v", err)
	}
	assertAKSSupportLifecycle(
		t,
		projResp.GetSupportLifecycle(),
		"1.30",
		testAKSStandardRate*pluginsdk.HoursPerMonth,
		floatPtr(testAKSLTSRate*pluginsdk.HoursPerMonth),
	)

	specResp, err := costClient.GetPricingSpec(ctx, &finfocusv1.GetPricingSpecRequest{Resource: aksDesc})
	if err != nil || specResp.GetSpec().GetRatePerUnit() != testAKSStandardRate {
		t.Fatalf("GetPricingSpec() = (%v, %v)", specResp, err)
	}

	estResp, err := costClient.EstimateCost(
		ctx,
		newEstimateCostRequest(t, "azure-native:containerservice:ManagedCluster", map[string]any{
			"location": testAKSRegion,
			"sku":      "Standard",
		}),
	)
	if err != nil || estResp.GetCostMonthly() != testAKSStandardRate*pluginsdk.HoursPerMonth {
		t.Fatalf("EstimateCost() = (%v, %v)", estResp, err)
	}

	resolveResp, err := costClient.ResolveResourceTypes(ctx, &finfocusv1.ResolveResourceTypesRequest{
		SourceFormat: finfocusv1.SourceFormat_SOURCE_FORMAT_TERRAFORM,
		SourceTypes:  []string{"azurerm_kubernetes_cluster"},
	})
	if err != nil || len(resolveResp.GetMappings()) != 1 {
		t.Fatalf("ResolveResourceTypes() = (%v, %v)", resolveResp, err)
	}

	start := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
	end := start.Add(24 * time.Hour)
	actualResp, err := costClient.GetActualCost(ctx, &finfocusv1.GetActualCostRequest{
		Resource: aksDesc,
		Start:    timestamppb.New(start),
		End:      timestamppb.New(end),
	})
	if err != nil {
		t.Fatalf("GetActualCost() error = %v", err)
	}
	if len(actualResp.GetResults()) != 1 {
		t.Fatalf("len(actual results) = %d, want 1", len(actualResp.GetResults()))
	}
	focus := actualResp.GetResults()[0].GetFocusRecord()
	if focus == nil {
		t.Fatal("actual FocusRecord = nil, want populated with billing account id")
	}
	if focus.GetBillingAccountId() != billingAccount {
		t.Fatalf("FocusRecord.BillingAccountId = %q, want %q", focus.GetBillingAccountId(), billingAccount)
	}

	if _, err := costClient.GetBudgets(
		ctx,
		&finfocusv1.GetBudgetsRequest{},
	); status.Code(err) != codes.Unimplemented {
		t.Fatalf("GetBudgets() code = %s, want Unimplemented", status.Code(err))
	}
	if _, err := costClient.DismissRecommendation(ctx, &finfocusv1.DismissRecommendationRequest{
		RecommendationId: "rec-1",
	}); status.Code(err) != codes.Unimplemented {
		t.Fatalf("DismissRecommendation() code = %s, want Unimplemented", status.Code(err))
	}
}
