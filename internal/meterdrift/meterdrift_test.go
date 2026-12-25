package meterdrift_test

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/rs/zerolog"
	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"

	"github.com/rshade/finfocus-plugin-azure-public/internal/azureclient"
	"github.com/rshade/finfocus-plugin-azure-public/internal/meterdrift"
	"github.com/rshade/finfocus-plugin-azure-public/internal/pricing"
)

func newTestCachedClient(t *testing.T, baseURL string) *azureclient.CachedClient {
	t.Helper()

	cfg := azureclient.DefaultConfig()
	cfg.BaseURL = baseURL
	cfg.RetryMax = 0
	cfg.RetryWaitMin = time.Millisecond
	cfg.RetryWaitMax = 5 * time.Millisecond
	cfg.Timeout = 5 * time.Second
	cfg.Logger = zerolog.Nop()

	client, err := azureclient.NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient() error = %v", err)
	}

	cacheCfg := azureclient.DefaultCacheConfig()
	cacheCfg.Logger = zerolog.Nop()
	cached, err := azureclient.NewCachedClient(client, cacheCfg)
	if err != nil {
		client.Close()
		t.Fatalf("NewCachedClient() error = %v", err)
	}
	t.Cleanup(func() { cached.Close() })
	return cached
}

var (
	reFilterRegion   = regexp.MustCompile(`armRegionName eq '((?:''|[^'])*)'`)
	reFilterService  = regexp.MustCompile(`serviceName eq '((?:''|[^'])*)'`)
	reFilterProduct  = regexp.MustCompile(`productName eq '((?:''|[^'])*)'`)
	reFilterSkuName  = regexp.MustCompile(`skuName eq '((?:''|[^'])*)'`)
	reFilterArmSKU   = regexp.MustCompile(`armSkuName eq '((?:''|[^'])*)'`)
	reFilterCurrency = regexp.MustCompile(`currencyCode eq '((?:''|[^'])*)'`)
	reFilterType     = regexp.MustCompile(`priceType eq '((?:''|[^'])*)'`)
)

func extractODataString(filter string, re *regexp.Regexp) (string, bool) {
	m := re.FindStringSubmatch(filter)
	if m == nil {
		return "", false
	}
	return strings.ReplaceAll(m[1], "''", "'"), true
}

func filterPriceItems(filter string, items []azureclient.PriceItem) []azureclient.PriceItem {
	region, hasRegion := extractODataString(filter, reFilterRegion)
	service, hasService := extractODataString(filter, reFilterService)
	product, hasProduct := extractODataString(filter, reFilterProduct)
	skuName, hasSkuName := extractODataString(filter, reFilterSkuName)
	armSKU, hasArmSKU := extractODataString(filter, reFilterArmSKU)
	currency, hasCurrency := extractODataString(filter, reFilterCurrency)
	priceType, hasType := extractODataString(filter, reFilterType)

	out := make([]azureclient.PriceItem, 0, len(items))
	for _, it := range items {
		if hasRegion && it.ArmRegionName != region {
			continue
		}
		if hasService && it.ServiceName != service {
			continue
		}
		if hasProduct && it.ProductName != product {
			continue
		}
		if hasSkuName && it.SkuName != skuName {
			continue
		}
		if hasArmSKU && it.ArmSkuName != "" && it.ArmSkuName != armSKU {
			continue
		}
		if hasCurrency && it.CurrencyCode != currency {
			continue
		}
		if hasType && it.Type != priceType {
			continue
		}
		out = append(out, it)
	}
	return out
}

func priceItemsFromMeters(meters []meterdrift.Meter) []azureclient.PriceItem {
	items := make([]azureclient.PriceItem, 0, len(meters))
	for i, m := range meters {
		price := 0.11 + float64(i)*0.07
		items = append(items, azureclient.PriceItem{
			ArmRegionName: m.Region,
			ServiceName:   m.Service,
			ProductName:   m.Product,
			SkuName:       m.SkuName,
			MeterName:     m.MeterName,
			UnitOfMeasure: m.Unit,
			CurrencyCode:  "USD",
			Type:          "Consumption",
			RetailPrice:   price,
			UnitPrice:     price,
		})
	}
	return items
}

