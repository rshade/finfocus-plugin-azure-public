package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"os/exec"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/rs/zerolog"
	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/rshade/finfocus-plugin-azure-public/internal/pricing"
)

func policyCleanEnv(extra ...string) []string {
	base := pluginEnv()
	env := make([]string, 0, len(base)+len(extra))
	for _, entry := range base {
		if strings.HasPrefix(entry, envSupportPolicy+"=") ||
			strings.HasPrefix(entry, envSupportUpgradeHorizonDays+"=") {
			continue
		}
		env = append(env, entry)
	}
	return append(env, extra...)
}

func TestParseSupportPolicy_ValidAndInvalidValues(t *testing.T) {
	t.Parallel()

	valid := []struct {
		name         string
		raw          string
		wantSeverity finfocusv1.PolicySeverity
		wantEnabled  bool
	}{
		{"empty defaults off", "", finfocusv1.PolicySeverity_POLICY_SEVERITY_UNSPECIFIED, false},
		{"spaces defaults off", "   ", finfocusv1.PolicySeverity_POLICY_SEVERITY_UNSPECIFIED, false},
		{"off lowercase", "off", finfocusv1.PolicySeverity_POLICY_SEVERITY_UNSPECIFIED, false},
		{"off mixed case trimmed", "  Off \t", finfocusv1.PolicySeverity_POLICY_SEVERITY_UNSPECIFIED, false},
		{"advisory lowercase", "advisory", finfocusv1.PolicySeverity_POLICY_SEVERITY_ADVISORY, true},
		{"advisory uppercase trimmed", " ADVISORY ", finfocusv1.PolicySeverity_POLICY_SEVERITY_ADVISORY, true},
		{"mandatory lowercase", "mandatory", finfocusv1.PolicySeverity_POLICY_SEVERITY_MANDATORY, true},
		{"mandatory mixed case trimmed", "\tMandatory ", finfocusv1.PolicySeverity_POLICY_SEVERITY_MANDATORY, true},
	}

	for _, tt := range valid {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			sev, enabled, err := parseSupportPolicy(tt.raw)
			if err != nil {
				t.Fatalf("parseSupportPolicy(%q) error = %v", tt.raw, err)
			}
			if sev != tt.wantSeverity || enabled != tt.wantEnabled {
				t.Fatalf("parseSupportPolicy(%q) = (%s, %v), want (%s, %v)",
					tt.raw, sev, enabled, tt.wantSeverity, tt.wantEnabled)
			}
		})
	}

	for _, invalid := range []string{"on", "true", "false", "warn", "error", "1"} {
		t.Run("invalid_"+invalid, func(t *testing.T) {
			t.Parallel()
			_, _, err := parseSupportPolicy(invalid)
			if err == nil {
				t.Fatalf("parseSupportPolicy(%q) succeeded, want error", invalid)
			}
			msg := err.Error()
			for _, want := range []string{envSupportPolicy, "off", "advisory", "mandatory"} {
				if !strings.Contains(msg, want) {
					t.Fatalf("error %q missing %q", msg, want)
				}
			}
		})
	}
}

func TestParseSupportUpgradeHorizonDays_ValidAndInvalidValues(t *testing.T) {
	t.Parallel()

	valid := []struct {
		name string
		raw  string
		want int
	}{
		{"empty defaults to 90", "", 90},
		{"whitespace defaults to 90", "   ", 90},
		{"zero allowed", "0", 0},
		{"typical value", "90", 90},
		{"trimmed value", " 30 ", 30},
		{"maximum 36500", "36500", 36500},
	}

	for _, tt := range valid {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := parseSupportUpgradeHorizonDays(tt.raw)
			if err != nil {
				t.Fatalf("parseSupportUpgradeHorizonDays(%q) error = %v", tt.raw, err)
			}
			if got != tt.want {
				t.Fatalf("parseSupportUpgradeHorizonDays(%q) = %d, want %d", tt.raw, got, tt.want)
			}
		})
	}

	for _, invalid := range []string{"-1", "-0", "+30", "36501", "90.5", "90d", "abc", "99999999999999999999999"} {
		t.Run("invalid_"+invalid, func(t *testing.T) {
			t.Parallel()
			_, err := parseSupportUpgradeHorizonDays(invalid)
			if err == nil {
				t.Fatalf("parseSupportUpgradeHorizonDays(%q) succeeded, want error", invalid)
			}
			if !strings.Contains(err.Error(), envSupportUpgradeHorizonDays) {
				t.Fatalf("error %q does not name %s", err.Error(), envSupportUpgradeHorizonDays)
			}
		})
	}
}

