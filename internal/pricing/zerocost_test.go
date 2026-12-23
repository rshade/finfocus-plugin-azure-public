package pricing

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	plugintesting "github.com/rshade/finfocus-spec/sdk/go/testing"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func newZeroCostFailCalc(t *testing.T, logger zerolog.Logger) *Calculator {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("zero-cost resource triggered HTTP request %s %s", r.Method, r.URL.String())
		http.Error(w, "zero-cost resources must not query Azure", http.StatusInternalServerError)
	}))
	t.Cleanup(server.Close)

	cached := newCalculatorTestCachedClient(t, server.URL)
	t.Cleanup(func() { cached.Close() })
	return NewCalculator(logger, cached)
}

func TestZeroCostTable_Entries_HaveHTTPSSourcesAndCanonicalNames(t *testing.T) {
	t.Parallel()

	if len(zeroCostResources) != 10 {
		t.Fatalf("len(zeroCostResources) = %d, want 10", len(zeroCostResources))
	}

	supported := SupportedResourceTypes()
	seen := make(map[string]bool, len(zeroCostResources)*3)
	for _, entry := range zeroCostResources {
		if entry.canonical == "" || entry.classic == "" || entry.native == "" {
			t.Fatalf("entry missing token: %+v", entry)
		}
		if !strings.HasPrefix(entry.source, "https://") {
			t.Errorf("%s source %q does not start with https://", entry.canonical, entry.source)
		}
		wantPrefix := "no direct charge for " + entry.canonical
		if !strings.HasPrefix(entry.detail, wantPrefix) {
			t.Errorf("%s detail %q does not start with %q", entry.canonical, entry.detail, wantPrefix)
		}
		if !slices.Contains(supported, entry.canonical) {
			t.Errorf("SupportedResourceTypes() missing %q", entry.canonical)
		}
		for _, token := range []string{entry.canonical, entry.classic, entry.native} {
			key := strings.ToLower(token)
			if seen[key] {
				t.Errorf("duplicate zero-cost token %q", token)
			}
			seen[key] = true
		}
	}
}

func TestZeroCostRPCs_AllTokens_ReturnZeroWithoutHTTP(t *testing.T) {
	t.Parallel()

	calc := newZeroCostFailCalc(t, zerolog.Nop())
	calc.SetBillingAccountID("ba-zero-cost")
	ctx := context.Background()

	for _, entry := range zeroCostResources {
		for _, token := range []string{entry.canonical, entry.classic, entry.native} {
			t.Run(token, func(t *testing.T) {
				t.Parallel()

				desc := &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: token,
				}
				assertZeroCostAllRPCs(t, ctx, calc, desc, entry.detail, "USD")

				if _, err := MapDescriptorToQuery(desc); !errors.Is(err, ErrUnsupportedResourceType) {
					t.Errorf("MapDescriptorToQuery(%s) = %v, want ErrUnsupportedResourceType", token, err)
				}
			})
		}
	}
}

func assertZeroCostAllRPCs(
	t *testing.T,
	ctx context.Context,
	calc *Calculator,
	desc *finfocusv1.ResourceDescriptor,
	wantDetail string,
	wantCurrency string,
) {
	t.Helper()

	sup, err := calc.Supports(ctx, &finfocusv1.SupportsRequest{Resource: desc})
	if err != nil {
		t.Fatalf("Supports() error = %v", err)
	}
	if !sup.GetSupported() {
		t.Fatalf("Supports() = false (reason=%q), want true", sup.GetReason())
	}

	dry, err := calc.DryRun(ctx, &finfocusv1.DryRunRequest{Resource: desc})
	if err != nil {
		t.Fatalf("DryRun() error = %v", err)
	}
	assertSupportedDryRun(t, dry)

	assertZeroCostProjected(t, ctx, calc, desc, wantDetail, wantCurrency)
	assertZeroCostActual(t, ctx, calc, desc)
	assertZeroCostEstimate(t, ctx, calc, desc, wantCurrency)
	assertZeroCostPricingSpec(t, ctx, calc, desc, wantDetail, wantCurrency)
}

func assertZeroCostProjected(
	t *testing.T,
	ctx context.Context,
	calc *Calculator,
	desc *finfocusv1.ResourceDescriptor,
	wantDetail string,
	wantCurrency string,
) {
	t.Helper()

	proj, err := calc.GetProjectedCost(ctx, &finfocusv1.GetProjectedCostRequest{Resource: desc})
	if err != nil {
		t.Fatalf("GetProjectedCost() error = %v", err)
	}
	if err := pluginsdk.ValidateGetProjectedCostResponse(proj); err != nil {
		t.Fatalf("ValidateGetProjectedCostResponse() error = %v", err)
	}
	if proj.GetCostPerMonth() != 0 || proj.GetUnitPrice() != 0 {
		t.Errorf("projected cost=%v unit=%v, want 0/0", proj.GetCostPerMonth(), proj.GetUnitPrice())
	}
	if proj.GetCurrency() != wantCurrency {
		t.Errorf("projected currency = %q, want %q", proj.GetCurrency(), wantCurrency)
	}
	if proj.GetBillingDetail() != wantDetail {
		t.Errorf("projected detail = %q, want %q", proj.GetBillingDetail(), wantDetail)
	}
	if proj.GetPricingCategory() != finfocusv1.FocusPricingCategory_FOCUS_PRICING_CATEGORY_STANDARD {
		t.Errorf("projected category = %v, want STANDARD", proj.GetPricingCategory())
	}
	if proj.GetSupportLifecycle() != nil ||
		proj.GetLicenseModel() != finfocusv1.LicenseModel_LICENSE_MODEL_UNSPECIFIED ||
		proj.LicenseIncludedMonthlyCost != nil ||
		proj.BringYourOwnMonthlyCost != nil {
		t.Errorf("projected response unexpectedly set license or lifecycle fields: %v", proj)
	}
}