func newFakeRetailServer(t *testing.T, items []azureclient.PriceItem) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		matched := filterPriceItems(r.URL.Query().Get("$filter"), items)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(azureclient.PriceResponse{
			BillingCurrency: "USD",
			Items:           matched,
			Count:           len(matched),
		})
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestCases_SupportedResourceTypes_AllCoveredOrZeroCost(t *testing.T) {
	t.Parallel()

	cases := meterdrift.Cases()
	if len(cases) == 0 {
		t.Fatal("Cases() returned empty slice")
	}

	seenNames := make(map[string]bool, len(cases))
	coveredTypes := make(map[string]bool, len(cases))
	for _, c := range cases {
		if strings.TrimSpace(c.Name) == "" {
			t.Fatal("found case with empty Name")
		}
		if seenNames[c.Name] {
			t.Fatalf("duplicate case name %q", c.Name)
		}
		seenNames[c.Name] = true
		if c.Resource == nil {
			t.Fatalf("case %q has nil Resource", c.Name)
		}
		if len(c.Meters) == 0 {
			t.Fatalf("case %q has no Meters", c.Name)
		}
		for i, m := range c.Meters {
			if m.Service == "" || m.Product == "" || m.SkuName == "" || m.MeterName == "" || m.Unit == "" {
				t.Fatalf("case %q meter[%d] has incomplete identity: %+v", c.Name, i, m)
			}
		}
		coveredTypes[strings.ToLower(c.Resource.GetResourceType())] = true
	}

	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)

	cached := newTestCachedClient(t, srv.URL)
	calc := pricing.NewCalculator(zerolog.Nop(), cached)

	for _, typ := range pricing.SupportedResourceTypes() {
		if coveredTypes[strings.ToLower(typ)] {
			continue
		}
		before := hits.Load()
		resp, err := calc.GetPricingSpec(context.Background(), &finfocusv1.GetPricingSpecRequest{
			Resource: &finfocusv1.ResourceDescriptor{
				Provider:     "azure",
				ResourceType: typ,
			},
		})
		if err != nil {
			t.Errorf(
				"supported resource type %q has no case in meterdrift.Cases() and GetPricingSpec failed: %v",
				typ,
				err,
			)
			continue
		}
		if hits.Load() != before {
			t.Errorf("supported resource type %q made HTTP requests without a case in meterdrift.Cases()", typ)
			continue
		}
		if mode := resp.GetSpec().GetBillingMode(); mode != "zero_cost" {
			t.Errorf(
				"supported resource type %q has no case in meterdrift.Cases() and billing_mode = %q, want zero_cost",
				typ,
				mode,
			)
		}
	}
}

func TestCases_ExactMeters_QuoteSucceedsAndEveryMeterIsNecessary(t *testing.T) {
	t.Parallel()

	for _, c := range meterdrift.Cases() {
		t.Run(c.Name, func(t *testing.T) {
			t.Parallel()

			fullItems := priceItemsFromMeters(c.Meters)
			fullSrv := newFakeRetailServer(t, fullItems)
			fullCached := newTestCachedClient(t, fullSrv.URL)

			// Verify Check succeeds cleanly for every meter and the quote.
			results := meterdrift.Check(context.Background(), fullCached, []meterdrift.Case{c})
			wantResults := len(c.Meters) + 1
			if len(results) != wantResults {
				t.Fatalf("Check() returned %d results, want %d", len(results), wantResults)
			}
			for _, r := range results {
				if r.Status != meterdrift.StatusOK {
					t.Fatalf("result %+v status = %q, want ok (detail: %s)", r, r.Status, r.Detail)
				}
			}

			// Quote directly with a fresh cached client to capture full monthly cost.
			quoteCached := newTestCachedClient(t, fullSrv.URL)
			calc := pricing.NewCalculator(zerolog.Nop(), quoteCached)
			fullResp, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
				Resource: c.Resource,
			})
			if err != nil {
				t.Fatalf("GetProjectedCost() with listed meters failed: %v", err)
			}
			fullCost := fullResp.GetCostPerMonth()
			if fullCost <= 0 {
				t.Fatalf("GetProjectedCost() cost_per_month = %v, want > 0", fullCost)
			}

			// Removing any one listed meter must make the quote fail or change its cost.
			for dropIdx := range c.Meters {
				subset := make([]meterdrift.Meter, 0, len(c.Meters)-1)
				subset = append(subset, c.Meters[:dropIdx]...)
				subset = append(subset, c.Meters[dropIdx+1:]...)

				subSrv := newFakeRetailServer(t, priceItemsFromMeters(subset))
				subCached := newTestCachedClient(t, subSrv.URL)
				subCalc := pricing.NewCalculator(zerolog.Nop(), subCached)

				subResp, subErr := subCalc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
					Resource: c.Resource,
				})
				if subErr == nil && math.Abs(subResp.GetCostPerMonth()-fullCost) <= 1e-9 {
					t.Errorf(
						"removing meter[%d] (%+v) left quote unchanged at %.6f; meter is redundant or shadowed by fallback",
						dropIdx,
						c.Meters[dropIdx],
						fullCost,
					)
				}
			}
		})
	}
}