func TestLoadSupportPolicyConfig_PolicyOff_DoesNotReadHorizon(t *testing.T) {
	t.Parallel()

	for _, rawPolicy := range []string{"", "off", "OFF"} {
		t.Run("policy_"+rawPolicy, func(t *testing.T) {
			t.Parallel()
			cfg, err := loadSupportPolicyConfig(func(key string) string {
				if key == envSupportUpgradeHorizonDays {
					t.Fatalf("must not read %s when policy is off", envSupportUpgradeHorizonDays)
				}
				if key == envSupportPolicy {
					return rawPolicy
				}
				return ""
			})
			if err != nil {
				t.Fatalf("loadSupportPolicyConfig() error = %v", err)
			}
			if cfg.enabled {
				t.Fatal("cfg.enabled = true, want false")
			}
		})
	}
}

func TestServeConfig_SupportPolicyEnabled_PluginInfoMatchesGetPluginInfo(t *testing.T) {
	t.Parallel()

	calc := pricing.NewCalculator(zerolog.Nop())
	wrapped := pricing.NewSupportPolicyPlugin(
		calc,
		finfocusv1.PolicySeverity_POLICY_SEVERITY_ADVISORY,
		90,
		nil,
	)
	config := serveConfig(wrapped, 0)
	want, err := wrapped.GetPluginInfo(context.Background(), &finfocusv1.GetPluginInfoRequest{})
	if err != nil {
		t.Fatalf("GetPluginInfo() error = %v", err)
	}
	info := config.PluginInfo
	if info == nil {
		t.Fatal("ServeConfig.PluginInfo is nil")
	}
	if info.Name != want.GetName() || info.Version != want.GetVersion() {
		t.Fatalf("ServeConfig name/version = %s/%s, want %s/%s",
			info.Name, info.Version, want.GetName(), want.GetVersion())
	}
	if !slices.Equal(info.Capabilities, want.GetCapabilities()) {
		t.Fatalf("ServeConfig capabilities = %v, want %v", info.Capabilities, want.GetCapabilities())
	}
	if !slices.Contains(info.Capabilities, finfocusv1.PluginCapability_PLUGIN_CAPABILITY_POLICY_SOURCE) {
		t.Fatalf("ServeConfig capabilities %v missing POLICY_SOURCE", info.Capabilities)
	}
	if slices.Contains(pricing.PluginCapabilities(), finfocusv1.PluginCapability_PLUGIN_CAPABILITY_POLICY_SOURCE) {
		t.Fatalf("pricing.PluginCapabilities() must stay unchanged: %v", pricing.PluginCapabilities())
	}
	if !slices.Equal(info.Providers, want.GetProviders()) {
		t.Fatalf("ServeConfig providers = %v, want %v", info.Providers, want.GetProviders())
	}
}