func assertZeroCostActual(
	t *testing.T,
	ctx context.Context,
	calc *Calculator,
	desc *finfocusv1.ResourceDescriptor,
) {
	t.Helper()

	actual, err := calc.GetActualCost(ctx, &finfocusv1.GetActualCostRequest{
		ResourceId:       "res-zero",
		Resource:         desc,
		BillingAccountId: "ba-req",
	})
	if err != nil {
		t.Fatalf("GetActualCost() error = %v", err)
	}
	if len(actual.GetResults()) != 1 {
		t.Fatalf("actual results = %d, want 1", len(actual.GetResults()))
	}
	res := actual.GetResults()[0]
	if res.GetCost() != 0 {
		t.Errorf("actual cost = %v, want 0", res.GetCost())
	}
	if res.GetSource() != "azure-retail-prices[confidence:HIGH]" {
		t.Errorf("actual source = %q, want azure-retail-prices[confidence:HIGH]", res.GetSource())
	}
	if res.GetFocusRecord() != nil {
		t.Errorf("actual focus_record = %v, want nil", res.GetFocusRecord())
	}
}

func assertZeroCostEstimate(
	t *testing.T,
	ctx context.Context,
	calc *Calculator,
	desc *finfocusv1.ResourceDescriptor,
	wantCurrency string,
) {
	t.Helper()

	var attrs *structpb.Struct
	if len(desc.GetTags()) > 0 {
		m := make(map[string]any, len(desc.GetTags()))
		for k, v := range desc.GetTags() {
			m[k] = v
		}
		var err error
		attrs, err = structpb.NewStruct(m)
		if err != nil {
			t.Fatalf("NewStruct: %v", err)
		}
	}
	est, err := calc.EstimateCost(ctx, &finfocusv1.EstimateCostRequest{
		ResourceType: desc.GetResourceType(),
		Attributes:   attrs,
	})
	if err != nil {
		t.Fatalf("EstimateCost() error = %v", err)
	}
	if err := pluginsdk.ValidateEstimateCostResponse(est); err != nil {
		t.Fatalf("ValidateEstimateCostResponse() error = %v", err)
	}
	if est.GetCostMonthly() != 0 {
		t.Errorf("estimate cost_monthly = %v, want 0", est.GetCostMonthly())
	}
	if est.GetCurrency() != wantCurrency {
		t.Errorf("estimate currency = %q, want %q", est.GetCurrency(), wantCurrency)
	}
	if est.GetPricingCategory() != finfocusv1.FocusPricingCategory_FOCUS_PRICING_CATEGORY_STANDARD {
		t.Errorf("estimate pricing_category = %v, want STANDARD", est.GetPricingCategory())
	}
	if est.GetSupportLifecycle() != nil ||
		est.GetLicenseModel() != finfocusv1.LicenseModel_LICENSE_MODEL_UNSPECIFIED ||
		est.LicenseIncludedMonthlyCost != nil ||
		est.BringYourOwnMonthlyCost != nil {
		t.Errorf("estimate response unexpectedly set license or lifecycle fields: %v", est)
	}
}

func assertZeroCostPricingSpec(
	t *testing.T,
	ctx context.Context,
	calc *Calculator,
	desc *finfocusv1.ResourceDescriptor,
	wantDetail string,
	wantCurrency string,
) {
	t.Helper()

	specResp, err := calc.GetPricingSpec(ctx, &finfocusv1.GetPricingSpecRequest{Resource: desc})
	if err != nil {
		t.Fatalf("GetPricingSpec() error = %v", err)
	}
	spec := specResp.GetSpec()
	if err := plugintesting.ValidatePricingSpec(spec); err != nil {
		t.Fatalf("ValidatePricingSpec() error = %v", err)
	}
	if spec.GetBillingMode() != "zero_cost" {
		t.Errorf("spec billing_mode = %q, want zero_cost", spec.GetBillingMode())
	}
	if spec.GetRatePerUnit() != 0 {
		t.Errorf("spec rate_per_unit = %v, want 0", spec.GetRatePerUnit())
	}
	if spec.GetCurrency() != wantCurrency {
		t.Errorf("spec currency = %q, want %q", spec.GetCurrency(), wantCurrency)
	}
	if spec.GetDescription() != wantDetail {
		t.Errorf("spec description = %q, want %q", spec.GetDescription(), wantDetail)
	}
	if len(spec.GetAssumptions()) != 1 ||
		!strings.Contains(strings.ToLower(spec.GetAssumptions()[0]), "no direct charge") {
		t.Errorf("spec assumptions = %v, want 1 assumption mentioning no direct charge", spec.GetAssumptions())
	}
	if len(spec.GetMetricHints()) != 0 {
		t.Errorf("spec metric_hints = %v, want empty", spec.GetMetricHints())
	}
}