func TestCheck_MissingMeter_EmptyPageAndNoMatchingRow(t *testing.T) {
	t.Parallel()

	sampleCase := meterdrift.Case{
		Name: "disk-test",
		Resource: &finfocusv1.ResourceDescriptor{
			Provider:     "azure",
			ResourceType: "storage/ManagedDisk",
			Region:       "eastus",
			Sku:          "Premium_SSD_LRS",
			Tags:         map[string]string{"size_gb": "128"},
		},
		Meters: []meterdrift.Meter{{
			Region:    "eastus",
			Service:   "Storage",
			Product:   "Premium SSD Managed Disks",
			SkuName:   "P10 LRS",
			MeterName: "P10 LRS Disk",
			Unit:      "1/Month",
		}},
	}

	t.Run("empty page is missing not inconclusive", func(t *testing.T) {
		t.Parallel()
		srv := newFakeRetailServer(t, nil)
		cached := newTestCachedClient(t, srv.URL)

		results := meterdrift.Check(context.Background(), cached, []meterdrift.Case{sampleCase})
		if len(results) != 2 {
			t.Fatalf("len(results) = %d, want 2", len(results))
		}
		if results[0].Status != meterdrift.StatusMissing {
			t.Fatalf("meter status = %q, want missing", results[0].Status)
		}
		if results[1].Status != meterdrift.StatusMissing {
			t.Fatalf("quote status = %q, want missing", results[1].Status)
		}
	})

	t.Run("unrelated row on page is missing", func(t *testing.T) {
		t.Parallel()
		srv := newFakeRetailServer(t, []azureclient.PriceItem{{
			ArmRegionName: "eastus",
			ServiceName:   "Storage",
			ProductName:   "Premium SSD Managed Disks",
			SkuName:       "P10 LRS",
			MeterName:     "P10 LRS Disk Mount",
			UnitOfMeasure: "1/Month",
			CurrencyCode:  "USD",
			Type:          "Consumption",
			RetailPrice:   1.23,
		}})
		cached := newTestCachedClient(t, srv.URL)

		results := meterdrift.Check(context.Background(), cached, []meterdrift.Case{sampleCase})
		if results[0].Status != meterdrift.StatusMissing {
			t.Fatalf("meter status = %q, want missing", results[0].Status)
		}
	})
}

func TestCheck_DuplicateMeter_ConflictingPriceOrCurrency(t *testing.T) {
	t.Parallel()

	base := azureclient.PriceItem{
		ArmRegionName:    "eastus",
		ServiceName:      "Azure Bastion",
		ProductName:      "Azure Bastion",
		SkuName:          "Basic",
		MeterName:        "Basic Gateway",
		UnitOfMeasure:    "1 Hour",
		CurrencyCode:     "USD",
		Type:             "Consumption",
		RetailPrice:      0.19,
		TierMinimumUnits: 0,
	}
	c := meterdrift.Case{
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
	}

	t.Run("conflicting prices at same tierMinimumUnits", func(t *testing.T) {
		t.Parallel()
		conflict := base
		conflict.RetailPrice = 0.25
		srv := newFakeRetailServer(t, []azureclient.PriceItem{base, conflict})
		cached := newTestCachedClient(t, srv.URL)

		results := meterdrift.Check(context.Background(), cached, []meterdrift.Case{c})
		if results[0].Status != meterdrift.StatusDuplicate {
			t.Fatalf("meter status = %q, want duplicate (detail: %s)", results[0].Status, results[0].Detail)
		}
		if results[1].Status != meterdrift.StatusDuplicate {
			t.Fatalf("quote status = %q, want duplicate (detail: %s)", results[1].Status, results[1].Detail)
		}
	})

	t.Run("conflicting currencies at same tierMinimumUnits", func(t *testing.T) {
		t.Parallel()
		conflict := base
		conflict.CurrencyCode = "EUR"
		// Serve both rows regardless of currency filter to simulate an API anomaly.
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(azureclient.PriceResponse{
				Items: []azureclient.PriceItem{base, conflict},
				Count: 2,
			})
		}))
		t.Cleanup(srv.Close)
		cached := newTestCachedClient(t, srv.URL)

		results := meterdrift.Check(context.Background(), cached, []meterdrift.Case{c})
		if results[0].Status != meterdrift.StatusDuplicate {
			t.Fatalf("meter status = %q, want duplicate (detail: %s)", results[0].Status, results[0].Detail)
		}
	})
}