func TestProcessSupportPolicy_InvalidSettings_FailsBeforePort(t *testing.T) {
	binaryPath := buildTestBinary(t)

	tests := []struct {
		name        string
		env         []string
		wantSubstrs []string
	}{
		{
			name: "invalid policy mode",
			env:  []string{envSupportPolicy + "=invalid"},
			wantSubstrs: []string{
				envSupportPolicy,
				"off",
				"advisory",
				"mandatory",
			},
		},
		{
			name: "negative horizon when advisory",
			env: []string{
				envSupportPolicy + "=advisory",
				envSupportUpgradeHorizonDays + "=-1",
			},
			wantSubstrs: []string{envSupportUpgradeHorizonDays},
		},
		{
			name: "horizon above max when mandatory",
			env: []string{
				envSupportPolicy + "=mandatory",
				envSupportUpgradeHorizonDays + "=36501",
			},
			wantSubstrs: []string{envSupportUpgradeHorizonDays},
		},
		{
			name: "non-integer horizon when advisory",
			env: []string{
				envSupportPolicy + "=advisory",
				envSupportUpgradeHorizonDays + "=90d",
			},
			wantSubstrs: []string{envSupportUpgradeHorizonDays},
		},
		{
			name: "invalid policy mode at fatal log level",
			env: []string{
				"FINFOCUS_LOG_LEVEL=fatal",
				envSupportPolicy + "=invalid",
			},
			wantSubstrs: []string{envSupportPolicy, "off", "advisory", "mandatory"},
		},
		{
			name: "invalid horizon with logging disabled",
			env: []string{
				"FINFOCUS_LOG_LEVEL=disabled",
				envSupportPolicy + "=advisory",
				envSupportUpgradeHorizonDays + "=-1",
			},
			wantSubstrs: []string{envSupportUpgradeHorizonDays},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, binaryPath)
			cmd.Env = policyCleanEnv(tt.env...)
			var stdoutBuf, stderrBuf bytes.Buffer
			cmd.Stdout = &stdoutBuf
			cmd.Stderr = &stderrBuf

			err := cmd.Run()
			if ctx.Err() != nil {
				t.Fatalf("plugin kept running with an invalid setting; stdout: %q", stdoutBuf.String())
			}
			if err == nil {
				t.Fatal("expected non-zero exit, got success")
			}
			var exitErr *exec.ExitError
			if !errors.As(err, &exitErr) || exitErr.ExitCode() == 0 {
				t.Fatalf("expected non-zero exit error, got %v", err)
			}
			if strings.Contains(stdoutBuf.String(), "PORT=") {
				t.Fatalf("stdout printed PORT line on invalid setting: %q", stdoutBuf.String())
			}
			stderr := stderrBuf.String()
			for _, sub := range tt.wantSubstrs {
				if !strings.Contains(stderr, sub) {
					t.Fatalf("stderr missing %q:\n%s", sub, stderr)
				}
			}
		})
	}
}

