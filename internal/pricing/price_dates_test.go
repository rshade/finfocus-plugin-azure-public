package pricing

import (
	"context"
	"testing"

	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/rshade/finfocus-plugin-azure-public/internal/azureclient"
)

func TestGetProjectedCost_ScheduledPriceChange_UsesRowInForce(t *testing.T) {
	t.Parallel()

	const (
		past   = "2020-01-01T00:00:00Z"
		future = "2999-01-01T00:00:00Z"
	)
	row := func(service, product, sku, meter, unit string, price float64) azureclient.PriceItem {
		return azureclient.PriceItem{
			ServiceName: service, ProductName: product, SkuName: sku, MeterName: meter, UnitOfMeasure: unit,
			RetailPrice: price, ArmRegionName: "eastus", CurrencyCode: "USD", Type: "Consumption",
		}
	}
	flexStorage := row(
		postgresServiceName, postgresStorageProduct, "Storage", "Storage Data Stored", "1 GB/Month", 0.1,
	)

	for _, tc := range []struct {
		name     string
		resource *finfocusv1.ResourceDescriptor
		meter    azureclient.PriceItem
		others   []azureclient.PriceItem
		want     float64
	}{
		{
			name:     "exact meter",
			resource: &finfocusv1.ResourceDescriptor{ResourceType: "network/NatGateway", Sku: "Standard"},
			meter:    row("NAT Gateway", "NAT Gateway", "Standard", "Standard Gateway", "1 Hour", 1),
			want:     730,
		},
		{
			name:     "aks control plane",
			resource: &finfocusv1.ResourceDescriptor{ResourceType: "containerservice/KubernetesCluster", Sku: "Standard"},
			meter: row(
				"Azure Kubernetes Service", "Azure Kubernetes Service", "Standard", "Standard Uptime SLA", "1 Hour", 1,
			),
			want: 730,
		},
		{
			name: "flexible server compute",
			resource: &finfocusv1.ResourceDescriptor{
				ResourceType: "database/PostgreSQLFlexibleServer",
				Sku:          "Standard_B1ms",
				Tags:         map[string]string{"size_gb": "10"},
			},
			meter:  row(postgresServiceName, postgresBurstableBSProduct, "B1MS", "B1MS", "1 Hour", 1),
			others: []azureclient.PriceItem{flexStorage},
			want:   731,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			tc.resource.Provider = providerAzure
			tc.resource.Region = "eastus"
			quote := func(rows ...azureclient.PriceItem) (float64, error) {
				resp, err := newFlexCalc(t, append(rows, tc.others...), nil).GetProjectedCost(
					context.Background(),
					&finfocusv1.GetProjectedCostRequest{Resource: tc.resource},
				)
				return resp.GetCostPerMonth(), err
			}

			current := tc.meter
			current.EffectiveEndDate = future
			ended := tc.meter
			ended.EffectiveEndDate = past
			ended.RetailPrice = 5
			next := tc.meter
			next.EffectiveStartDate = future
			next.RetailPrice = 9

			got, err := quote(ended, current, next)
			if err != nil || got != tc.want {
				t.Fatalf("GetProjectedCost() = %v, error = %v, want %v from the row in force", got, err, tc.want)
			}
			if _, err = quote(ended, next); err == nil || status.Code(err) == codes.Internal {
				t.Fatalf("GetProjectedCost() error = %v, want no price in force", err)
			}
		})
	}
}