func TestCheck_TierBandsEqualDuplicatesAndPriceChange_AreOK(t *testing.T) {
	t.Parallel()

	c := meterdrift.Case{
		Name: "storage-bands",
		Resource: &finfocusv1.ResourceDescriptor{
			Provider:     "azure",
			ResourceType: "storage/StorageAccount",
			Region:       "eastus",
			Sku:          "Hot LRS",
			Tags:         map[string]string{"size_gb": "100"},
		},
		Meters: []meterdrift.Meter{{
			Region:    "eastus",
			Service:   "Storage",
			Product:   "General Block Blob v2",
			SkuName:   "Hot LRS",
			MeterName: "Hot LRS Data Stored",
			Unit:      "1 GB/Month",
		}},
	}

	// Multiple tier bands, an equal-price duplicate at tier 0, and a completely different price (99.50).
	items := []azureclient.PriceItem{
		{
			ArmRegionName:    "eastus",
			ServiceName:      "Storage",
			ProductName:      "General Block Blob v2",
			SkuName:          "Hot LRS",
			MeterName:        "Hot LRS Data Stored",
			UnitOfMeasure:    "1 GB/Month",
			CurrencyCode:     "USD",
			Type:             "Consumption",
			RetailPrice:      99.50,
			TierMinimumUnits: 0,
		},
		{
			ArmRegionName:    "eastus",
			ServiceName:      "Storage",
			ProductName:      "General Block Blob v2",
			SkuName:          "Hot LRS",
			MeterName:        "Hot LRS Data Stored",
			UnitOfMeasure:    "1 GB/Month",
			CurrencyCode:     "USD",
			Type:             "Consumption",
			RetailPrice:      99.50,
			TierMinimumUnits: 0,
		},
		{
			ArmRegionName:    "eastus",
			ServiceName:      "Storage",
			ProductName:      "General Block Blob v2",
			SkuName:          "Hot LRS",
			MeterName:        "Hot LRS Data Stored",
			UnitOfMeasure:    "1 GB/Month",
			CurrencyCode:     "USD",
			Type:             "Consumption",
			RetailPrice:      88.00,
			TierMinimumUnits: 51200,
		},
	}

	srv := newFakeRetailServer(t, items)
	cached := newTestCachedClient(t, srv.URL)

	results := meterdrift.Check(context.Background(), cached, []meterdrift.Case{c})
	for _, r := range results {
		if r.Status != meterdrift.StatusOK {
			t.Fatalf("result %+v status = %q, want ok (detail: %s)", r, r.Status, r.Detail)
		}
	}
}

func TestCheck_ClosedAndReservationRows_Ignored(t *testing.T) {
	t.Parallel()

	c := meterdrift.Case{
		Name: "bastion-closed-reservation",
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
	}

	closed := azureclient.PriceItem{
		ArmRegionName:    "eastus",
		ServiceName:      "Azure Bastion",
		ProductName:      "Azure Bastion",
		SkuName:          "Basic",
		MeterName:        "Basic Gateway",
		UnitOfMeasure:    "1 Hour",
		CurrencyCode:     "USD",
		Type:             "Consumption",
		RetailPrice:      0.10,
		EffectiveEndDate: "2024-01-01T00:00:00Z",
	}
	reservation := azureclient.PriceItem{
		ArmRegionName: "eastus",
		ServiceName:   "Azure Bastion",
		ProductName:   "Azure Bastion",
		SkuName:       "Basic",
		MeterName:     "Basic Gateway",
		UnitOfMeasure: "1 Hour",
		CurrencyCode:  "USD",
		Type:          "Reservation",
		RetailPrice:   0.12,
	}
	open := azureclient.PriceItem{
		ArmRegionName: "eastus",
		ServiceName:   "Azure Bastion",
		ProductName:   "Azure Bastion",
		SkuName:       "Basic",
		MeterName:     "Basic Gateway",
		UnitOfMeasure: "1 Hour",
		CurrencyCode:  "USD",
		Type:          "Consumption",
		RetailPrice:   0.19,
	}

	t.Run("scheduled price change is ok", func(t *testing.T) {
		t.Parallel()
		ending := open
		ending.EffectiveEndDate = "2999-01-01T00:00:00Z"
		next := open
		next.EffectiveStartDate = "2999-01-01T00:00:00Z"
		next.RetailPrice = 0.25
		srv := newFakeRetailServer(t, []azureclient.PriceItem{ending, next})
		cached := newTestCachedClient(t, srv.URL)
		for _, r := range meterdrift.Check(context.Background(), cached, []meterdrift.Case{c}) {
			if r.Status != meterdrift.StatusOK {
				t.Fatalf("result %+v, want ok", r)
			}
		}
	})

	t.Run("only closed row is missing", func(t *testing.T) {
		t.Parallel()
		srv := newFakeRetailServer(t, []azureclient.PriceItem{closed})
		cached := newTestCachedClient(t, srv.URL)
		results := meterdrift.Check(context.Background(), cached, []meterdrift.Case{c})
		if results[0].Status != meterdrift.StatusMissing {
			t.Fatalf("meter status = %q, want missing", results[0].Status)
		}
	})

	t.Run("changed unit is missing", func(t *testing.T) {
		t.Parallel()
		changed := open
		changed.UnitOfMeasure = "1/Day"
		srv := newFakeRetailServer(t, []azureclient.PriceItem{changed})
		cached := newTestCachedClient(t, srv.URL)
		results := meterdrift.Check(context.Background(), cached, []meterdrift.Case{c})
		if results[0].Status != meterdrift.StatusMissing {
			t.Fatalf("meter status = %q, want missing", results[0].Status)
		}
	})

	t.Run("more pages than the plugin reads is drift", func(t *testing.T) {
		t.Parallel()
		var srv *httptest.Server
		srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(azureclient.PriceResponse{
				Items:        []azureclient.PriceItem{open},
				NextPageLink: srv.URL,
				Count:        1,
			})
		}))
		t.Cleanup(srv.Close)
		cached := newTestCachedClient(t, srv.URL)
		for _, r := range meterdrift.Check(context.Background(), cached, []meterdrift.Case{c}) {
			if r.Status != meterdrift.StatusMissing || !strings.Contains(r.Detail, "pagination") {
				t.Errorf("result %+v, want missing naming the pagination limit", r)
			}
		}
	})

	t.Run("only reservation row is missing", func(t *testing.T) {
		t.Parallel()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(azureclient.PriceResponse{
				Items: []azureclient.PriceItem{reservation},
				Count: 1,
			})
		}))
		t.Cleanup(srv.Close)
		cached := newTestCachedClient(t, srv.URL)
		results := meterdrift.Check(context.Background(), cached, []meterdrift.Case{c})
		if results[0].Status != meterdrift.StatusMissing {
			t.Fatalf("meter status = %q, want missing", results[0].Status)
		}
	})

	t.Run("open row with closed and reservation decoys is ok", func(t *testing.T) {
		t.Parallel()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(azureclient.PriceResponse{
				Items: []azureclient.PriceItem{closed, reservation, open},
				Count: 3,
			})
		}))
		t.Cleanup(srv.Close)
		cached := newTestCachedClient(t, srv.URL)
		results := meterdrift.Check(context.Background(), cached, []meterdrift.Case{c})
		for _, r := range results {
			if r.Status != meterdrift.StatusOK {
				t.Fatalf("result %+v status = %q, want ok (detail: %s)", r, r.Status, r.Detail)
			}
		}
	})
}