func startPluginBinaryAndDial(t *testing.T, extraEnv ...string) *grpc.ClientConn {
	t.Helper()

	binaryPath := buildTestBinary(t)
	cmd := exec.Command(binaryPath)
	cmd.Env = policyCleanEnv(extraEnv...)
	var stderrBuf bytes.Buffer
	cmd.Stderr = &stderrBuf
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("stdout pipe: %v", err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start plugin: %v", err)
	}

	lineChan := make(chan string, 1)
	go func() {
		scanner := bufio.NewScanner(stdout)
		if scanner.Scan() {
			lineChan <- scanner.Text()
		}
	}()

	var portLine string
	select {
	case portLine = <-lineChan:
	case <-time.After(10 * time.Second):
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatalf("timeout waiting for PORT=; stderr=%s", stderrBuf.String())
	}

	t.Cleanup(func() {
		_ = cmd.Process.Signal(syscall.SIGTERM)
		_ = cmd.Wait()
	})

	port, ok := strings.CutPrefix(portLine, "PORT=")
	if !ok || port == "" {
		t.Fatalf("unexpected stdout line %q; stderr=%s", portLine, stderrBuf.String())
	}

	conn, err := grpc.NewClient(
		"passthrough:///127.0.0.1:"+port,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("dial plugin on port %s: %v", port, err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func TestProcessSupportPolicy_PolicyOffWithInvalidHorizon_StartsAndOmitsPolicyService(t *testing.T) {
	conn := startPluginBinaryAndDial(
		t,
		envSupportPolicy+"=off",
		envSupportUpgradeHorizonDays+"=not-a-number",
	)
	ctx := context.Background()

	info, err := finfocusv1.NewCostSourceServiceClient(conn).GetPluginInfo(ctx, &finfocusv1.GetPluginInfoRequest{})
	if err != nil {
		t.Fatalf("GetPluginInfo() error = %v", err)
	}
	if !slices.Equal(info.GetCapabilities(), pricing.PluginCapabilities()) {
		t.Fatalf("capabilities = %v, want %v", info.GetCapabilities(), pricing.PluginCapabilities())
	}

	_, err = finfocusv1.NewPolicySourceServiceClient(conn).EvaluatePolicies(ctx, &finfocusv1.EvaluatePoliciesRequest{
		Resources: []*finfocusv1.ResourceDescriptor{
			{
				Provider:     "azure",
				ResourceType: "azure-native:containerservice:ManagedCluster",
			},
		},
	})
	if status.Code(err) != codes.Unimplemented {
		t.Fatalf("EvaluatePolicies() code = %s, want Unimplemented (err=%v)", status.Code(err), err)
	}
}

func TestProcessSupportPolicy_PolicyEnabled_ServesPolicyServiceOverGRPC(t *testing.T) {
	conn := startPluginBinaryAndDial(
		t,
		envSupportPolicy+"=mandatory",
		envSupportUpgradeHorizonDays+"=36500",
	)
	ctx := context.Background()

	info, err := finfocusv1.NewCostSourceServiceClient(conn).GetPluginInfo(ctx, &finfocusv1.GetPluginInfoRequest{})
	if err != nil {
		t.Fatalf("GetPluginInfo() error = %v", err)
	}
	if !slices.Contains(info.GetCapabilities(), finfocusv1.PluginCapability_PLUGIN_CAPABILITY_POLICY_SOURCE) {
		t.Fatalf("capabilities %v missing POLICY_SOURCE", info.GetCapabilities())
	}

	// 1.37 is supported until 2027-10-31, so it fails at the longest horizon on
	// any date, but passes at the default one until 2027-08-03.
	attrs, err := structpb.NewStruct(map[string]any{"kubernetesVersion": "1.37"})
	if err != nil {
		t.Fatalf("NewStruct: %v", err)
	}
	resp, err := finfocusv1.NewPolicySourceServiceClient(conn).
		EvaluatePolicies(ctx, &finfocusv1.EvaluatePoliciesRequest{
			Resources: []*finfocusv1.ResourceDescriptor{
				{
					Provider:     "azure",
					ResourceType: "azure-native:containerservice:ManagedCluster",
					Attributes:   attrs,
				},
			},
		})
	if err != nil {
		t.Fatalf("EvaluatePolicies() error = %v", err)
	}
	outcome := resp.GetResults()[0].GetEvaluation().GetOutcomes()[0]
	if outcome.GetOutcome() != finfocusv1.PolicyOutcome_POLICY_OUTCOME_FAIL ||
		outcome.GetSeverity() != finfocusv1.PolicySeverity_POLICY_SEVERITY_MANDATORY {
		t.Fatalf("outcome = (%s, %s), want (FAIL, MANDATORY)", outcome.GetOutcome(), outcome.GetSeverity())
	}
}

func TestLoadSupportPolicyConfig_PolicyOn_KeepsConfiguredHorizon(t *testing.T) {
	tests := []struct {
		name    string
		horizon string
		want    int
	}{
		{name: "unset uses the default", want: 90},
		{name: "override", horizon: "30", want: 30},
		{name: "zero", horizon: "0", want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := map[string]string{
				envSupportPolicy:             "mandatory",
				envSupportUpgradeHorizonDays: tt.horizon,
			}
			got, err := loadSupportPolicyConfig(func(key string) string { return env[key] })
			if err != nil {
				t.Fatalf("loadSupportPolicyConfig() error = %v", err)
			}
			want := supportPolicyConfig{
				enabled:     true,
				severity:    finfocusv1.PolicySeverity_POLICY_SEVERITY_MANDATORY,
				horizonDays: tt.want,
			}
			if got != want {
				t.Errorf("loadSupportPolicyConfig() = %+v, want %+v", got, want)
			}
		})
	}
}