func TestZeroCostRPCs_CaseInsensitiveAndCurrency_HonourInput(t *testing.T) {
	t.Parallel()

	calc := newZeroCostFailCalc(t, zerolog.Nop())
	nilClientCalc := NewCalculator(zerolog.Nop())
	ctx := context.Background()

	cases := []struct {
		name     string
		provider string
		token    string
		tags     map[string]string
		currency string
		detail   string
	}{
		{
			name:     "uppercase canonical",
			provider: providerAzure,
			token:    "CORE/RESOURCEGROUP",
			currency: "USD",
			detail:   zeroCostDetailFor(t, "core/ResourceGroup"),
		},
		{
			name:     "lowercase classic with EUR",
			provider: providerAzure,
			token:    "azure:network/subnet:subnet",
			tags:     map[string]string{"currency": "EUR"},
			currency: "EUR",
			detail:   zeroCostDetailFor(t, "network/Subnet"),
		},
		{
			name:     "mixed case native with azure-native provider and GBP",
			provider: providerAzureNative,
			token:    "Azure-Native:Network:VirtualNetwork",
			tags:     map[string]string{"currencyCode": "GBP"},
			currency: "GBP",
			detail:   zeroCostDetailFor(t, "network/VirtualNetwork"),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			desc := &finfocusv1.ResourceDescriptor{
				Provider:     tc.provider,
				ResourceType: tc.token,
				Tags:         tc.tags,
			}
			assertZeroCostAllRPCs(t, ctx, calc, desc, tc.detail, tc.currency)
			assertZeroCostAllRPCs(t, ctx, nilClientCalc, desc, tc.detail, tc.currency)
		})
	}

	// plugin inspect sends DryRun with only ResourceType and no provider.
	for _, token := range []string{
		"core/ResourceGroup",
		"azure:network/routeTable:RouteTable",
		"azure-native:authorization:RoleAssignment",
	} {
		t.Run("dry_run_inspect/"+token, func(t *testing.T) {
			t.Parallel()

			resp, err := calc.DryRun(ctx, &finfocusv1.DryRunRequest{
				Resource: &finfocusv1.ResourceDescriptor{ResourceType: token},
			})
			if err != nil {
				t.Fatalf("DryRun() error = %v", err)
			}
			assertSupportedDryRun(t, resp)
		})
	}
}

func TestZeroCostRPCs_NearMissAndPaidTypes_ReturnUnimplemented(t *testing.T) {
	t.Parallel()

	calc := newZeroCostFailCalc(t, zerolog.Nop())
	ctx := context.Background()

	unpriced := []string{
		// Near-miss tokens
		"Subnet",
		"network:Subnet",
		"native:network:Subnet",
		"azure:network/subnetNatGatewayAssociation:SubnetNatGatewayAssociation",
		"azure:network/networkInterfaceSecurityGroupAssociation:NetworkInterfaceSecurityGroupAssociation",
		"azure:network/subnetRouteTableAssociation:SubnetRouteTableAssociation",
		"core/ResourceGroupExtra",
		"extra/core/ResourceGroup",
		"azure:core/resourceGroup:ResourceGroup/extra",
		"network/SubnetV2",
		"azure-native:resources:ResourceGroupDeployment",
		"azure-native:network:RouteFilter",
		"azure-native:authorization:RoleDefinition",
		"azure-native:managedidentity:SystemAssignedIdentity",
		"azure-native:network:NetworkSecurityRule",
		"azure:authorization/roleAssignment:RoleAssignment",
		"azure:managedidentity/userAssignedIdentity:UserAssignedIdentity",
		// Paid types explicitly excluded from the zero-cost set
		"azure:network/publicIp:PublicIp",
		"azure-native:network:PublicIPAddress",
		"network/PublicIPAddress",
		"azure:network/natGateway:NatGateway",
		"azure-native:network:NatGateway",
		"network/NatGateway",
		"azure:privatelink/endpoint:Endpoint",
		"azure-native:network:PrivateEndpoint",
		"network/PrivateEndpoint",
		"azure:network/virtualNetworkGateway:VirtualNetworkGateway",
		"azure-native:network:VirtualNetworkGateway",
		"network/VirtualNetworkGateway",
		"azure:network/virtualNetworkPeering:VirtualNetworkPeering",
		"azure-native:network:VirtualNetworkPeering",
		"network/VirtualNetworkPeering",
		"azure:network/publicIpPrefix:PublicIpPrefix",
		"azure-native:network:PublicIPPrefix",
		"network/PublicIPPrefix",
		"azure:network/ddosProtectionPlan:DdosProtectionPlan",
		"azure-native:network:DdosProtectionPlan",
		"network/DdosProtectionPlan",
		"azure-native:cdn:Route",
		"azure-native:azurestackhci:NetworkInterface",
	}

	for _, token := range unpriced {
		t.Run(token, func(t *testing.T) {
			t.Parallel()

			desc := &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: token,
				Region:       "eastus",
				Sku:          "Standard",
			}

			if sup, err := calc.Supports(
				ctx,
				&finfocusv1.SupportsRequest{Resource: desc},
			); err != nil ||
				sup.GetSupported() {
				t.Errorf("Supports(%s) = (%v, %v), want unsupported without error", token, sup.GetSupported(), err)
			}
			if dry, err := calc.DryRun(
				ctx,
				&finfocusv1.DryRunRequest{Resource: desc},
			); err != nil ||
				dry.GetResourceTypeSupported() {
				t.Errorf(
					"DryRun(%s) = (%v, %v), want resource_type_supported=false",
					token,
					dry.GetResourceTypeSupported(),
					err,
				)
			}
			if _, err := calc.GetProjectedCost(
				ctx,
				&finfocusv1.GetProjectedCostRequest{Resource: desc},
			); status.Code(
				err,
			) != codes.Unimplemented {
				t.Errorf("GetProjectedCost(%s) code = %v, want Unimplemented", token, status.Code(err))
			}
			if _, err := calc.GetActualCost(
				ctx,
				&finfocusv1.GetActualCostRequest{ResourceId: "r", Resource: desc},
			); status.Code(
				err,
			) != codes.Unimplemented {
				t.Errorf("GetActualCost(%s) code = %v, want Unimplemented", token, status.Code(err))
			}
			if _, err := calc.GetPricingSpec(
				ctx,
				&finfocusv1.GetPricingSpecRequest{Resource: desc},
			); status.Code(
				err,
			) != codes.Unimplemented {
				t.Errorf("GetPricingSpec(%s) code = %v, want Unimplemented", token, status.Code(err))
			}
			if _, err := calc.EstimateCost(
				ctx,
				&finfocusv1.EstimateCostRequest{ResourceType: token},
			); status.Code(
				err,
			) != codes.Unimplemented {
				t.Errorf("EstimateCost(%s) code = %v, want Unimplemented", token, status.Code(err))
			}
		})
	}
}