func TestCheck_InconclusiveErrors_ClassifiedCorrectly(t *testing.T) {
	t.Parallel()

	sampleCase := meterdrift.Case{
		Name: "bastion-inconclusive",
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
	}

	tests := []struct {
		name    string
		handler http.HandlerFunc
		timeout time.Duration
	}{
		{
			name: "rate limited 429",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusTooManyRequests)
				_, _ = w.Write([]byte("slow down"))
			},
		},
		{
			name: "service unavailable 503",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = w.Write([]byte("unavailable"))
			},
		},
		{
			name: "request failed 500",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte("boom"))
			},
		},
		{
			name: "invalid response non-JSON",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte("<html>gateway hiccup</html>"))
			},
		},
		{
			name: "context deadline exceeded",
			handler: func(w http.ResponseWriter, r *http.Request) {
				<-r.Context().Done()
				w.WriteHeader(http.StatusGatewayTimeout)
			},
			timeout: 40 * time.Millisecond,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			srv := httptest.NewServer(tt.handler)
			t.Cleanup(srv.Close)

			cached := newTestCachedClient(t, srv.URL)
			ctx := context.Background()
			if tt.timeout > 0 {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, tt.timeout)
				defer cancel()
			}

			noWait := func(context.Context, time.Duration) error { return nil }
			results := meterdrift.Check(
				ctx,
				cached,
				[]meterdrift.Case{sampleCase},
				meterdrift.WithWait(noWait),
				meterdrift.WithInvalidResponseRetries(2),
			)
			if len(results) != 2 {
				t.Fatalf("len(results) = %d, want 2", len(results))
			}
			for _, r := range results {
				if r.Status != meterdrift.StatusInconclusive {
					t.Errorf("result %+v status = %q, want inconclusive (detail: %s)", r, r.Status, r.Detail)
				}
			}
		})
	}
}

func TestCheck_InvalidResponse_RetriesWithInjectedWait(t *testing.T) {
	t.Parallel()

	c := meterdrift.Case{
		Name: "bastion-retry",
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
	}

	t.Run("succeeds after two invalid responses", func(t *testing.T) {
		t.Parallel()
		var attempts atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if attempts.Add(1) <= 2 {
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte("not json"))
				return
			}
			matched := filterPriceItems(r.URL.Query().Get("$filter"), priceItemsFromMeters(c.Meters))
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(azureclient.PriceResponse{Items: matched, Count: len(matched)})
		}))
		t.Cleanup(srv.Close)

		var waits atomic.Int32
		waitFn := func(_ context.Context, d time.Duration) error {
			if d <= 0 {
				t.Errorf("wait duration = %v, want > 0", d)
			}
			waits.Add(1)
			return nil
		}

		cached := newTestCachedClient(t, srv.URL)
		results := meterdrift.Check(
			context.Background(),
			cached,
			[]meterdrift.Case{c},
			meterdrift.WithWait(waitFn),
			meterdrift.WithInvalidResponseRetries(3),
		)
		for _, r := range results {
			if r.Status != meterdrift.StatusOK {
				t.Fatalf("result %+v status = %q, want ok (detail: %s)", r, r.Status, r.Detail)
			}
		}
		if waits.Load() != 2 {
			t.Fatalf("wait count = %d, want 2", waits.Load())
		}
	})

	t.Run("exhausts retries and returns inconclusive", func(t *testing.T) {
		t.Parallel()
		var attempts atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			attempts.Add(1)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("still not json"))
		}))
		t.Cleanup(srv.Close)

		var waits atomic.Int32
		waitFn := func(_ context.Context, _ time.Duration) error {
			waits.Add(1)
			return nil
		}

		cached := newTestCachedClient(t, srv.URL)
		results := meterdrift.Check(
			context.Background(),
			cached,
			[]meterdrift.Case{c},
			meterdrift.WithWait(waitFn),
			meterdrift.WithInvalidResponseRetries(2),
		)
		if results[0].Status != meterdrift.StatusInconclusive {
			t.Fatalf("meter status = %q, want inconclusive", results[0].Status)
		}
		if results[1].Status != meterdrift.StatusInconclusive {
			t.Fatalf("quote status = %q, want inconclusive", results[1].Status)
		}
		// 2 retries for meter + 2 retries for quote = 4 waits.
		if waits.Load() != 4 {
			t.Fatalf("wait count = %d, want 4", waits.Load())
		}
	})

	t.Run("stops retrying when wait returns context error", func(t *testing.T) {
		t.Parallel()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("bad json"))
		}))
		t.Cleanup(srv.Close)

		waitFn := func(_ context.Context, _ time.Duration) error {
			return context.DeadlineExceeded
		}
		cached := newTestCachedClient(t, srv.URL)
		results := meterdrift.Check(
			context.Background(),
			cached,
			[]meterdrift.Case{c},
			meterdrift.WithWait(waitFn),
			meterdrift.WithInvalidResponseRetries(3),
		)
		if results[0].Status != meterdrift.StatusInconclusive {
			t.Fatalf("meter status = %q, want inconclusive", results[0].Status)
		}
	})
}

