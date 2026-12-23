package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"

	"github.com/rshade/finfocus-plugin-azure-public/internal/azureclient"
	"github.com/rshade/finfocus-plugin-azure-public/internal/meterdrift"
)

func TestCLI_ExitCodesAndReportOutput(t *testing.T) {
	t.Parallel()

	sampleCases := []meterdrift.Case{{
		Name: "bastion-basic",
		Resource: &finfocusv1.ResourceDescriptor{
			Provider:     "azure",
			ResourceType: "network/BastionHost",
			Region:       "eastus",
			Sku:          "Basic",
		},
		Meters: []meterdrift.Meter{{
			Region:    "eastus",
			Service:   "Azure Bastion",
			Product:   "Azure Bastion",
			SkuName:   "Basic",
			MeterName: "Basic Gateway",
			Unit:      "1 Hour",
		}},
	}}

	t.Run("exit 0 all ok to stdout", func(t *testing.T) {
		t.Parallel()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(azureclient.PriceResponse{
				Items: []azureclient.PriceItem{{
					ArmRegionName: "eastus",
					ServiceName:   "Azure Bastion",
					ProductName:   "Azure Bastion",
					SkuName:       "Basic",
					MeterName:     "Basic Gateway",
					UnitOfMeasure: "1 Hour",
					CurrencyCode:  "USD",
					Type:          "Consumption",
					RetailPrice:   0.19,
				}},
				Count: 1,
			})
		}))
		t.Cleanup(srv.Close)

		var stdout, stderr bytes.Buffer
		code := runWithConfig(nil, &stdout, &stderr, runConfig{
			baseURL:  srv.URL,
			cases:    sampleCases,
			retryMax: 0,
		})
		if code != meterdrift.ExitOK {
			t.Fatalf("exit code = %d, want %d (stderr: %s)", code, meterdrift.ExitOK, stderr.String())
		}
		if !strings.Contains(stdout.String(), "## OK") {
			t.Errorf("stdout missing report:\n%s", stdout.String())
		}
		if !strings.Contains(stderr.String(), `"level"`) {
			t.Errorf("stderr missing zerolog JSON output:\n%s", stderr.String())
		}
	})

	t.Run("exit 1 drift to report file", func(t *testing.T) {
		t.Parallel()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(azureclient.PriceResponse{Items: []azureclient.PriceItem{}, Count: 0})
		}))
		t.Cleanup(srv.Close)

		reportPath := filepath.Join(t.TempDir(), "drift.md")
		var stdout, stderr bytes.Buffer
		code := runWithConfig([]string{"-report", reportPath, "-timeout", "10s"}, &stdout, &stderr, runConfig{
			baseURL:  srv.URL,
			cases:    sampleCases,
			retryMax: 0,
		})
		if code != meterdrift.ExitDrift {
			t.Fatalf("exit code = %d, want %d", code, meterdrift.ExitDrift)
		}
		if stdout.Len() != 0 {
			t.Errorf("stdout should be empty when -report is set, got %q", stdout.String())
		}
		data, err := os.ReadFile(reportPath)
		if err != nil {
			t.Fatalf("ReadFile(%s) error = %v", reportPath, err)
		}
		if !strings.Contains(string(data), "## Missing") {
			t.Errorf("report file missing ## Missing:\n%s", string(data))
		}
	})

	t.Run("exit 2 only inconclusive", func(t *testing.T) {
		t.Parallel()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusServiceUnavailable)
		}))
		t.Cleanup(srv.Close)

		var stdout, stderr bytes.Buffer
		code := runWithConfig(nil, &stdout, &stderr, runConfig{
			baseURL:  srv.URL,
			cases:    sampleCases,
			retryMax: 0,
		})
		if code != meterdrift.ExitInconclusive {
			t.Fatalf("exit code = %d, want %d", code, meterdrift.ExitInconclusive)
		}
		if !strings.Contains(stdout.String(), "## Inconclusive") {
			t.Errorf("stdout missing ## Inconclusive:\n%s", stdout.String())
		}
	})

	t.Run("exit 3 usage and internal errors", func(t *testing.T) {
		t.Parallel()
		cases := [][]string{
			{"-unknown-flag"},
			{"extra-arg"},
			{"-timeout", "0s"},
			{"-timeout", "-5s"},
			{"-report", filepath.Join(t.TempDir(), "no-such-dir", "report.md")},
		}
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(azureclient.PriceResponse{Items: []azureclient.PriceItem{}, Count: 0})
		}))
		t.Cleanup(srv.Close)

		for _, args := range cases {
			var stdout, stderr bytes.Buffer
			code := runWithConfig(args, &stdout, &stderr, runConfig{
				baseURL:  srv.URL,
				cases:    sampleCases,
				retryMax: 0,
			})
			if code != meterdrift.ExitError {
				t.Errorf("args %v: exit code = %d, want %d", args, code, meterdrift.ExitError)
			}
		}
	})
}