func TestZeroCostRPCs_NetworkInterfaceAuxiliarySKU_RejectsAcceleratedConnections(t *testing.T) {
	t.Parallel()

	calc := newZeroCostFailCalc(t, zerolog.Nop())
	ctx := context.Background()
	nicTokens := []string{
		"network/NetworkInterface",
		"azure:network/networkInterface:NetworkInterface",
		"azure-native:network:NetworkInterface",
	}

	paidCases := []struct {
		name string
		vals map[string]any
	}{
		{name: "auxiliarySku A1", vals: map[string]any{"auxiliarySku": "A1"}},
		{name: "auxiliarySku A8", vals: map[string]any{"auxiliarySku": "A8"}},
		{name: "auxiliaryMode AcceleratedConnections", vals: map[string]any{"auxiliaryMode": "AcceleratedConnections"}},
		{name: "auxiliaryMode Floating", vals: map[string]any{"auxiliaryMode": "Floating"}},
		{
			name: "auxiliarySku None with auxiliaryMode AcceleratedConnections",
			vals: map[string]any{"auxiliarySku": "None", "auxiliaryMode": "AcceleratedConnections"},
		},
		{
			name: "auxiliarySku A2 with auxiliaryMode none",
			vals: map[string]any{"auxiliarySku": "A2", "auxiliaryMode": "none"},
		},
	}

	for _, token := range nicTokens {
		for _, tc := range paidCases {
			t.Run("paid/"+token+"/"+tc.name, func(t *testing.T) {
				t.Parallel()

				tags := make(map[string]string, len(tc.vals))
				for k, v := range tc.vals {
					tags[k] = v.(string)
				}
				attrs, err := structpb.NewStruct(tc.vals)
				if err != nil {
					t.Fatalf("NewStruct: %v", err)
				}

				for _, desc := range []*finfocusv1.ResourceDescriptor{
					{Provider: providerAzure, ResourceType: token, Tags: tags},
					{Provider: providerAzure, ResourceType: token, Attributes: attrs},
				} {
					sup, err := calc.Supports(ctx, &finfocusv1.SupportsRequest{Resource: desc})
					if err != nil || sup.GetSupported() ||
						!strings.Contains(sup.GetReason(), "Accelerated Connections") {
						t.Errorf("Supports = (%v, %q, %v), want unsupported naming Accelerated Connections",
							sup.GetSupported(), sup.GetReason(), err)
					}
					dry, err := calc.DryRun(ctx, &finfocusv1.DryRunRequest{Resource: desc})
					if err != nil || dry.GetResourceTypeSupported() {
						t.Errorf("DryRun = (%v, %v), want resource_type_supported=false",
							dry.GetResourceTypeSupported(), err)
					}
					for name, rpcErr := range map[string]error{
						"GetProjectedCost": func() error {
							_, e := calc.GetProjectedCost(ctx, &finfocusv1.GetProjectedCostRequest{Resource: desc})
							return e
						}(),
						"GetActualCost": func() error {
							_, e := calc.GetActualCost(ctx, &finfocusv1.GetActualCostRequest{ResourceId: "r", Resource: desc})
							return e
						}(),
						"GetPricingSpec": func() error {
							_, e := calc.GetPricingSpec(ctx, &finfocusv1.GetPricingSpecRequest{Resource: desc})
							return e
						}(),
					} {
						st := status.Convert(rpcErr)
						if st.Code() != codes.Unimplemented ||
							!strings.Contains(st.Message(), "Accelerated Connections") {
							t.Errorf("%s = %v %q, want Unimplemented naming Accelerated Connections",
								name, st.Code(), st.Message())
						}
					}
				}

				_, estErr := calc.EstimateCost(ctx, &finfocusv1.EstimateCostRequest{
					ResourceType: token,
					Attributes:   attrs,
				})
				st := status.Convert(estErr)
				if st.Code() != codes.Unimplemented || !strings.Contains(st.Message(), "Accelerated Connections") {
					t.Errorf("EstimateCost = %v %q, want Unimplemented naming Accelerated Connections",
						st.Code(), st.Message())
				}
			})
		}
	}

	freeCases := []struct {
		name string
		vals map[string]any
	}{
		{name: "empty values", vals: map[string]any{"auxiliarySku": "", "auxiliaryMode": ""}},
		{name: "None mixed case", vals: map[string]any{"auxiliarySku": "None", "auxiliaryMode": "none"}},
		{name: "NONE uppercase", vals: map[string]any{"auxiliarySku": "NONE", "auxiliaryMode": "NONE"}},
		{
			name: "Pulumi unknown placeholder",
			vals: map[string]any{"auxiliarySku": pulumiUnknownValue, "auxiliaryMode": pulumiUnknownValue},
		},
	}
	wantDetail := zeroCostDetailFor(t, "network/NetworkInterface")
	for _, tc := range freeCases {
		t.Run("free/"+tc.name, func(t *testing.T) {
			t.Parallel()

			tags := make(map[string]string, len(tc.vals))
			for k, v := range tc.vals {
				tags[k] = v.(string)
			}
			attrs, err := structpb.NewStruct(tc.vals)
			if err != nil {
				t.Fatalf("NewStruct: %v", err)
			}
			assertZeroCostAllRPCs(t, ctx, calc, &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "azure-native:network:NetworkInterface",
				Tags:         tags,
			}, wantDetail, "USD")
			assertZeroCostAllRPCs(t, ctx, calc, &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "azure-native:network:NetworkInterface",
				Attributes:   attrs,
			}, wantDetail, "USD")
		})
	}
}