func TestCheck_UnlistedAmbiguityAndNotFoundOnQuote_ReportedAsDrift(t *testing.T) {
	t.Parallel()

	t.Run("unlisted ambiguity found by quote", func(t *testing.T) {
		t.Parallel()
		c := meterdrift.Case{
			Name: "cosmos-autoscale-ambiguity",
			Resource: &finfocusv1.ResourceDescriptor{
				Provider:     "azure",
				ResourceType: "cosmosdb/Account",
				Region:       "eastus",
				Tags:         map[string]string{"pricing_model": "autoscale", "ru_per_second": "4000"},
			},
			Meters: []meterdrift.Meter{{
				Region:    "eastus",
				Service:   "Azure Cosmos DB",
				Product:   "Azure Cosmos DB autoscale",
				SkuName:   "AP1",
				MeterName: "AP1 100 RUs",
				Unit:      "1/Hour",
			}},
		}
		// AP1 is unique and fine, but AP2 on the same page has a conflicting price,
		// causing pricing.Calculator's Cosmos autoscale selector to return an ambiguity error.
		items := []azureclient.PriceItem{
			{
				ArmRegionName: "eastus",
				ServiceName:   "Azure Cosmos DB",
				ProductName:   "Azure Cosmos DB autoscale",
				SkuName:       "AP1",
				MeterName:     "AP1 100 RUs",
				UnitOfMeasure: "1/Hour",
				CurrencyCode:  "USD",
				Type:          "Consumption",
				RetailPrice:   0.012,
			},
			{
				ArmRegionName: "eastus",
				ServiceName:   "Azure Cosmos DB",
				ProductName:   "Azure Cosmos DB autoscale",
				SkuName:       "AP2",
				MeterName:     "AP2 100 RUs",
				UnitOfMeasure: "1/Hour",
				CurrencyCode:  "USD",
				Type:          "Consumption",
				RetailPrice:   0.015,
			},
		}

		srv := newFakeRetailServer(t, items)
		cached := newTestCachedClient(t, srv.URL)
		results := meterdrift.Check(context.Background(), cached, []meterdrift.Case{c})
		if len(results) != 2 {
			t.Fatalf("len(results) = %d, want 2", len(results))
		}
		if results[0].Status != meterdrift.StatusOK {
			t.Fatalf("listed meter status = %q, want ok (detail: %s)", results[0].Status, results[0].Detail)
		}
		if results[1].Status != meterdrift.StatusDuplicate {
			t.Fatalf("quote status = %q, want duplicate (detail: %s)", results[1].Status, results[1].Detail)
		}
		if !strings.Contains(strings.ToLower(results[1].Detail), "ambiguous") {
			t.Errorf("quote detail = %q, want it to report ambiguity message", results[1].Detail)
		}
	})

	t.Run("unlisted meter missing on quote", func(t *testing.T) {
		t.Parallel()
		// Case lists only storage meter, missing compute meter; meter check is ok, quote fails NotFound.
		c := meterdrift.Case{
			Name: "acr-missing-storage-in-table",
			Resource: &finfocusv1.ResourceDescriptor{
				Provider:     "azure",
				ResourceType: "containerregistry/Registry",
				Region:       "eastus",
				Sku:          "Basic",
				Tags:         map[string]string{"size_gb": "20"},
			},
			Meters: []meterdrift.Meter{{
				Region:    "eastus",
				Service:   "Container Registry",
				Product:   "Container Registry",
				SkuName:   "Basic",
				MeterName: "Basic Registry Unit",
				Unit:      "1/Day",
			}},
		}
		srv := newFakeRetailServer(t, priceItemsFromMeters(c.Meters))
		cached := newTestCachedClient(t, srv.URL)
		results := meterdrift.Check(context.Background(), cached, []meterdrift.Case{c})
		if results[0].Status != meterdrift.StatusOK {
			t.Fatalf("listed meter status = %q, want ok", results[0].Status)
		}
		if results[1].Status != meterdrift.StatusMissing {
			t.Fatalf("quote status = %q, want missing (detail: %s)", results[1].Status, results[1].Detail)
		}
		if results[1].Detail == "" {
			t.Fatal("quote detail is empty, want error message")
		}
	})
}

func TestCheck_SequentialAndSharesCachedPages(t *testing.T) {
	t.Parallel()

	cases := []meterdrift.Case{
		{
			Name: "vpn-vpngw1",
			Resource: &finfocusv1.ResourceDescriptor{
				Provider:     "azure",
				ResourceType: "network/VirtualNetworkGateway",
				Region:       "eastus",
				Sku:          "VpnGw1",
			},
			Meters: []meterdrift.Meter{{
				Region:    "eastus",
				Service:   "VPN Gateway",
				Product:   "VPN Gateway",
				SkuName:   "VpnGw1",
				MeterName: "VpnGw1",
				Unit:      "1 Hour",
			}},
		},
		{
			Name: "vpn-vpngw2",
			Resource: &finfocusv1.ResourceDescriptor{
				Provider:     "azure",
				ResourceType: "network/VirtualNetworkGateway",
				Region:       "eastus",
				Sku:          "VpnGw2",
			},
			Meters: []meterdrift.Meter{{
				Region:    "eastus",
				Service:   "VPN Gateway",
				Product:   "VPN Gateway",
				SkuName:   "VpnGw2",
				MeterName: "VpnGw2",
				Unit:      "1 Hour",
			}},
		},
	}

	var items []azureclient.PriceItem
	for _, c := range cases {
		items = append(items, priceItemsFromMeters(c.Meters)...)
	}

	var inFlight atomic.Int32
	var maxInFlight atomic.Int32
	var totalRequests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		totalRequests.Add(1)
		cur := inFlight.Add(1)
		for {
			prev := maxInFlight.Load()
			if cur <= prev || maxInFlight.CompareAndSwap(prev, cur) {
				break
			}
		}
		defer inFlight.Add(-1)
		matched := filterPriceItems(r.URL.Query().Get("$filter"), items)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(azureclient.PriceResponse{Items: matched, Count: len(matched)})
	}))
	t.Cleanup(srv.Close)

	cached := newTestCachedClient(t, srv.URL)
	results := meterdrift.Check(context.Background(), cached, cases)
	for _, r := range results {
		if r.Status != meterdrift.StatusOK {
			t.Fatalf("result %+v status = %q, want ok", r, r.Status)
		}
	}
	if maxInFlight.Load() != 1 {
		t.Fatalf("maxInFlight = %d, want 1 (sequential)", maxInFlight.Load())
	}
	if totalRequests.Load() != 1 {
		t.Fatalf("totalRequests = %d, want 1 shared cached page", totalRequests.Load())
	}
	if cached.Stats().Hits.Load() < 3 {
		t.Fatalf("cache hits = %d, want >= 3", cached.Stats().Hits.Load())
	}
}

func TestReport_DeterministicOrderEscapingAndCounts(t *testing.T) {
	t.Parallel()

	r1 := meterdrift.Result{
		Case: "z-case",
		Meter: meterdrift.Meter{
			Region:    "eastus",
			Service:   "Service|A",
			Product:   "Prod|1",
			SkuName:   "SKU|1",
			MeterName: "Meter|1",
			Unit:      "1 Hour",
		},
		Status: meterdrift.StatusMissing,
		Detail: "not found | check\nline2",
	}
	r2 := meterdrift.Result{
		Case: "a-case",
		Meter: meterdrift.Meter{
			Region:    "Global",
			Service:   "Load Balancer",
			Product:   "Load Balancer",
			SkuName:   "Standard",
			MeterName: "Standard Included LB Rules and Outbound Rules",
			Unit:      "1 Hour",
		},
		Status: meterdrift.StatusMissing,
		Detail: "missing row",
	}
	r3 := meterdrift.Result{
		Case: "b-case",
		Meter: meterdrift.Meter{
			Region:    "eastus",
			Service:   "Azure Bastion",
			Product:   "Azure Bastion",
			SkuName:   "Basic",
			MeterName: "Basic Gateway",
			Unit:      "1 Hour",
		},
		Status: meterdrift.StatusDuplicate,
		Detail: "conflicting prices",
	}
	r4 := meterdrift.Result{
		Case:   "c-case",
		Status: meterdrift.StatusOK,
	}

	reportA := meterdrift.Report([]meterdrift.Result{r1, r2, r3, r4})
	reportB := meterdrift.Report([]meterdrift.Result{r4, r3, r2, r1})

	if reportA != reportB {
		t.Fatalf("Report() not deterministic across input orderings:\n---A---\n%s\n---B---\n%s", reportA, reportB)
	}

	// Must have headings for Missing, Duplicate, OK, and NOT Inconclusive (0 entries).
	for _, want := range []string{
		"## Missing",
		"## Duplicate",
		"## OK",
		`Service\|A`,
		`Prod\|1`,
		`SKU\|1`,
		`Meter\|1`,
		`not found \| check line2`,
	} {
		if !strings.Contains(reportA, want) {
			t.Errorf("report missing %q:\n%s", want, reportA)
		}
	}
	if strings.Contains(reportA, "## Inconclusive") {
		t.Errorf("report should omit heading for empty status Inconclusive:\n%s", reportA)
	}

	// a-case must sort before z-case in Missing section.
	idxA := strings.Index(reportA, "| a-case |")
	idxZ := strings.Index(reportA, "| z-case |")
	if idxA < 0 || idxZ < 0 || idxA >= idxZ {
		t.Errorf("expected a-case before z-case (idxA=%d, idxZ=%d):\n%s", idxA, idxZ, reportA)
	}
}