func TestZeroCostRPCs_ForeignProviderAndLimits_KeepValidationRules(t *testing.T) {
	t.Parallel()

	calc := newZeroCostFailCalc(t, zerolog.Nop())
	ctx := context.Background()

	foreign := &finfocusv1.ResourceDescriptor{
		Provider:     "aws",
		ResourceType: "core/ResourceGroup",
	}
	for name, err := range map[string]error{
		"GetProjectedCost": func() error {
			_, e := calc.GetProjectedCost(ctx, &finfocusv1.GetProjectedCostRequest{Resource: foreign})
			return e
		}(),
		"GetActualCost": func() error {
			_, e := calc.GetActualCost(ctx, &finfocusv1.GetActualCostRequest{ResourceId: "r", Resource: foreign})
			return e
		}(),
		"GetPricingSpec": func() error {
			_, e := calc.GetPricingSpec(ctx, &finfocusv1.GetPricingSpecRequest{Resource: foreign})
			return e
		}(),
	} {
		st := status.Convert(err)
		if st.Code() != codes.InvalidArgument || !strings.Contains(st.Message(), "unsupported provider: aws") {
			t.Errorf("foreign %s = %v %q, want InvalidArgument naming aws", name, st.Code(), st.Message())
		}
	}
	if sup, err := calc.Supports(
		ctx,
		&finfocusv1.SupportsRequest{Resource: foreign},
	); err != nil ||
		sup.GetSupported() {
		t.Errorf("foreign Supports = (%v, %v), want unsupported", sup.GetSupported(), err)
	}
	if dry, err := calc.DryRun(
		ctx,
		&finfocusv1.DryRunRequest{Resource: foreign},
	); err != nil ||
		dry.GetResourceTypeSupported() {
		t.Errorf("foreign DryRun = (%v, %v), want resource_type_supported=false", dry.GetResourceTypeSupported(), err)
	}

	// Descriptor tag count over SDK limit (256) still fails withAttributeTags.
	manyTags := make(map[string]string, 300)
	for i := range 300 {
		manyTags["k"+strconv.Itoa(i)] = "v"
	}
	overLimit := &finfocusv1.ResourceDescriptor{
		Provider:     providerAzure,
		ResourceType: "core/ResourceGroup",
		Tags:         manyTags,
	}
	for name, err := range map[string]error{
		"GetProjectedCost": func() error {
			_, e := calc.GetProjectedCost(ctx, &finfocusv1.GetProjectedCostRequest{Resource: overLimit})
			return e
		}(),
		"GetActualCost": func() error {
			_, e := calc.GetActualCost(ctx, &finfocusv1.GetActualCostRequest{ResourceId: "r", Resource: overLimit})
			return e
		}(),
		"GetPricingSpec": func() error {
			_, e := calc.GetPricingSpec(ctx, &finfocusv1.GetPricingSpecRequest{Resource: overLimit})
			return e
		}(),
	} {
		if status.Code(err) != codes.InvalidArgument {
			t.Errorf("overLimit %s = %v, want InvalidArgument", name, err)
		}
	}
	if sup, err := calc.Supports(
		ctx,
		&finfocusv1.SupportsRequest{Resource: overLimit},
	); err != nil ||
		sup.GetSupported() {
		t.Errorf("overLimit Supports = (%v, %v), want unsupported", sup.GetSupported(), err)
	}
	dry, err := calc.DryRun(ctx, &finfocusv1.DryRunRequest{Resource: overLimit})
	if err != nil {
		t.Fatalf("overLimit DryRun error = %v", err)
	}
	if !dry.GetResourceTypeSupported() || dry.GetConfigurationValid() || len(dry.GetConfigurationErrors()) == 0 {
		t.Errorf("overLimit DryRun = supported:%v valid:%v errs:%v, want supported & invalid",
			dry.GetResourceTypeSupported(), dry.GetConfigurationValid(), dry.GetConfigurationErrors())
	}

	// Empty provider stays unsupported on Supports and InvalidArgument on cost RPCs.
	noProvider := &finfocusv1.ResourceDescriptor{ResourceType: "core/ResourceGroup"}
	if sup, err := calc.Supports(
		ctx,
		&finfocusv1.SupportsRequest{Resource: noProvider},
	); err != nil ||
		sup.GetSupported() {
		t.Errorf("noProvider Supports = (%v, %v), want unsupported", sup.GetSupported(), err)
	}
	if _, err := calc.GetProjectedCost(
		ctx,
		&finfocusv1.GetProjectedCostRequest{Resource: noProvider},
	); status.Code(
		err,
	) != codes.InvalidArgument {
		t.Errorf("noProvider GetProjectedCost = %v, want InvalidArgument", err)
	}
}