func TestExitCode_StatusCombinations(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		results []meterdrift.Result
		want    int
	}{
		{
			name:    "empty is ok",
			results: nil,
			want:    meterdrift.ExitOK,
		},
		{
			name:    "all ok",
			results: []meterdrift.Result{{Status: meterdrift.StatusOK}},
			want:    meterdrift.ExitOK,
		},
		{
			name:    "missing is drift",
			results: []meterdrift.Result{{Status: meterdrift.StatusOK}, {Status: meterdrift.StatusMissing}},
			want:    meterdrift.ExitDrift,
		},
		{
			name:    "duplicate is drift",
			results: []meterdrift.Result{{Status: meterdrift.StatusDuplicate}},
			want:    meterdrift.ExitDrift,
		},
		{
			name: "drift beats inconclusive",
			results: []meterdrift.Result{
				{Status: meterdrift.StatusInconclusive},
				{Status: meterdrift.StatusMissing},
			},
			want: meterdrift.ExitDrift,
		},
		{
			name:    "only inconclusive",
			results: []meterdrift.Result{{Status: meterdrift.StatusOK}, {Status: meterdrift.StatusInconclusive}},
			want:    meterdrift.ExitInconclusive,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := meterdrift.ExitCode(tt.results); got != tt.want {
				t.Fatalf("ExitCode() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestCheck_NilClientAndInvalidQuoteCase(t *testing.T) {
	t.Parallel()

	if meterdrift.ExitError != 3 {
		t.Fatalf("ExitError = %d, want 3", meterdrift.ExitError)
	}

	c := meterdrift.Case{
		Name: "nil-client",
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
	}
	results := meterdrift.Check(context.Background(), nil, []meterdrift.Case{c})
	if len(results) != 2 {
		t.Fatalf("len(results) = %d, want 2", len(results))
	}
	if results[0].Status != meterdrift.StatusInconclusive {
		t.Errorf("meter status with nil client = %q, want inconclusive", results[0].Status)
	}
	if results[1].Status != meterdrift.StatusMissing {
		t.Errorf("quote status with nil client (Unimplemented) = %q, want missing", results[1].Status)
	}

	badQuoteCase := meterdrift.Case{
		Name: "bad-quote-input",
		Resource: &finfocusv1.ResourceDescriptor{
			Provider:     "azure",
			ResourceType: "network/BastionHost",
			Region:       "eastus",
			Sku:          "NotARealSKU",
		},
		Meters: []meterdrift.Meter{{
			Region:    "eastus",
			Service:   "Azure Bastion",
			Product:   "Azure Bastion",
			SkuName:   "Basic",
			MeterName: "Basic Gateway",
			Unit:      "1 Hour",
		}},
	}
	srv := newFakeRetailServer(t, priceItemsFromMeters(badQuoteCase.Meters))
	cached := newTestCachedClient(t, srv.URL)
	badResults := meterdrift.Check(context.Background(), cached, []meterdrift.Case{badQuoteCase})
	if badResults[0].Status != meterdrift.StatusOK {
		t.Fatalf("meter status = %q, want ok", badResults[0].Status)
	}
	if badResults[1].Status != meterdrift.StatusMissing {
		t.Fatalf("quote status = %q, want missing (drift) on hand-written InvalidArgument", badResults[1].Status)
	}
}

func TestReport_InvalidUTF8_IsReplaced(t *testing.T) {
	t.Parallel()

	report := meterdrift.Report([]meterdrift.Result{{
		Case: "c", Status: meterdrift.StatusInconclusive, Detail: "bad gateway \xc3",
	}})
	if !utf8.ValidString(report) || !strings.Contains(report, "bad gateway") {
		t.Fatalf("report = %q, want valid UTF-8 that keeps the message", report)
	}
}