func TestZeroCostGetActualCost_WindowsAndFocus_LogsNoWarningAndHandlesZeroHours(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	past := now.Add(-24 * time.Hour)

	windows := []struct {
		name  string
		start *timestamppb.Timestamp
		end   *timestamppb.Timestamp
		hours float64
		exact bool
	}{
		{name: "no window", hours: pluginsdk.HoursPerMonth, exact: true},
		{name: "zero hour window", start: timestamppb.New(past), end: timestamppb.New(past), hours: 0, exact: true},
		{name: "24 hour window", start: timestamppb.New(past), end: timestamppb.New(now), hours: 24, exact: true},
		{name: "start only", start: timestamppb.New(past)},
	}

	for _, tc := range windows {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var logs bytes.Buffer
			calc := newZeroCostFailCalc(t, zerolog.New(&logs))
			calc.SetBillingAccountID("ba-process")

			resp, err := calc.GetActualCost(ctx, &finfocusv1.GetActualCostRequest{
				ResourceId: "rg-1",
				Resource: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "core/ResourceGroup",
				},
				Start:            tc.start,
				End:              tc.end,
				BillingAccountId: "ba-req",
			})
			if err != nil {
				t.Fatalf("GetActualCost() error = %v", err)
			}
			res := resp.GetResults()[0]
			if res.GetCost() != 0 {
				t.Errorf("cost = %v, want 0", res.GetCost())
			}
			if tc.exact && res.GetUsageAmount() != tc.hours {
				t.Errorf("usage_amount = %v, want %v", res.GetUsageAmount(), tc.hours)
			}
			if res.GetUsageUnit() != usageUnitHours {
				t.Errorf("usage_unit = %q, want %q", res.GetUsageUnit(), usageUnitHours)
			}
			if res.GetSource() != "azure-retail-prices[confidence:HIGH]" {
				t.Errorf("source = %q, want HIGH confidence", res.GetSource())
			}
			if res.GetFocusRecord() != nil {
				t.Errorf("focus_record = %v, want nil", res.GetFocusRecord())
			}
			assertNoFocusWarningLogged(t, logs.String())
		})
	}

	t.Run("legacy tags path", func(t *testing.T) {
		t.Parallel()

		var logs bytes.Buffer
		calc := newZeroCostFailCalc(t, zerolog.New(&logs))
		calc.SetBillingAccountID("ba-process")

		legacyResp, err := calc.GetActualCost(ctx, &finfocusv1.GetActualCostRequest{
			ResourceId: "rg-legacy",
			Tags:       map[string]string{"resource_type": "azure:network/subnet:Subnet"},
		})
		if err != nil {
			t.Fatalf("legacy GetActualCost() error = %v", err)
		}
		if got := legacyResp.GetResults()[0]; got.GetCost() != 0 || got.GetFocusRecord() != nil ||
			got.GetSource() != "azure-retail-prices[confidence:HIGH]" {
			t.Errorf("legacy result = %+v, want zero cost, HIGH confidence, nil FocusRecord", got)
		}
		assertNoFocusWarningLogged(t, logs.String())
	})

	t.Run("inverted window rejected", func(t *testing.T) {
		t.Parallel()

		calc := newZeroCostFailCalc(t, zerolog.Nop())
		_, invErr := calc.GetActualCost(ctx, &finfocusv1.GetActualCostRequest{
			ResourceId: "rg-inv",
			Resource: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "core/ResourceGroup",
			},
			Start: timestamppb.New(now),
			End:   timestamppb.New(past),
		})
		if status.Code(invErr) != codes.InvalidArgument {
			t.Errorf("inverted window code = %v, want InvalidArgument", status.Code(invErr))
		}
	})
}

func assertNoFocusWarningLogged(t *testing.T, logText string) {
	t.Helper()
	if strings.Contains(logText, "leaving FocusRecord unset") ||
		strings.Contains(logText, `"level":"warn"`) ||
		strings.Contains(logText, `"level":"error"`) {
		t.Errorf("unexpected FOCUS warning or error logged for zero-cost resource:\n%s", logText)
	}
}

func TestZeroCostOverGRPC_ThroughPluginSDKServer_ReturnsZeroWithoutHTTP(t *testing.T) {
	t.Parallel()

	calc := newZeroCostFailCalc(t, zerolog.Nop())
	calc.SetBillingAccountID("ba-grpc")
	client := newDiscoveryClient(t, calc)
	ctx := context.Background()

	desc := &finfocusv1.ResourceDescriptor{
		Provider:     providerAzure,
		ResourceType: "azure-native:resources:ResourceGroup",
	}
	wantDetail := zeroCostDetailFor(t, "core/ResourceGroup")

	sup, err := client.Supports(ctx, &finfocusv1.SupportsRequest{Resource: desc})
	if err != nil || !sup.GetSupported() {
		t.Fatalf("gRPC Supports = (%v, %v), want supported", sup, err)
	}

	dry, err := client.DryRun(ctx, &finfocusv1.DryRunRequest{
		Resource: &finfocusv1.ResourceDescriptor{ResourceType: desc.GetResourceType()},
	})
	if err != nil {
		t.Fatalf("gRPC DryRun error = %v", err)
	}
	assertSupportedDryRun(t, dry)

	proj, err := client.GetProjectedCost(ctx, &finfocusv1.GetProjectedCostRequest{Resource: desc})
	if err != nil {
		t.Fatalf("gRPC GetProjectedCost error = %v", err)
	}
	if proj.GetCostPerMonth() != 0 || proj.GetUnitPrice() != 0 || proj.GetCurrency() != "USD" ||
		proj.GetBillingDetail() != wantDetail {
		t.Fatalf("gRPC GetProjectedCost = %+v", proj)
	}

	actual, err := client.GetActualCost(ctx, &finfocusv1.GetActualCostRequest{
		ResourceId:       "rg-grpc",
		Resource:         desc,
		BillingAccountId: "ba-req",
	})
	if err != nil {
		t.Fatalf("gRPC GetActualCost error = %v", err)
	}
	if res := actual.GetResults()[0]; res.GetCost() != 0 || res.GetFocusRecord() != nil ||
		res.GetSource() != "azure-retail-prices[confidence:HIGH]" {
		t.Fatalf("gRPC GetActualCost result = %+v", res)
	}

	est, err := client.EstimateCost(ctx, &finfocusv1.EstimateCostRequest{ResourceType: desc.GetResourceType()})
	if err != nil {
		t.Fatalf("gRPC EstimateCost error = %v", err)
	}
	if est.GetCostMonthly() != 0 || est.GetCurrency() != "USD" ||
		est.GetSupportLifecycle() != nil || est.GetLicenseModel() != finfocusv1.LicenseModel_LICENSE_MODEL_UNSPECIFIED {
		t.Fatalf("gRPC EstimateCost = %+v", est)
	}

	specResp, err := client.GetPricingSpec(ctx, &finfocusv1.GetPricingSpecRequest{Resource: desc})
	if err != nil {
		t.Fatalf("gRPC GetPricingSpec error = %v", err)
	}
	spec := specResp.GetSpec()
	if spec.GetBillingMode() != "zero_cost" || spec.GetRatePerUnit() != 0 || spec.GetCurrency() != "USD" ||
		len(spec.GetMetricHints()) != 0 || len(spec.GetAssumptions()) != 1 {
		t.Fatalf("gRPC GetPricingSpec = %+v", spec)
	}
}

func zeroCostDetailFor(t *testing.T, canonical string) string {
	t.Helper()
	for _, entry := range zeroCostResources {
		if entry.canonical == canonical {
			return entry.detail
		}
	}
	t.Fatalf("no zero-cost entry for %q", canonical)
	return ""
}

func TestLookupZeroCost_PulumiTokens_MatchExpectedList(t *testing.T) {
	t.Parallel()

	want := map[string]string{
		"azure:core/resourceGroup:ResourceGroup":                        "core/ResourceGroup",
		"azure-native:resources:ResourceGroup":                          "core/ResourceGroup",
		"azure:network/virtualNetwork:VirtualNetwork":                   "network/VirtualNetwork",
		"azure-native:network:VirtualNetwork":                           "network/VirtualNetwork",
		"azure:network/subnet:Subnet":                                   "network/Subnet",
		"azure-native:network:Subnet":                                   "network/Subnet",
		"azure:network/networkInterface:NetworkInterface":               "network/NetworkInterface",
		"azure-native:network:NetworkInterface":                         "network/NetworkInterface",
		"azure:network/networkSecurityGroup:NetworkSecurityGroup":       "network/NetworkSecurityGroup",
		"azure-native:network:NetworkSecurityGroup":                     "network/NetworkSecurityGroup",
		"azure:network/networkSecurityRule:NetworkSecurityRule":         "network/NetworkSecurityRule",
		"azure-native:network:SecurityRule":                             "network/NetworkSecurityRule",
		"azure:network/routeTable:RouteTable":                           "network/RouteTable",
		"azure-native:network:RouteTable":                               "network/RouteTable",
		"azure:network/route:Route":                                     "network/Route",
		"azure-native:network:Route":                                    "network/Route",
		"azure:authorization/userAssignedIdentity:UserAssignedIdentity": "managedidentity/UserAssignedIdentity",
		"azure-native:managedidentity:UserAssignedIdentity":             "managedidentity/UserAssignedIdentity",
		"azure:authorization/assignment:Assignment":                     "authorization/RoleAssignment",
		"azure-native:authorization:RoleAssignment":                     "authorization/RoleAssignment",
	}
	if len(want) != 2*len(zeroCostResources) {
		t.Fatalf("expected list has %d tokens, table has %d entries", len(want), len(zeroCostResources))
	}
	for token, canonical := range want {
		if entry, ok := lookupZeroCost(token); !ok || entry.canonical != canonical {
			t.Errorf("lookupZeroCost(%s) = (%q, %v), want %q", token, entry.canonical, ok, canonical)
		}
	}
}

func TestZeroCostRPCs_StandardServiceEndpoint_IsNotFree(t *testing.T) {
	t.Parallel()

	const identifier = "/subscriptions/s/resourceGroups/rg/providers/Microsoft.Network/publicIPAddresses/ip"
	endpoint := func(id any) []any {
		return []any{
			map[string]any{"service": "Microsoft.KeyVault"},
			map[string]any{"service": "Microsoft.Storage", "networkIdentifier": map[string]any{"id": id}},
		}
	}
	basic := []any{map[string]any{"service": "Microsoft.Storage", "locations": []any{"*"}}}

	tests := []struct {
		name         string
		resourceType string
		attributes   map[string]any
		free         bool
	}{
		{
			"subnet standard",
			"azure-native:network:Subnet",
			map[string]any{"serviceEndpoints": endpoint(identifier)},
			false,
		},
		{"inline subnet standard", "azure-native:network:VirtualNetwork", map[string]any{
			"subnets": []any{map[string]any{"name": "a", "serviceEndpoints": endpoint(identifier)}},
		}, false},
		{"subnet basic", "azure-native:network:Subnet", map[string]any{"serviceEndpoints": basic}, true},
		{"subnet null identifier", "azure-native:network:Subnet", map[string]any{"serviceEndpoints": []any{
			map[string]any{"service": "Microsoft.Storage", "networkIdentifier": nil},
		}}, true},
		{"inline subnet basic", "azure-native:network:VirtualNetwork", map[string]any{
			"subnets": []any{map[string]any{"name": "a", "serviceEndpoints": basic}},
		}, true},
		{"unknown identifier", "azure-native:network:Subnet", map[string]any{
			"serviceEndpoints": endpoint(pulumiUnknownValue),
		}, true},
		{"service endpoint under another property", "azure-native:network:Subnet", map[string]any{
			"metadata": map[string]any{"serviceEndpoints": endpoint(identifier), "x": "y"},
		}, true},
		{"identifier outside a service endpoint", "azure-native:network:Subnet", map[string]any{
			"other": map[string]any{"networkIdentifier": identifier, "x": "y"},
		}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			calc := newZeroCostFailCalc(t, zerolog.Nop())
			ctx := context.Background()
			attrs, err := structpb.NewStruct(tt.attributes)
			if err != nil {
				t.Fatal(err)
			}
			desc := &finfocusv1.ResourceDescriptor{
				Provider: providerAzure, ResourceType: tt.resourceType, Attributes: attrs,
			}
			_, projectedErr := calc.GetProjectedCost(ctx, &finfocusv1.GetProjectedCostRequest{Resource: desc})
			_, actualErr := calc.GetActualCost(ctx, &finfocusv1.GetActualCostRequest{ResourceId: "r", Resource: desc})
			_, specErr := calc.GetPricingSpec(ctx, &finfocusv1.GetPricingSpecRequest{Resource: desc})
			_, estimateErr := calc.EstimateCost(ctx, &finfocusv1.EstimateCostRequest{
				ResourceType: tt.resourceType, Attributes: attrs,
			})
			want := codes.OK
			if !tt.free {
				want = codes.Unimplemented
			}
			for rpc, got := range map[string]error{
				"GetProjectedCost": projectedErr, "GetActualCost": actualErr,
				"GetPricingSpec": specErr, "EstimateCost": estimateErr,
			} {
				if status.Code(got) != want {
					t.Errorf("%s error = %v, want code %v", rpc, got, want)
				}
				if !tt.free && !strings.Contains(status.Convert(got).Message(), "service endpoint") {
					t.Errorf(
						"%s message = %q, want it to name the service endpoint",
						rpc,
						status.Convert(got).Message(),
					)
				}
			}
			supports, err := calc.Supports(ctx, &finfocusv1.SupportsRequest{Resource: desc})
			if err != nil || supports.GetSupported() != tt.free {
				t.Errorf("Supports = (%v, %v), want %v", supports.GetSupported(), err, tt.free)
			}
			dry, err := calc.DryRun(ctx, &finfocusv1.DryRunRequest{Resource: desc})
			if err != nil || dry.GetResourceTypeSupported() != tt.free {
				t.Errorf("DryRun = (%v, %v), want %v", dry.GetResourceTypeSupported(), err, tt.free)
			}
		})
	}
}
