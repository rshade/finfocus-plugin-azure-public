package pricing

import (
	"context"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	plugintesting "github.com/rshade/finfocus-spec/sdk/go/testing"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/rshade/finfocus-plugin-azure-public/internal/azureclient"
)

func flexRow(
	service, product, sku, meter, armSKU, unit string,
	price float64,
) azureclient.PriceItem {
	return azureclient.PriceItem{
		CurrencyCode:  "USD",
		RetailPrice:   price,
		UnitPrice:     price,
		ArmRegionName: "eastus",
		ServiceName:   service,
		ProductName:   product,
		SkuName:       sku,
		MeterName:     meter,
		ArmSkuName:    armSKU,
		UnitOfMeasure: unit,
		Type:          "Consumption",
	}
}

// postgresFlexEastUSFixture copies representative eastus rows from the live
// Azure Database for PostgreSQL service page alongside every decoy category.
func postgresFlexEastUSFixture() []azureclient.PriceItem {
	const svc = "Azure Database for PostgreSQL"
	const hr = "1 Hour"
	const gb = "1 GB/Month"
	const gib = "1 GiB/Month"
	const mo = "1/Month"

	closed := flexRow(svc, "Azure Database for PostgreSQL Flexible Server General Purpose Ddsv5 Series Compute",
		"4 vCore", "vCore", "Standard_D4ds_v5", hr, 0.999)
	closed.EffectiveEndDate = "2024-01-01T00:00:00Z"

	reservation := flexRow(svc, "Azure Database for PostgreSQL Flexible Server General Purpose Ddsv5 Series Compute",
		"4 vCore", "vCore", "Standard_D4ds_v5", hr, 0.21)
	reservation.Type = "Reservation"

	return []azureclient.PriceItem{
		// Decoys: Cosmos DB for PostgreSQL, Single Server, HorizonDB, Extended Support, Backup, Tuning, Free.
		flexRow(svc, "Azure Cosmos DB for PostgreSQL Compute- Burstable", "1 vCore", "vCore", "1 vCore", hr, 0.0191),
		flexRow(
			svc,
			"Azure Cosmos DB for PostgreSQL Compute- Coordinator Node",
			"1 vCore",
			"vCore",
			"AzureDB_PostgreSQL_Hyperscale_Coordinator_Node_1vCore",
			hr,
			0.110232,
		),
		flexRow(
			svc,
			"Azure Cosmos DB for PostgreSQL General Purpose Storage",
			"General Purpose",
			"General Purpose Data Stored",
			"",
			gib,
			0.115,
		),
		flexRow(
			svc,
			"Azure Database for PostgreSQL Single Server General Purpose - Compute Gen5",
			"1 vCore",
			"vCore",
			"",
			hr,
			0.0876,
		),
		flexRow(
			svc,
			"Azure Database for PostgreSQL Single Server General Purpose - Storage",
			"General Purpose",
			"General Purpose Data Stored",
			"",
			gb,
			0.115,
		),
		flexRow(
			svc,
			"Azure Database for Postgres Extended Support",
			"Extended Support",
			"Extended Support vCore",
			"Extended Support",
			hr,
			0.07,
		),
		flexRow(
			svc,
			"Azure HorizonDB Compute",
			"1 vCore",
			"1 vCore",
			"AzureDB_PostgreSQL_OrionDB_Compute",
			hr,
			0.18266,
		),
		flexRow(
			svc,
			"Azure HorizonDB Storage",
			"HorizonDB storage",
			"HorizonDB Storage Data Stored",
			"Storage",
			gb,
			0.25,
		),
		flexRow(
			svc,
			"Azure Database for PostgreSQL Flexible Server Autonomous Database Tuning Service",
			"Auto Tune",
			"Auto Tune vCore",
			"Auto Tune",
			hr,
			0.012,
		),
		flexRow(
			svc,
			"Azure Database for PostgreSQL Flexible Server Backup Storage",
			"Backup Storage LRS",
			"Backup Storage LRS Data Stored",
			"Backup Storage",
			gb,
			0.095,
		),
		flexRow(
			svc,
			"Azure Database for PostgreSQL Flexible Server Compute",
			"Compute - Free",
			"Compute - Free vCore",
			"Compute - Free",
			hr,
			0.0,
		),
		// Decoy substring series name ("Ddsv5Series" must not match Ddsv5).
		flexRow(
			svc,
			"Azure Database for PostgreSQL Flexible Server General Purpose Ddsv5Series Compute",
			"4 vCore",
			"vCore",
			"Standard_D4ds_v5",
			hr,
			9.99,
		),
		closed,
		reservation,

		// Storage + storage decoys.
		flexRow(
			svc,
			"Azure Database for PostgreSQL Flex Server Storage",
			"Premium SSD v2 IOPS",
			"Premium SSD v2 IOPS Provisioned IOPS",
			"V2 IOPS",
			mo,
			0.02,
		),
		flexRow(
			svc,
			"Azure Database for PostgreSQL Flex Server Storage",
			"IOPS Scaling",
			"IOPS Scaling Provisioned IOPS",
			"IOPS Scaling",
			mo,
			0.05,
		),
		flexRow(
			svc,
			"Azure Database for PostgreSQL Flex Server Storage",
			"Premium SSDv2 Throughput",
			"Premium SSDv2 Throughput Prov Throughput (MBps)",
			"V2 throughput",
			mo,
			0.08,
		),
		flexRow(
			svc,
			"Azure Database for PostgreSQL Flex Server Storage",
			"Ultra Disk IOPS",
			"Ultra Disk IOPS Provisioned IOPS",
			"Ultra Disk IOPS",
			mo,
			0.09,
		),
		flexRow(
			svc,
			"Azure Database for PostgreSQL Flex Server Storage",
			"Storage",
			"Storage Data Stored",
			"Storage",
			gb,
			0.115,
		),
		flexRow(
			svc,
			"Azure Database for PostgreSQL Flex Server Storage",
			"Premium SSD v2 Storage",
			"Premium SSD v2 Storage Data Stored",
			"Premium Managed Disk",
			gib,
			0.115,
		),
		flexRow(
			svc,
			"Azure Database for PostgreSQL Flex Server Storage",
			"Ultra Disk Storage",
			"Ultra Disk Storage Data Stored",
			"Ultra Disk Storage",
			gb,
			0.135,
		),
		flexRow(
			svc,
			"Azure Database for PostgreSQL Flex Server Storage",
			"Ultra Disk Throughput",
			"Ultra Disk Throughput Prov Throughput (MBps)",
			"Ultra Disk Throughput",
			mo,
			0.6,
		),

		// Burstable BS Series (including Basic decoy).
		flexRow(
			svc,
			"Azure Database for PostgreSQL Flexible Server Burstable BS Series Compute",
			"Basic",
			"Basic",
			"Basic",
			hr,
			0.017,
		),
		flexRow(
			svc,
			"Azure Database for PostgreSQL Flexible Server Burstable BS Series Compute",
			"B1MS",
			"B1MS",
			"B1MS",
			hr,
			0.017,
		),
		flexRow(
			svc,
			"Azure Database for PostgreSQL Flexible Server Burstable BS Series Compute",
			"B2S",
			"B2S",
			"B2S",
			hr,
			0.068,
		),
		flexRow(
			svc,
			"Azure Database for PostgreSQL Flexible Server Burstable BS Series Compute",
			"B2ms",
			"B2ms vCore",
			"Standard_B2ms",
			hr,
			0.136,
		),
		flexRow(
			svc,
			"Azure Database for PostgreSQL Flexible Server Burstable BS Series Compute",
			"B4ms",
			"B4ms vCore",
			"Standard_B4ms",
			hr,
			0.272,
		),

		// Burstable v2 series.
		flexRow(
			svc,
			"Azure Database for PostgreSQL Flexible Server Burstable Bafsv2",
			"1 vCore",
			"1 vCore",
			"1 vCore",
			hr,
			0.018,
		),
		flexRow(
			svc,
			"Azure Database for PostgreSQL Flexible Server Burstable Balsv2",
			"1 vCore",
			"1 vCore",
			"1 vCore",
			hr,
			0.036,
		),
		flexRow(
			svc,
			"Azure Database for PostgreSQL Flexible Server Burstable Basv2",
			"1 vCore",
			"1 vCore",
			"1 vCore",
			hr,
			0.0725,
		),
		flexRow(
			svc,
			"Azure Database for PostgreSQL Flexible Server Burstable Batsv2",
			"1 vCore",
			"1 vCore",
			"1 vCore",
			hr,
			0.009,
		),

		// Confidential Compute (abbreviated and full names).
		flexRow(
			svc,
			"Azure Database for PostgreSQL Flex Serv Confid Comp DCedsv6 Ser Comp",
			"1 vCore",
			"1 vCore",
			"1 vCore",
			hr,
			0.13775,
		),
		flexRow(
			svc,
			"Azure Database for PostgreSQL Flex Serv Confid Comp ECedsv6 Ser Comp",
			"1 vCore",
			"1 vCore",
			"1 vCore",
			hr,
			0.17854,
		),
		flexRow(
			svc,
			"Azure Database for PostgreSQL Flexible Server Confidential Compute DCadsv6 Series Compute",
			"1 vCore",
			"1 vCore",
			"1 vCore",
			hr,
			0.112,
		),
		flexRow(
			svc,
			"Azure Database for PostgreSQL Flexible Server Confidential Compute ECadsv6 Series Compute",
			"1 vCore",
			"1 vCore",
			"AzureDB_PostgreSQL_Flexible_Server_Confidential_Compute_ECadsv6_Series_Compute",
			hr,
			0.149,
		),

		// General Purpose D-series: abbreviated, per-vCore, whole-size, neighbouring series.
		flexRow(
			svc,
			"Azure Database for PostgreSQL Flex Serv General Purpose Dsv5 Ser Comp",
			"1 vCore",
			"1 vCore",
			"1 vCore",
			hr,
			0.089,
		),
		flexRow(
			svc,
			"Azure Database for PostgreSQL Flex Server Gen Purpose Dpsv7 Series Compute",
			"vCore",
			"vCore",
			"Azure_Database_for_PostgreSQL_Flex_Server_Gen_Purpose_Dpsv7_Series_Compute_vCore",
			hr,
			0.183,
		),
		flexRow(
			svc,
			"Azure Database for PostgreSQL Flex Server Gen Purpose Dpsv7 Series Compute",
			"1 vCore",
			"1 vCore",
			"1 vCore",
			hr,
			0.183,
		),
		flexRow(
			svc,
			"Azure Database for PostgreSQL Flexible Server General Purpose Dadsv5 Series Compute",
			"1 vCore",
			"vCore",
			"1 vCore",
			hr,
			0.089,
		),
		flexRow(
			svc,
			"Azure Database for PostgreSQL Flexible Server General Purpose Dadsv5 Series Compute",
			"4 vCore",
			"vCore",
			"Standard_D4ads_v5",
			hr,
			0.356,
		),
		flexRow(
			svc,
			"Azure Database for PostgreSQL Flexible Server General Purpose Ddsv4 Series Compute",
			"vCore",
			"vCore",
			"AzureDB_PostgreSQL_Flexible_Server_General_Purpose_Ddsv4Series_Compute",
			hr,
			0.089,
		),
		flexRow(
			svc,
			"Azure Database for PostgreSQL Flexible Server General Purpose Ddsv4 Series Compute",
			"1 vCore",
			"vCore",
			"AzureDB_PostgreSQL_Flexible_Server_General_Purpose_Ddsv4Series_Compute",
			hr,
			0.089,
		),
		flexRow(
			svc,
			"Azure Database for PostgreSQL Flexible Server General Purpose Ddsv5 Series Compute",
			"vCore",
			"vCore",
			"AzureDB_PostgreSQL_Flexible_Server_General_Purpose_Ddsv5Series_Compute_vCore",
			hr,
			0.089,
		),
		flexRow(
			svc,
			"Azure Database for PostgreSQL Flexible Server General Purpose Ddsv5 Series Compute",
			"1 vCore",
			"vCore",
			"1 vCore",
			hr,
			0.089,
		),
		flexRow(
			svc,
			"Azure Database for PostgreSQL Flexible Server General Purpose Ddsv5 Series Compute",
			"2 vCore",
			"vCore",
			"Standard_D2ds_v5",
			hr,
			0.178,
		),
		flexRow(
			svc,
			"Azure Database for PostgreSQL Flexible Server General Purpose Ddsv5 Series Compute",
			"4 vCore",
			"vCore",
			"Standard_D4ds_v5",
			hr,
			0.356,
		),
		flexRow(
			svc,
			"Azure Database for PostgreSQL Flexible Server General Purpose Ddsv6 Series Compute",
			"1 vCore",
			"1 vCore",
			"AzureDB_PostgreSQL_Flexible_Server_General_Purpose_Ddsv6_Series_Compute",
			hr,
			0.112,
		),
		flexRow(
			svc,
			"Azure Database for PostgreSQL Flexible Server General Purpose Ddsv6 Series Compute",
			"vCore",
			"vCore",
			"AzureDB_PostgreSQL_Flexible_Server_General_Purpose_Ddsv6_Series_Compute",
			hr,
			0.112,
		),

		// Memory Optimized E-series: whole-size without Standard_ armSkuName, per-vCore.
		flexRow(
			svc,
			"Azure Database for PostgreSQL Flexible Server Memory Optimized Eadsv5 Series Compute",
			"1 vCore",
			"vCore",
			"Azure_Database_for_PostgreSQL_Flexible_Server_Memory_Purpose_Eadsv5_Series_Compute_1_vCore",
			hr,
			0.125,
		),
		flexRow(
			svc,
			"Azure Database for PostgreSQL Flexible Server Memory Optimized Eadsv5 Series Compute",
			"16 vCore",
			"vCore",
			"Azure_Database_for_PostgreSQL_Flexible_Server_Memory_Purpose_Eadsv5_Series_Compute_16_vCore",
			hr,
			2.0,
		),
		flexRow(
			svc,
			"Azure Database for PostgreSQL Flexible Server Memory Optimized Edsv5 Series Compute",
			"4 vCore",
			"vCore",
			"Standard_E4ds_v5",
			hr,
			0.5,
		),
		flexRow(
			svc,
			"Azure Database for PostgreSQL Flexible Server Memory Optimized Esv3 Series Compute",
			"4 vCore",
			"vCore",
			"AzureDB_PostgreSQL_Flexible_Server_Memory_Optimized_Esv3Series_Compute",
			hr,
			0.4724,
		),
		flexRow(
			svc,
			"Azure Database for PostgreSQL Flexible Server Memory Optimized Esv6 Series Compute",
			"vCore",
			"vCore",
			"Azure_Database_for_PostgreSQL_Flexible_Server_Memory_Optimized_Esv6_Series_Compute_vCore",
			hr,
			0.125,
		),
		flexRow(
			svc,
			"Azure Database for PostgreSQL Flexible Server Memory Optimized Esv6 Series Compute",
			"1 vCore",
			"1 vCore",
			"Azure_Database_for_PostgreSQL_Flexible_Server_Memory_Optimized_Esv6_Series_Compute_1_vCore",
			hr,
			0.125,
		),

		// Memory Optimized M-series whole-size rows.
		flexRow(
			svc,
			"Azure Database for PostgreSQL Flexible Server Mdsv2 Series Compute",
			"M32dms_v2",
			"vCore",
			"Standard_M32dms_v2",
			hr,
			12.194,
		),
		flexRow(
			svc,
			"Azure Database for PostgreSQL Flexible Server Mdsv2 Series Compute",
			"M64ds_v2",
			"vCore",
			"Standard_M64ds_v2",
			hr,
			13.232,
		),
		flexRow(
			svc,
			"Azure Database for PostgreSQL Flexible Server Mdsv2 Series Compute",
			"M64dms_v2",
			"vCore",
			"Standard_M64dms_v2",
			hr,
			20.516,
		),
		flexRow(
			svc,
			"Azure Database for PostgreSQL Flexible Server Mdsv2 Series Compute",
			"M192ids_v2",
			"vCore",
			"Standard_M192ids_v2",
			hr,
			31.81,
		),
		flexRow(
			svc,
			"Azure Database for PostgreSQL Flexible Server Mdsv2 Series Compute",
			"M192idms_v2",
			"vCore",
			"Standard_M192idms_v2",
			hr,
			63.619,
		),
	}
}

// mysqlFlexEastUSFixture copies representative eastus rows from the live
// Azure Database for MySQL service page alongside every decoy category.
func mysqlFlexEastUSFixture() []azureclient.PriceItem {
	const svc = "Azure Database for MySQL"
	const hr = "1 Hour"
	const gb = "1 GB/Month"
	const gib = "1 GiB/Month"
	const mo = "1/Month"
	const iops = "1 IOPS/Month"

	closed := flexRow(svc, "Azure Database for MySQL Flexible Server General Purpose Ddsv5 Series Compute",
		"1 vCore", "vCore", "AzureDB_MySQL_Flexible_Server_General_Purpose_Compute_Ddsv5_Series", hr, 0.5)
	closed.EffectiveEndDate = "2024-01-01T00:00:00Z"

	reservation := flexRow(svc, "Azure Database for MySQL Flexible Server General Purpose Ddsv5 Series Compute",
		"1 vCore", "vCore", "AzureDB_MySQL_Flexible_Server_General_Purpose_Compute_Ddsv5_Series", hr, 0.04)
	reservation.Type = "Reservation"

	return []azureclient.PriceItem{
		// Decoys: Extended Support, Backup Storage, Single Server, Large-Scale Storage, Standard Compute/Storage.
		flexRow(
			svc,
			"Azure Database for MySQL Extended Support",
			"Extd Spprt Free Tier",
			"Extd Spprt Free Tier vCore",
			"Extd Spprt Free Tier",
			hr,
			0.0,
		),
		flexRow(
			svc,
			"Azure Database for MySQL Extended Support",
			"Extended Support",
			"Extended Support vCore",
			"Extended Support",
			hr,
			0.07,
		),
		flexRow(
			svc,
			"Azure Database for MySQL Flexible Server Backup Storage",
			"Backup Storage ZRS",
			"Backup Storage ZRS Data Stored",
			"Backup Storage",
			gb,
			0.095,
		),
		flexRow(
			svc,
			"Azure Database for MySQL Flexible Server Backup Storage",
			"Backup Storage LRS",
			"Backup Storage LRS Data Stored",
			"Backup Storage",
			gb,
			0.095,
		),
		flexRow(
			svc,
			"Azure Database for MySQL General Purpose - Large-Scale Storage",
			"General Purpose",
			"General Purpose Data Stored",
			"",
			gb,
			0.0575,
		),
		flexRow(
			svc,
			"Azure Database for MySQL Single Server General Purpose - Compute Gen5",
			"1 vCore",
			"vCore",
			"",
			hr,
			0.0876,
		),
		flexRow(
			svc,
			"Azure Database for MySQL Single Server General Purpose - Storage",
			"General Purpose",
			"General Purpose Data Stored",
			"",
			gb,
			0.115,
		),
		flexRow(svc, "Azure Database for MySQL Standard Compute", "Standard", "Standard Unit", "", hr, 0.000974),
		flexRow(svc, "Azure Database for MySQL Standard Storage", "Standard", "Standard Data Stored", "", gb, 0.07424),
		closed,
		reservation,

		// Storage + storage decoys (ZRS, IOPS, SSD v2, Paid IO, Accelerated Logs, PMD).
		flexRow(
			svc,
			"Azure Database for MySQL Flexible Server Storage",
			"SSD v2 IOPS",
			"SSD v2 IOPS Provisioned IOPS",
			"SSD v2 IOPS",
			mo,
			0.02,
		),
		flexRow(
			svc,
			"Azure Database for MySQL Flexible Server Storage",
			"Additional IOPS ZRS",
			"ZRS Additional IOPS",
			"Additional IOPS",
			iops,
			0.05,
		),
		flexRow(
			svc,
			"Azure Database for MySQL Flexible Server Storage",
			"Additional IOPS",
			"Additional IOPS",
			"Additional IOPS",
			iops,
			0.05,
		),
		flexRow(
			svc,
			"Azure Database for MySQL Flexible Server Storage",
			"Storage GP Accelerated Logs",
			"Storage GP Accelerated Logs",
			"Storage",
			hr,
			0.05139,
		),
		flexRow(
			svc,
			"Azure Database for MySQL Flexible Server Storage",
			"SSD v2 Throughput",
			"SSD v2 Throughput Prov Throughput (MBps)",
			"SSD v2 Throughput",
			mo,
			0.08,
		),
		flexRow(
			svc,
			"Azure Database for MySQL Flexible Server Storage",
			"Storage",
			"Storage Data Stored",
			"Storage",
			gb,
			0.115,
		),
		flexRow(
			svc,
			"Azure Database for MySQL Flexible Server Storage",
			"SSD v2",
			"SSD v2 Data Stored",
			"SSD v2",
			gib,
			0.115,
		),
		flexRow(
			svc,
			"Azure Database for MySQL Flexible Server Storage",
			"Paid IO LRS",
			"Paid IO LRS IO Rate Operations",
			"Paid IO",
			"1M",
			0.2,
		),
		flexRow(
			svc,
			"Azure Database for MySQL Flexible Server Storage",
			"Storage ZRS",
			"Storage ZRS Data Stored",
			"Storage",
			gb,
			0.23,
		),
		flexRow(
			svc,
			"Azure Database for MySQL Flexible Server Storage",
			"Paid IO ZRS",
			"Paid IO ZRS IO Rate Operations",
			"Paid IO ZRS",
			"1M",
			0.25,
		),
		flexRow(
			svc,
			"Azure Database for MySQL Flexible Server Storage",
			"PMD LRS",
			"PMD LRS Data Stored",
			"PMD",
			gb,
			60.0,
		),

		// Burstable BS Series (including Basic decoy and Standard_B2ms2 quirk).
		flexRow(
			svc,
			"Azure Database for MySQL Flexible Server Burstable BS Series Compute",
			"Basic",
			"Basic",
			"Basic",
			hr,
			0.0085,
		),
		flexRow(
			svc,
			"Azure Database for MySQL Flexible Server Burstable BS Series Compute",
			"B1MS",
			"B1MS",
			"B1MS",
			hr,
			0.017,
		),
		flexRow(
			svc,
			"Azure Database for MySQL Flexible Server Burstable BS Series Compute",
			"B2S",
			"B2S",
			"B2S",
			hr,
			0.068,
		),
		flexRow(
			svc,
			"Azure Database for MySQL Flexible Server Burstable BS Series Compute",
			"Standard_B2ms2",
			"B2MS",
			"B2MS",
			hr,
			0.136,
		),
		flexRow(
			svc,
			"Azure Database for MySQL Flexible Server Burstable BS Series Compute",
			"Standard_B4ms",
			"B4MS",
			"B4MS",
			hr,
			0.272,
		),

		// Confidential Compute.
		flexRow(
			svc,
			"Azure Database for MySQL Flexible Server Confidential Compute ECadsv6 Series",
			"vCore",
			"vCore",
			"AzureDB_MySQL_Flexible_Server_Confidential_Compute_ECadsv6_Series",
			hr,
			0.1181,
		),
		flexRow(
			svc,
			"Azure Database for MySQL Flexible Server Confidential Compute ECadsv6 Series",
			"1 vCore",
			"1 vCore",
			"AzureDB_MySQL_Flexible_Server_Confidential_Compute_ECadsv6_Series",
			hr,
			0.1181,
		),

		// General Purpose D-series including Ddsv4 exception and Dv3.
		flexRow(
			svc,
			"Azure Database for MySQL Flexible Server General Purpose Dadsv5 Series Compute",
			"1 vCore",
			"1 vCore",
			"AzureDB_MySQL_Flexible_Server_General_Purpose_Compute_Dadsv5_Series",
			hr,
			0.0855,
		),
		flexRow(
			svc,
			"Azure Database for MySQL Flexible Server General Purpose Dadsv5 Series Compute",
			"vCore",
			"vCore",
			"AzureDB_MySQL_Flexible_Server_General_Purpose_Compute_Dadsv5_Series",
			hr,
			0.0855,
		),
		flexRow(
			svc,
			"Azure Database for MySQL Flexible Server General Purpose Ddsv5 Series Compute",
			"1 vCore",
			"1 vCore",
			"AzureDB_MySQL_Flexible_Server_General_Purpose_Compute_Ddsv5_Series",
			hr,
			0.0855,
		),
		flexRow(
			svc,
			"Azure Database for MySQL Flexible Server General Purpose Ddsv5 Series Compute",
			"vCore",
			"vCore",
			"AzureDB_MySQL_Flexible_Server_General_Purpose_Compute_Ddsv5_Series",
			hr,
			0.0855,
		),
		flexRow(
			svc,
			"Azure Database for MySQL Flexible Server General Purpose Ddsv6 Series Compute",
			"1 vCore",
			"1 vCore",
			"AzureDB_MySQL_Flexible_Server_Memory_Optimized_Ddsv6_Series",
			hr,
			0.112,
		),
		flexRow(
			svc,
			"Azure Database for MySQL Flexible Server General Purpose Dv3 Series Compute",
			"1 vCore",
			"vCore",
			"1 vCore",
			hr,
			0.0855,
		),
		flexRow(
			svc,
			"Azure Database for MySQL Flexible Server General Purpose Series Compute",
			"1 vCore",
			"vCore",
			"1 vCore",
			hr,
			0.0855,
		),
		flexRow(
			svc,
			"Azure Database for MySQL Flexible Server General Purpose Series Compute",
			"vCore",
			"vCore",
			"AzureDB_MySQL_Flexible_Server_General_Purpose_Ddsv4_Compute",
			hr,
			0.0855,
		),

		// Memory Optimized E-series including Edsv5 whole-size via meter, Edsv4 exception, and Ev3.
		flexRow(
			svc,
			"Azure Database for MySQL Flexible Server Business Critical Ev3 Series Compute",
			"1 vCore",
			"vCore",
			"1 vCore",
			hr,
			0.1181,
		),
		flexRow(
			svc,
			"Azure Database for MySQL Flexible Server Memory Optimized Eadsv5 Series Compute",
			"vCore",
			"vCore",
			"AzureDB_MySQL_Flexible_Server_Memory_Optimized_Eadsv5_Series",
			hr,
			0.1181,
		),
		flexRow(
			svc,
			"Azure Database for MySQL Flexible Server Memory Optimized Eadsv5 Series Compute",
			"1 vCore",
			"1 vCore",
			"AzureDB_MySQL_Flexible_Server_Memory_Optimized_Eadsv5_Series",
			hr,
			0.1181,
		),
		flexRow(
			svc,
			"Azure Database for MySQL Flexible Server Memory Optimized Edsv5 Series Compute",
			"Standard_E2d_v5",
			"2 vCore",
			"AzureDB_MySQL_Flexible_Server_Memory_Optimized_Edsv5Series_Compute_2vCore",
			hr,
			0.236,
		),
		flexRow(
			svc,
			"Azure Database for MySQL Flexible Server Memory Optimized Edsv5 Series Compute",
			"Standard_E4d_v5",
			"4 vCore",
			"AzureDB_MySQL_Flexible_Server_Memory_Optimized_Edsv5Series_Compute_4vCore",
			hr,
			0.472,
		),
		flexRow(
			svc,
			"Azure Database for MySQL Flexible Server Memory Optimized Edsv5 Series Compute",
			"Standard_E104id_v5",
			"104 vCore",
			"AzureDB_MySQL_Flexible_Server_Memory_Optimized_Edsv5Series_Compute_104vCore",
			hr,
			12.282,
		),
		flexRow(
			svc,
			"Azure Database for MySQL Flexible Server Memory Optimized Series Compute",
			"1 vCore",
			"vCore",
			"AzureDB_MySQL_Flexible_Server_Memory_Optimized_Edsv4Series_Compute",
			hr,
			0.1181,
		),
		flexRow(
			svc,
			"Azure Database for MySQL Flexible Server Memory Optimized Series Compute",
			"vCore",
			"vCore",
			"Azure_Database_for_MySQL_Flexible_Server Memory_Optimized_Series_Compute_vCore",
			hr,
			0.1181,
		),
		flexRow(
			svc,
			"Azure Database for MySQL Flexible Server Memory Optimized Series Compute",
			"Standard_Eas",
			"vCore",
			"AzureDB_MySQL_Flexible_Server_Memory_Optimized_Edsv4Series_Compute",
			hr,
			0.1181,
		),
	}
}

func newFlexCalc(t *testing.T, items []azureclient.PriceItem, calls *atomic.Int32) *Calculator {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls != nil {
			calls.Add(1)
		}
		filter := r.URL.Query().Get("$filter")
		matched := retailFakeItems(filter, items)
		writePricePage(t, w, azureclient.PriceResponse{Items: matched, Count: len(matched)})
	}))
	t.Cleanup(server.Close)
	cached := newCalculatorTestCachedClient(t, server.URL)
	t.Cleanup(func() { cached.Close() })
	return NewCalculator(zerolog.Nop(), cached)
}

func TestGetProjectedCost_PostgreSQLFlex_SelectsEveryRowShapeAndRejectsDecoys(t *testing.T) {
	t.Parallel()

	rows := postgresFlexEastUSFixture()
	const storageGB = 128.0
	const storagePrice = 0.115

	tests := []struct {
		name           string
		sku            string
		tags           map[string]string
		wantHourly     float64
		wantDetailSubs []string
	}{
		{
			name:       "whole-size Ddsv5 4 vCore",
			sku:        "GP_Standard_D4ds_v5",
			wantHourly: 0.356,
			wantDetailSubs: []string{
				"whole-size",
				"extra IOPS",
				"throughput",
				"performance tiers",
				"backup storage",
				"read replicas",
				"extended support",
			},
		},
		{
			name:           "whole-size Eadsv5 16 vCore without Standard armSkuName",
			sku:            "MO_Standard_E16ads_v5",
			wantHourly:     2.0,
			wantDetailSubs: []string{"whole-size"},
		},
		{
			name:           "whole-size Esv3 4 vCore",
			sku:            "Standard_E4s_v3",
			tags:           map[string]string{"sku.tier": "MemoryOptimized"},
			wantHourly:     0.4724,
			wantDetailSubs: []string{"whole-size"},
		},
		{
			name:           "per-vCore Ddsv6 4 vCore",
			sku:            "Standard_D4ds_v6",
			wantHourly:     0.112 * 4,
			wantDetailSubs: []string{"per-vCore"},
		},
		{
			name:           "per-vCore Ddsv4 8 vCore",
			sku:            "GP_Standard_D8ds_v4",
			wantHourly:     0.089 * 8,
			wantDetailSubs: []string{"per-vCore"},
		},
		{
			name:           "per-vCore abbreviated product Dsv5 4 vCore",
			sku:            "Standard_D4s_v5",
			wantHourly:     0.089 * 4,
			wantDetailSubs: []string{"per-vCore"},
		},
		{
			name:           "per-vCore Flex Server Gen Purpose Dpsv7 4 vCore",
			sku:            "Standard_D4ps_v7",
			wantHourly:     0.183 * 4,
			wantDetailSubs: []string{"per-vCore"},
		},
		{
			name:           "per-vCore Esv6 4 vCore",
			sku:            "MO_Standard_E4s_v6",
			wantHourly:     0.125 * 4,
			wantDetailSubs: []string{"per-vCore"},
		},
		{
			name:           "Burstable BS B1ms",
			sku:            "B_Standard_B1ms",
			wantHourly:     0.017,
			wantDetailSubs: []string{"Burstable"},
		},
		{
			name:           "Burstable BS B2s",
			sku:            "Standard_B2s",
			tags:           map[string]string{"sku.tier": "Burstable"},
			wantHourly:     0.068,
			wantDetailSubs: []string{"Burstable"},
		},
		{
			name:           "Burstable BS B2ms",
			sku:            "B_Standard_B2ms",
			wantHourly:     0.136,
			wantDetailSubs: []string{"Burstable"},
		},
		{
			name:           "Burstable v2 Basv2 2 vCore",
			sku:            "B_Standard_B2as_v2",
			wantHourly:     0.0725 * 2,
			wantDetailSubs: []string{"per-vCore"},
		},
		{
			name:           "Burstable v2 Balsv2 4 vCore",
			sku:            "Standard_B4als_v2",
			tags:           map[string]string{"sku.tier": "Burstable"},
			wantHourly:     0.036 * 4,
			wantDetailSubs: []string{"per-vCore"},
		},
		{
			name:           "Burstable v2 Batsv2 2 vCore",
			sku:            "Standard_B2ats_v2",
			wantHourly:     0.009 * 2,
			wantDetailSubs: []string{"per-vCore"},
		},
		{
			name:           "Burstable v2 Bafsv2 2 vCore",
			sku:            "Standard_B2afs_v2",
			wantHourly:     0.018 * 2,
			wantDetailSubs: []string{"per-vCore"},
		},
		{
			name:           "M-series M32dms_v2 whole-size",
			sku:            "MO_Standard_M32dms_v2",
			wantHourly:     12.194,
			wantDetailSubs: []string{"whole-size"},
		},
		{
			name:           "M-series M64ds_v2 distinguished from M64dms_v2",
			sku:            "Standard_M64ds_v2",
			tags:           map[string]string{"sku.tier": "MemoryOptimized"},
			wantHourly:     13.232,
			wantDetailSubs: []string{"whole-size"},
		},
		{
			name:           "M-series M64dms_v2 distinguished from M64ds_v2",
			sku:            "Standard_M64dms_v2",
			wantHourly:     20.516,
			wantDetailSubs: []string{"whole-size"},
		},
		{
			name:           "M-series M192ids_v2 isolated",
			sku:            "Standard_M192ids_v2",
			wantHourly:     31.81,
			wantDetailSubs: []string{"whole-size"},
		},
		{
			name:           "M-series M192idms_v2 isolated high-mem",
			sku:            "Standard_M192idms_v2",
			wantHourly:     63.619,
			wantDetailSubs: []string{"whole-size"},
		},
		{
			name:           "Confidential DCadsv6 D-family",
			sku:            "GP_Standard_DC4ads_v6",
			wantHourly:     0.112 * 4,
			wantDetailSubs: []string{"per-vCore"},
		},
		{
			name:           "Confidential abbreviated DCedsv6 D-family",
			sku:            "Standard_DC2eds_v6",
			tags:           map[string]string{"sku.tier": "GeneralPurpose"},
			wantHourly:     0.13775 * 2,
			wantDetailSubs: []string{"per-vCore"},
		},
		{
			name:           "Confidential ECadsv6 E-family",
			sku:            "MO_Standard_EC4ads_v6",
			wantHourly:     0.149 * 4,
			wantDetailSubs: []string{"per-vCore"},
		},
		{
			name:           "Confidential abbreviated ECedsv6 E-family",
			sku:            "Standard_EC2eds_v6",
			tags:           map[string]string{"sku.tier": "MemoryOptimized"},
			wantHourly:     0.17854 * 2,
			wantDetailSubs: []string{"per-vCore"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var calls atomic.Int32
			calc := newFlexCalc(t, rows, &calls)
			tags := map[string]string{"size_gb": "128"}
			for k, v := range tc.tags {
				tags[k] = v
			}
			resp, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
				Resource: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "database/PostgreSQLFlexibleServer",
					Region:       "eastus",
					Sku:          tc.sku,
					Tags:         tags,
				},
			})
			if err != nil {
				t.Fatalf("GetProjectedCost() error = %v", err)
			}
			if calls.Load() != 1 {
				t.Fatalf("HTTP calls = %d, want 1", calls.Load())
			}
			wantCompute := tc.wantHourly * pluginsdk.HoursPerMonth
			wantStorage := storagePrice * storageGB
			wantMonthly := wantCompute + wantStorage
			if math.Abs(resp.GetCostPerMonth()-wantMonthly) > 1e-9 {
				t.Fatalf("cost_per_month = %v, want %v", resp.GetCostPerMonth(), wantMonthly)
			}
			if math.Abs(resp.GetUnitPrice()-tc.wantHourly) > 1e-9 {
				t.Fatalf("unit_price = %v, want %v", resp.GetUnitPrice(), tc.wantHourly)
			}
			bd := resp.GetCostBreakdown()
			if len(bd) != 2 ||
				math.Abs(bd["compute"]-wantCompute) > 1e-9 ||
				math.Abs(bd["storage"]-wantStorage) > 1e-9 {
				t.Fatalf("breakdown = %v, want compute=%v storage=%v", bd, wantCompute, wantStorage)
			}
			detailLower := strings.ToLower(resp.GetBillingDetail())
			for _, sub := range tc.wantDetailSubs {
				if !strings.Contains(detailLower, strings.ToLower(sub)) {
					t.Fatalf("billing_detail %q missing %q", resp.GetBillingDetail(), sub)
				}
			}
		})
	}
}

func TestGetProjectedCost_MySQLFlex_SelectsEveryRowShapeAndRejectsDecoys(t *testing.T) {
	t.Parallel()

	rows := mysqlFlexEastUSFixture()
	const storageGB = 100.0
	const storagePrice = 0.115

	tests := []struct {
		name           string
		sku            string
		tags           map[string]string
		wantHourly     float64
		wantDetailSubs []string
	}{
		{
			name:       "per-vCore Ddsv5 4 vCore",
			sku:        "GP_Standard_D4ds_v5",
			wantHourly: 0.0855 * 4,
			wantDetailSubs: []string{
				"per-vCore",
				"extra IOPS",
				"throughput",
				"performance tiers",
				"backup storage",
				"read replicas",
				"extended support",
			},
		},
		{
			name:           "per-vCore Dadsv5 8 vCore",
			sku:            "Standard_D8ads_v5",
			wantHourly:     0.0855 * 8,
			wantDetailSubs: []string{"per-vCore"},
		},
		{
			name:           "Ddsv4 product exception",
			sku:            "GP_Standard_D4ds_v4",
			wantHourly:     0.0855 * 4,
			wantDetailSubs: []string{"per-vCore"},
		},
		{
			name:           "Edsv4 product exception ignores Standard_Eas",
			sku:            "MO_Standard_E4ds_v4",
			wantHourly:     0.1181 * 4,
			wantDetailSubs: []string{"per-vCore"},
		},
		{
			name:           "Edsv5 whole-size via meter 4 vCore",
			sku:            "MO_Standard_E4ds_v5",
			wantHourly:     0.472,
			wantDetailSubs: []string{"whole-size"},
		},
		{
			name:           "Edsv5 isolated whole-size via meter 104 vCore",
			sku:            "Standard_E104ids_v5",
			tags:           map[string]string{"sku.tier": "MemoryOptimized"},
			wantHourly:     12.282,
			wantDetailSubs: []string{"whole-size"},
		},
		{
			name:           "Eadsv5 per-vCore 4 vCore",
			sku:            "Standard_E4ads_v5",
			wantHourly:     0.1181 * 4,
			wantDetailSubs: []string{"per-vCore"},
		},
		{
			name:           "Burstable BS B1ms",
			sku:            "B_Standard_B1ms",
			wantHourly:     0.017,
			wantDetailSubs: []string{"Burstable"},
		},
		{
			name:           "Burstable BS B2s",
			sku:            "Standard_B2s",
			wantHourly:     0.068,
			wantDetailSubs: []string{"Burstable"},
		},
		{
			name:           "Burstable BS B2ms matches Standard_B2ms2 via meter B2MS",
			sku:            "B_Standard_B2ms",
			wantHourly:     0.136,
			wantDetailSubs: []string{"Burstable"},
		},
		{
			name:           "Burstable BS B4ms",
			sku:            "B_Standard_B4ms",
			wantHourly:     0.272,
			wantDetailSubs: []string{"Burstable"},
		},
		{
			name:           "Confidential ECadsv6",
			sku:            "MO_Standard_EC4ads_v6",
			wantHourly:     0.1181 * 4,
			wantDetailSubs: []string{"per-vCore"},
		},
		{
			name:           "Dv3 without feature letters",
			sku:            "GP_Standard_D4_v3",
			wantHourly:     0.0855 * 4,
			wantDetailSubs: []string{"per-vCore"},
		},
		{
			name:           "Ev3 without feature letters",
			sku:            "MO_Standard_E4_v3",
			wantHourly:     0.1181 * 4,
			wantDetailSubs: []string{"per-vCore"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var calls atomic.Int32
			calc := newFlexCalc(t, rows, &calls)
			tags := map[string]string{"storage.sizeGb": "100"}
			for k, v := range tc.tags {
				tags[k] = v
			}
			resp, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
				Resource: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "database/MySQLFlexibleServer",
					Region:       "eastus",
					Sku:          tc.sku,
					Tags:         tags,
				},
			})
			if err != nil {
				t.Fatalf("GetProjectedCost() error = %v", err)
			}
			if calls.Load() != 1 {
				t.Fatalf("HTTP calls = %d, want 1", calls.Load())
			}
			wantCompute := tc.wantHourly * pluginsdk.HoursPerMonth
			wantStorage := storagePrice * storageGB
			wantMonthly := wantCompute + wantStorage
			if math.Abs(resp.GetCostPerMonth()-wantMonthly) > 1e-9 {
				t.Fatalf("cost_per_month = %v, want %v", resp.GetCostPerMonth(), wantMonthly)
			}
			bd := resp.GetCostBreakdown()
			if len(bd) != 2 ||
				math.Abs(bd["compute"]-wantCompute) > 1e-9 ||
				math.Abs(bd["storage"]-wantStorage) > 1e-9 {
				t.Fatalf("breakdown = %v, want compute=%v storage=%v", bd, wantCompute, wantStorage)
			}
			detailLower := strings.ToLower(resp.GetBillingDetail())
			for _, sub := range tc.wantDetailSubs {
				if !strings.Contains(detailLower, strings.ToLower(sub)) {
					t.Fatalf("billing_detail %q missing %q", resp.GetBillingDetail(), sub)
				}
			}
		})
	}
}

func TestFlexServer_WholeSizeRow_NeverMultipliedByVCores(t *testing.T) {
	t.Parallel()

	pgRows := postgresFlexEastUSFixture()
	myRows := mysqlFlexEastUSFixture()

	tests := []struct {
		name         string
		rows         []azureclient.PriceItem
		resourceType string
		sku          string
		rowPrice     float64
		vcores       int
	}{
		{"postgres Ddsv5 4 vCore", pgRows, "database/PostgreSQLFlexibleServer", "GP_Standard_D4ds_v5", 0.356, 4},
		{
			"postgres M32dms_v2 32 vCore",
			pgRows,
			"database/PostgreSQLFlexibleServer",
			"MO_Standard_M32dms_v2",
			12.194,
			32,
		},
		{"postgres Burstable B4ms", pgRows, "database/PostgreSQLFlexibleServer", "B_Standard_B4ms", 0.272, 4},
		{"mysql Edsv5 4 vCore", myRows, "database/MySQLFlexibleServer", "MO_Standard_E4ds_v5", 0.472, 4},
		{"mysql Burstable B4ms", myRows, "database/MySQLFlexibleServer", "B_Standard_B4ms", 0.272, 4},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			calc := newFlexCalc(t, tc.rows, nil)
			resp, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
				Resource: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: tc.resourceType,
					Region:       "eastus",
					Sku:          tc.sku,
					Tags:         map[string]string{"size_gb": "64"},
				},
			})
			if err != nil {
				t.Fatalf("GetProjectedCost() error = %v", err)
			}
			gotCompute := resp.GetCostBreakdown()["compute"]
			wantCompute := tc.rowPrice * pluginsdk.HoursPerMonth
			multiplied := wantCompute * float64(tc.vcores)
			if math.Abs(gotCompute-wantCompute) > 1e-9 {
				t.Fatalf("compute = %v, want %v (must not be multiplied to %v)", gotCompute, wantCompute, multiplied)
			}
		})
	}
}

func TestFlexServer_HighAvailability_DoublesComputeAndStorage(t *testing.T) {
	t.Parallel()

	pgRows := postgresFlexEastUSFixture()
	myRows := mysqlFlexEastUSFixture()

	for _, engine := range []struct {
		name         string
		rows         []azureclient.PriceItem
		resourceType string
		wantHourly   float64
	}{
		{"postgres", pgRows, "azure-native:dbforpostgresql:Server", 0.356},
		{"mysql", myRows, "azure-native:dbformysql:Server", 0.0855 * 4},
	} {
		t.Run(engine.name, func(t *testing.T) {
			t.Parallel()

			wantCompute := engine.wantHourly * pluginsdk.HoursPerMonth
			wantStorage := 0.115 * 128

			haModes := []struct {
				name   string
				tags   map[string]string
				attrs  map[string]any
				wantHA bool
			}{
				{name: "empty", tags: map[string]string{"size_gb": "128"}, wantHA: false},
				{
					name:   "Disabled",
					tags:   map[string]string{"size_gb": "128", "highAvailability.mode": "Disabled"},
					wantHA: false,
				},
				{
					name:   "NotSet",
					tags:   map[string]string{"size_gb": "128", "highAvailability.mode": "NotSet"},
					wantHA: false,
				},
				{
					name: "standby zone only",
					attrs: map[string]any{
						"storage":          map[string]any{"storageSizeGB": 128},
						"highAvailability": map[string]any{"standbyAvailabilityZone": "2"},
					},
					wantHA: false,
				},
				{
					name:   "SameZone dotted",
					tags:   map[string]string{"size_gb": "128", "highAvailability.mode": "SameZone"},
					wantHA: true,
				},
				{
					name:   "ZoneRedundant case-insensitive",
					tags:   map[string]string{"size_gb": "128", "highAvailability.mode": "zoneredundant"},
					wantHA: true,
				},
				{
					name:   "collapsed highAvailability tag",
					tags:   map[string]string{"size_gb": "128", "highAvailability": "ZoneRedundant"},
					wantHA: true,
				},
				{
					name: "attributes object",
					attrs: map[string]any{
						"storage":          map[string]any{"storageSizeGB": 128},
						"highAvailability": map[string]any{"mode": "SameZone"},
					},
					wantHA: true,
				},
			}

			for _, tc := range haModes {
				t.Run(tc.name, func(t *testing.T) {
					t.Parallel()

					calc := newFlexCalc(t, engine.rows, nil)
					desc := &finfocusv1.ResourceDescriptor{
						Provider:     providerAzure,
						ResourceType: engine.resourceType,
						Region:       "eastus",
						Sku:          "Standard_D4ds_v5",
						Tags:         tc.tags,
					}
					if tc.attrs != nil {
						desc.Attributes = mustAttributes(t, tc.attrs)
					}
					resp, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
						Resource: desc,
					})
					if err != nil {
						t.Fatalf("GetProjectedCost() error = %v", err)
					}
					bd := resp.GetCostBreakdown()
					if !tc.wantHA {
						if _, ok := bd["high_availability"]; ok {
							t.Fatalf("unexpected high_availability component: %v", bd)
						}
						if math.Abs(resp.GetCostPerMonth()-(wantCompute+wantStorage)) > 1e-9 {
							t.Fatalf("cost = %v, want %v", resp.GetCostPerMonth(), wantCompute+wantStorage)
						}
						return
					}
					wantHA := wantCompute + wantStorage
					if len(bd) != 3 || math.Abs(bd["high_availability"]-wantHA) > 1e-9 {
						t.Fatalf("breakdown = %v, want high_availability=%v", bd, wantHA)
					}
					if math.Abs(resp.GetCostPerMonth()-2*wantHA) > 1e-9 {
						t.Fatalf("cost = %v, want %v", resp.GetCostPerMonth(), 2*wantHA)
					}
				})
			}
		})
	}
}

func TestFlexServer_ExtraStorageFeatureNotes_MentionedInBillingDetail(t *testing.T) {
	t.Parallel()

	calc := newFlexCalc(t, postgresFlexEastUSFixture(), nil)
	for _, tc := range []struct {
		name    string
		tags    map[string]string
		wantSub string
		banSub  string
	}{
		{
			name:    "storageTier",
			tags:    map[string]string{"size_gb": "128", "storageTier": "P30"},
			wantSub: "storageTier",
		},
		{
			name:    "storage.iops",
			tags:    map[string]string{"size_gb": "128", "storage.iops": "3000"},
			wantSub: "storage.iops",
		},
		{
			name:    "storage.ioScalingEnabled true",
			tags:    map[string]string{"size_gb": "128", "storage.ioScalingEnabled": "true"},
			wantSub: "storage.ioScalingEnabled",
		},
		{
			name:    "storage.autoIoScaling Enabled",
			tags:    map[string]string{"size_gb": "128", "storage.autoIoScaling": "Enabled"},
			wantSub: "storage.autoIoScaling",
		},
		{
			name:   "disabled flags do not claim extra charge note",
			tags:   map[string]string{"size_gb": "128", "storage.ioScalingEnabled": "false", "storage.autoIoScaling": "Disabled"},
			banSub: "Charge for",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			resp, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
				Resource: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "database/PostgreSQLFlexibleServer",
					Region:       "eastus",
					Sku:          "Standard_D4ds_v5",
					Tags:         tc.tags,
				},
			})
			if err != nil {
				t.Fatalf("GetProjectedCost() error = %v", err)
			}
			detail := resp.GetBillingDetail()
			if tc.wantSub != "" &&
				(!strings.Contains(detail, tc.wantSub) || !strings.Contains(strings.ToLower(detail), "not included")) {
				t.Fatalf("billing_detail %q must mention %q is not included", detail, tc.wantSub)
			}
			if tc.banSub != "" && strings.Contains(detail, tc.banSub) {
				t.Fatalf("billing_detail %q should not contain %q", detail, tc.banSub)
			}
		})
	}
}

func TestFlexServer_InputShapes_AllFormsAccepted(t *testing.T) {
	t.Parallel()

	pgRows := postgresFlexEastUSFixture()
	myRows := mysqlFlexEastUSFixture()
	wantPG := 0.356*pluginsdk.HoursPerMonth + 0.115*128
	wantMy := 0.0855*4*pluginsdk.HoursPerMonth + 0.115*128

	tests := []struct {
		name        string
		rows        []azureclient.PriceItem
		desc        *finfocusv1.ResourceDescriptor
		wantMonthly float64
	}{
		{
			name: "postgres classic skuName and storageMb",
			rows: pgRows,
			desc: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "azure:postgresql/flexibleServer:FlexibleServer",
				Region:       "eastus",
				Tags:         map[string]string{"skuName": "GP_Standard_D4ds_v5", "storageMb": "131072"},
			},
			wantMonthly: wantPG,
		},
		{
			name: "postgres native attributes with sku and storage objects",
			rows: pgRows,
			desc: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzureNative,
				ResourceType: "azure-native:dbforpostgresql:Server",
				Region:       "eastus",
				Attributes: mustAttributes(t, map[string]any{
					"sku":     map[string]any{"name": "Standard_D4ds_v5", "tier": "GeneralPurpose"},
					"storage": map[string]any{"storageSizeGB": 128, "type": "Premium_LRS"},
				}),
			},
			wantMonthly: wantPG,
		},
		{
			name: "postgres collapsed one-field storage tag and sizeGb fallback",
			rows: pgRows,
			desc: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "database/PostgreSQLFlexibleServer",
				Region:       "eastus",
				Sku:          "Standard_D4ds_v5",
				Tags:         map[string]string{"storage": "128"},
			},
			wantMonthly: wantPG,
		},
		{
			name: "postgres unknown descriptor Sku falls back to skuName tag",
			rows: pgRows,
			desc: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "azure:postgresql/flexibleServer:FlexibleServer",
				Region:       "eastus",
				Sku:          pulumiUnknownValue,
				Tags:         map[string]string{"skuName": "GP_Standard_D4ds_v5", "sizeGb": "128"},
			},
			wantMonthly: wantPG,
		},
		{
			name: "mysql classic storage.sizeGb and skuName",
			rows: myRows,
			desc: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "AZURE:MYSQL/FLEXIBLESERVER:FLEXIBLESERVER",
				Region:       "eastus",
				Tags:         map[string]string{"skuName": "gp_standard_d4ds_v5", "storage.sizeGb": "128"},
			},
			wantMonthly: wantMy,
		},
		{
			name: "mysql native attributes with Premium_LRS",
			rows: myRows,
			desc: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "AZURE-NATIVE:DBFORMYSQL:SERVER",
				Region:       "eastus",
				Attributes: mustAttributes(t, map[string]any{
					"sku":     map[string]any{"name": "Standard_D4ds_v5", "tier": "GeneralPurpose"},
					"storage": map[string]any{"storageSizeGB": 128, "type": "premium_lrs"},
				}),
			},
			wantMonthly: wantMy,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			calc := newFlexCalc(t, tc.rows, nil)
			resp, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
				Resource: tc.desc,
			})
			if err != nil {
				t.Fatalf("GetProjectedCost() error = %v", err)
			}
			if math.Abs(resp.GetCostPerMonth()-tc.wantMonthly) > 1e-9 {
				t.Fatalf("cost = %v, want %v", resp.GetCostPerMonth(), tc.wantMonthly)
			}
		})
	}
}

func TestFlexServer_Errors_AmbiguityNotFoundCurrencyAndBounds(t *testing.T) {
	t.Parallel()

	const pgSvc = "Azure Database for PostgreSQL"
	const pgStorageProd = "Azure Database for PostgreSQL Flex Server Storage"
	pgStorageRow := flexRow(pgSvc, pgStorageProd, "Storage", "Storage Data Stored", "Storage", "1 GB/Month", 0.115)

	t.Run("ambiguous whole-size rows", func(t *testing.T) {
		t.Parallel()

		rows := []azureclient.PriceItem{
			flexRow(
				pgSvc,
				"Azure Database for PostgreSQL Flexible Server General Purpose Ddsv5 Series Compute",
				"4 vCore",
				"vCore",
				"Standard_D4ds_v5",
				"1 Hour",
				0.356,
			),
			flexRow(
				pgSvc,
				"Azure Database for PostgreSQL Flexible Server General Purpose Ddsv5 Series Compute",
				"4 vCore",
				"vCore",
				"Standard_D4ds_v5",
				"1 Hour",
				0.400,
			),
			pgStorageRow,
		}
		_, err := newFlexCalc(t, rows, nil).GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
			Resource: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "database/PostgreSQLFlexibleServer",
				Region:       "eastus",
				Sku:          "Standard_D4ds_v5",
				Tags:         map[string]string{"size_gb": "64"},
			},
		})
		if status.Code(err) != codes.InvalidArgument || !strings.Contains(strings.ToLower(err.Error()), "ambiguous") {
			t.Fatalf("error = %v, want InvalidArgument mentioning ambiguous", err)
		}
	})

	t.Run("ambiguous per-vCore rows", func(t *testing.T) {
		t.Parallel()

		rows := []azureclient.PriceItem{
			flexRow(
				pgSvc,
				"Azure Database for PostgreSQL Flexible Server General Purpose Ddsv6 Series Compute",
				"1 vCore",
				"1 vCore",
				"1 vCore",
				"1 Hour",
				0.112,
			),
			flexRow(
				pgSvc,
				"Azure Database for PostgreSQL Flexible Server General Purpose Ddsv6 Series Compute",
				"vCore",
				"vCore",
				"vCore",
				"1 Hour",
				0.125,
			),
			pgStorageRow,
		}
		_, err := newFlexCalc(t, rows, nil).GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
			Resource: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "database/PostgreSQLFlexibleServer",
				Region:       "eastus",
				Sku:          "Standard_D4ds_v6",
				Tags:         map[string]string{"size_gb": "64"},
			},
		})
		if status.Code(err) != codes.InvalidArgument || !strings.Contains(strings.ToLower(err.Error()), "ambiguous") {
			t.Fatalf("error = %v, want InvalidArgument mentioning ambiguous", err)
		}
	})

	t.Run("ambiguous Burstable BS rows", func(t *testing.T) {
		t.Parallel()

		rows := []azureclient.PriceItem{
			flexRow(
				pgSvc,
				"Azure Database for PostgreSQL Flexible Server Burstable BS Series Compute",
				"B2ms",
				"B2ms vCore",
				"Standard_B2ms",
				"1 Hour",
				0.136,
			),
			flexRow(
				pgSvc,
				"Azure Database for PostgreSQL Flexible Server Burstable BS Series Compute",
				"B2ms",
				"B2ms",
				"B2MS",
				"1 Hour",
				0.150,
			),
			pgStorageRow,
		}
		_, err := newFlexCalc(t, rows, nil).GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
			Resource: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "database/PostgreSQLFlexibleServer",
				Region:       "eastus",
				Sku:          "B_Standard_B2ms",
				Tags:         map[string]string{"size_gb": "64"},
			},
		})
		if status.Code(err) != codes.InvalidArgument || !strings.Contains(strings.ToLower(err.Error()), "ambiguous") {
			t.Fatalf("error = %v, want InvalidArgument mentioning ambiguous", err)
		}
	})

	t.Run("ambiguous storage rows", func(t *testing.T) {
		t.Parallel()

		rows := []azureclient.PriceItem{
			flexRow(
				pgSvc,
				"Azure Database for PostgreSQL Flexible Server General Purpose Ddsv5 Series Compute",
				"4 vCore",
				"vCore",
				"Standard_D4ds_v5",
				"1 Hour",
				0.356,
			),
			pgStorageRow,
			flexRow(pgSvc, pgStorageProd, "Storage", "Storage Data Stored", "Storage", "1 GB/Month", 0.15),
		}
		_, err := newFlexCalc(t, rows, nil).GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
			Resource: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "database/PostgreSQLFlexibleServer",
				Region:       "eastus",
				Sku:          "Standard_D4ds_v5",
				Tags:         map[string]string{"size_gb": "64"},
			},
		})
		if status.Code(err) != codes.InvalidArgument || !strings.Contains(strings.ToLower(err.Error()), "ambiguous") {
			t.Fatalf("error = %v, want InvalidArgument mentioning ambiguous", err)
		}
	})

	t.Run("not found names size and region and does not match neighbouring or substring series", func(t *testing.T) {
		t.Parallel()

		rows := []azureclient.PriceItem{
			flexRow(
				pgSvc,
				"Azure Database for PostgreSQL Flexible Server General Purpose Dadsv5 Series Compute",
				"4 vCore",
				"vCore",
				"Standard_D4ads_v5",
				"1 Hour",
				0.356,
			),
			flexRow(
				pgSvc,
				"Azure Database for PostgreSQL Flexible Server General Purpose Ddsv4 Series Compute",
				"1 vCore",
				"vCore",
				"1 vCore",
				"1 Hour",
				0.089,
			),
			flexRow(
				pgSvc,
				"Azure Database for PostgreSQL Flexible Server General Purpose Ddsv5Series Compute",
				"4 vCore",
				"vCore",
				"Standard_D4ds_v5",
				"1 Hour",
				0.356,
			),
			pgStorageRow,
		}
		_, err := newFlexCalc(t, rows, nil).GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
			Resource: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "database/PostgreSQLFlexibleServer",
				Region:       "eastus",
				Sku:          "Standard_D4ds_v5",
				Tags:         map[string]string{"size_gb": "64"},
			},
		})
		if status.Code(err) != codes.NotFound || !strings.Contains(err.Error(), "Standard_D4ds_v5") ||
			!strings.Contains(err.Error(), "eastus") {
			t.Fatalf("error = %v, want NotFound naming Standard_D4ds_v5 and eastus", err)
		}
	})

	t.Run("confidential size does not match non-confidential product", func(t *testing.T) {
		t.Parallel()

		rows := []azureclient.PriceItem{
			flexRow(
				pgSvc,
				"Azure Database for PostgreSQL Flexible Server General Purpose DCadsv6 Series Compute",
				"1 vCore",
				"1 vCore",
				"1 vCore",
				"1 Hour",
				0.112,
			),
			pgStorageRow,
		}
		_, err := newFlexCalc(t, rows, nil).GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
			Resource: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "database/PostgreSQLFlexibleServer",
				Region:       "eastus",
				Sku:          "Standard_DC4ads_v6",
				Tags:         map[string]string{"size_gb": "64"},
			},
		})
		if status.Code(err) != codes.NotFound {
			t.Fatalf("error = %v, want NotFound for non-confidential product", err)
		}
	})

	t.Run("MySQL Edsv4 ignores Standard_Eas decoy even at different price", func(t *testing.T) {
		t.Parallel()

		const mySvc = "Azure Database for MySQL"
		rows := []azureclient.PriceItem{
			flexRow(
				mySvc,
				mysqlEdsv4Product,
				"1 vCore",
				"vCore",
				"AzureDB_MySQL_Flexible_Server_Memory_Optimized_Edsv4Series_Compute",
				"1 Hour",
				0.1181,
			),
			flexRow(
				mySvc,
				mysqlEdsv4Product,
				"Standard_Eas",
				"vCore",
				"AzureDB_MySQL_Flexible_Server_Memory_Optimized_Edsv4Series_Compute",
				"1 Hour",
				9.99,
			),
			flexRow(mySvc, mysqlStorageProduct, "Storage", "Storage Data Stored", "Storage", "1 GB/Month", 0.115),
		}
		resp, err := newFlexCalc(
			t,
			rows,
			nil,
		).GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
			Resource: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "database/MySQLFlexibleServer",
				Region:       "eastus",
				Sku:          "MO_Standard_E4ds_v4",
				Tags:         map[string]string{"size_gb": "64"},
			},
		})
		if err != nil {
			t.Fatalf("GetProjectedCost() error = %v", err)
		}
		want := 0.1181*4*pluginsdk.HoursPerMonth + 0.115*64
		if math.Abs(resp.GetCostPerMonth()-want) > 1e-9 {
			t.Fatalf("cost = %v, want %v", resp.GetCostPerMonth(), want)
		}
	})

	t.Run("mixed currency between compute and storage", func(t *testing.T) {
		t.Parallel()

		eurStorage := pgStorageRow
		eurStorage.CurrencyCode = "EUR"
		rows := []azureclient.PriceItem{
			flexRow(
				pgSvc,
				"Azure Database for PostgreSQL Flexible Server General Purpose Ddsv5 Series Compute",
				"4 vCore",
				"vCore",
				"Standard_D4ds_v5",
				"1 Hour",
				0.356,
			),
			eurStorage,
		}
		_, err := newFlexCalc(t, rows, nil).GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
			Resource: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "database/PostgreSQLFlexibleServer",
				Region:       "eastus",
				Sku:          "Standard_D4ds_v5",
				Tags:         map[string]string{"size_gb": "64"},
			},
		})
		if status.Code(err) != codes.InvalidArgument || !strings.Contains(strings.ToLower(err.Error()), "currenc") {
			t.Fatalf("error = %v, want InvalidArgument mentioning currencies", err)
		}
	})

	t.Run("bounds reject overflow and negative sizes or vcores", func(t *testing.T) {
		t.Parallel()

		calc := newFlexCalc(t, postgresFlexEastUSFixture(), nil)
		for _, tc := range []struct {
			name string
			sku  string
			tags map[string]string
		}{
			{"zero vcores", "Standard_D0ds_v5", map[string]string{"size_gb": "64"}},
			{"huge vcores", "Standard_D999999999ds_v5", map[string]string{"size_gb": "64"}},
			{"zero size_gb", "Standard_D4ds_v5", map[string]string{"size_gb": "0"}},
			{"negative size_gb", "Standard_D4ds_v5", map[string]string{"size_gb": "-10"}},
			{"huge size_gb", "Standard_D4ds_v5", map[string]string{"size_gb": "1e12"}},
			{"NaN size_gb", "Standard_D4ds_v5", map[string]string{"size_gb": "NaN"}},
			{"Inf size_gb", "Standard_D4ds_v5", map[string]string{"size_gb": "Inf"}},
			{"trailing junk size_gb", "Standard_D4ds_v5", map[string]string{"size_gb": "64abc"}},
			{"zero storageMb", "Standard_D4ds_v5", map[string]string{"storageMb": "0"}},
			{"negative storageMb", "Standard_D4ds_v5", map[string]string{"storageMb": "-32768"}},
			{"huge storageMb", "Standard_D4ds_v5", map[string]string{"storageMb": "1e15"}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				_, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
					Resource: &finfocusv1.ResourceDescriptor{
						Provider:     providerAzure,
						ResourceType: "database/PostgreSQLFlexibleServer",
						Region:       "eastus",
						Sku:          tc.sku,
						Tags:         tc.tags,
					},
				})
				if status.Code(err) != codes.InvalidArgument {
					t.Fatalf("error = %v, want InvalidArgument", err)
				}
			})
		}
	})
}

type flexValidCase struct {
	name         string
	rows         []azureclient.PriceItem
	desc         *finfocusv1.ResourceDescriptor
	estimateAttr map[string]any
	wantHourly   float64
	wantMonthly  float64
	wantFocusSvc string
}

type flexRefusedCase struct {
	name         string
	desc         *finfocusv1.ResourceDescriptor
	estimateAttr map[string]any
	wantSub      string
}

func assertFlexAllRPCsValid(t *testing.T, ctx context.Context, tc flexValidCase) {
	t.Helper()

	calc := newFlexCalc(t, tc.rows, nil)
	calc.SetBillingAccountID("ba-flex")

	sup, err := calc.Supports(ctx, &finfocusv1.SupportsRequest{Resource: tc.desc})
	if err != nil || !sup.GetSupported() {
		t.Fatalf("Supports() = (%v, %q, %v), want supported", sup.GetSupported(), sup.GetReason(), err)
	}
	dry, err := calc.DryRun(ctx, &finfocusv1.DryRunRequest{Resource: tc.desc})
	if err != nil {
		t.Fatalf("DryRun() error = %v", err)
	}
	assertSupportedDryRun(t, dry)

	proj, err := calc.GetProjectedCost(ctx, &finfocusv1.GetProjectedCostRequest{Resource: tc.desc})
	if err != nil {
		t.Fatalf("GetProjectedCost() error = %v", err)
	}
	if math.Abs(proj.GetCostPerMonth()-tc.wantMonthly) > 1e-9 {
		t.Fatalf("projected = %v, want %v", proj.GetCostPerMonth(), tc.wantMonthly)
	}

	est, err := calc.EstimateCost(ctx, newEstimateCostRequest(t, tc.desc.GetResourceType(), tc.estimateAttr))
	if err != nil {
		t.Fatalf("EstimateCost() error = %v", err)
	}
	if math.Abs(est.GetCostMonthly()-tc.wantMonthly) > 1e-9 {
		t.Fatalf("estimate = %v, want %v", est.GetCostMonthly(), tc.wantMonthly)
	}

	start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	actual, err := calc.GetActualCost(ctx, &finfocusv1.GetActualCostRequest{
		ResourceId:       "db-1",
		Resource:         tc.desc,
		Start:            timestamppb.New(start),
		End:              timestamppb.New(start.Add(24 * time.Hour)),
		BillingAccountId: "ba-flex",
	})
	if err != nil {
		t.Fatalf("GetActualCost() error = %v", err)
	}
	wantActual := tc.wantMonthly * (24.0 / pluginsdk.HoursPerMonth)
	res := actual.GetResults()[0]
	if math.Abs(res.GetCost()-wantActual) > 1e-9 {
		t.Fatalf("actual = %v, want %v", res.GetCost(), wantActual)
	}
	assertFlexFocusAndSpec(t, ctx, calc, tc, res.GetFocusRecord())
}

func assertFlexFocusAndSpec(
	t *testing.T,
	ctx context.Context,
	calc *Calculator,
	tc flexValidCase,
	rec *finfocusv1.FocusCostRecord,
) {
	t.Helper()

	if rec == nil {
		t.Fatal("FocusRecord is nil")
	}
	if err := pluginsdk.ValidateFocusRecord(rec); err != nil {
		t.Fatalf("ValidateFocusRecord() error = %v", err)
	}
	if rec.GetServiceName() != tc.wantFocusSvc ||
		rec.GetServiceCategory() != finfocusv1.FocusServiceCategory_FOCUS_SERVICE_CATEGORY_DATABASE ||
		rec.GetServiceSubcategory() != "Relational Databases" {
		t.Fatalf("FOCUS service = %q / %s / %q",
			rec.GetServiceName(), rec.GetServiceCategory(), rec.GetServiceSubcategory())
	}
	if rec.GetListUnitPrice() != 0 {
		t.Fatalf("FOCUS list_unit_price = %v, want 0 for multi-meter quote", rec.GetListUnitPrice())
	}

	specResp, err := calc.GetPricingSpec(ctx, &finfocusv1.GetPricingSpecRequest{Resource: tc.desc})
	if err != nil {
		t.Fatalf("GetPricingSpec() error = %v", err)
	}
	spec := specResp.GetSpec()
	if err := plugintesting.ValidatePricingSpec(spec); err != nil {
		t.Fatalf("ValidatePricingSpec() error = %v", err)
	}
	if spec.GetBillingMode() != billingModePerHour ||
		spec.GetUnit() != specUnitHourName ||
		math.Abs(spec.GetRatePerUnit()-tc.wantHourly) > 1e-9 {
		t.Fatalf("spec = %s/%s/%v, want per_hour/hour/%v",
			spec.GetBillingMode(), spec.GetUnit(), spec.GetRatePerUnit(), tc.wantHourly)
	}
	if !hasHint(spec.GetMetricHints(), tagSizeGB) {
		t.Fatalf("metric_hints = %v, want size_gb", spec.GetMetricHints())
	}
	if !containsText(spec.GetAssumptions(), "730 hours") {
		t.Fatalf("assumptions = %v, want 730 hours", spec.GetAssumptions())
	}
}

func assertFlexAllRPCsRefused(
	t *testing.T,
	ctx context.Context,
	rows []azureclient.PriceItem,
	tc flexRefusedCase,
) {
	t.Helper()

	var calls atomic.Int32
	calc := newFlexCalc(t, rows, &calls)
	wantLower := strings.ToLower(tc.wantSub)

	sup, err := calc.Supports(ctx, &finfocusv1.SupportsRequest{Resource: tc.desc})
	if err != nil || sup.GetSupported() || !strings.Contains(strings.ToLower(sup.GetReason()), wantLower) {
		t.Fatalf("Supports() = (%v, %q, %v), want unsupported naming %q",
			sup.GetSupported(), sup.GetReason(), err, tc.wantSub)
	}
	dry, err := calc.DryRun(ctx, &finfocusv1.DryRunRequest{Resource: tc.desc})
	if err != nil || !dry.GetResourceTypeSupported() || dry.GetConfigurationValid() ||
		!strings.Contains(strings.ToLower(strings.Join(dry.GetConfigurationErrors(), " ")), wantLower) {
		t.Fatalf("DryRun() = (%v, %v, %v, %v), want invalid naming %q",
			dry.GetResourceTypeSupported(), dry.GetConfigurationValid(), dry.GetConfigurationErrors(), err, tc.wantSub)
	}
	assertFlexCostRPCsRefused(t, ctx, calc, tc.desc, tc.estimateAttr, tc.wantSub)
	if calls.Load() != 0 {
		t.Fatalf("HTTP calls = %d, want 0 for refused input", calls.Load())
	}
}

func assertFlexCostRPCsRefused(
	t *testing.T,
	ctx context.Context,
	calc *Calculator,
	desc *finfocusv1.ResourceDescriptor,
	estimateAttr map[string]any,
	wantSub string,
) {
	t.Helper()

	wantLower := strings.ToLower(wantSub)
	if _, err := calc.GetProjectedCost(
		ctx,
		&finfocusv1.GetProjectedCostRequest{Resource: desc},
	); status.Code(
		err,
	) != codes.InvalidArgument ||
		!strings.Contains(strings.ToLower(err.Error()), wantLower) {
		t.Fatalf("GetProjectedCost() = %v, want InvalidArgument naming %q", err, wantSub)
	}
	if _, err := calc.GetActualCost(
		ctx,
		&finfocusv1.GetActualCostRequest{Resource: desc},
	); status.Code(
		err,
	) != codes.InvalidArgument ||
		!strings.Contains(strings.ToLower(err.Error()), wantLower) {
		t.Fatalf("GetActualCost() = %v, want InvalidArgument naming %q", err, wantSub)
	}
	if _, err := calc.GetPricingSpec(
		ctx,
		&finfocusv1.GetPricingSpecRequest{Resource: desc},
	); status.Code(
		err,
	) != codes.InvalidArgument ||
		!strings.Contains(strings.ToLower(err.Error()), wantLower) {
		t.Fatalf("GetPricingSpec() = %v, want InvalidArgument naming %q", err, wantSub)
	}
	if _, err := calc.EstimateCost(
		ctx,
		newEstimateCostRequest(t, desc.GetResourceType(), estimateAttr),
	); status.Code(
		err,
	) != codes.InvalidArgument ||
		!strings.Contains(strings.ToLower(err.Error()), wantLower) {
		t.Fatalf("EstimateCost() = %v, want InvalidArgument naming %q", err, wantSub)
	}
}

func TestFlexServer_AllRPCs_AgreeOnValidAndRefusedInputs(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	pgRows := postgresFlexEastUSFixture()
	myRows := mysqlFlexEastUSFixture()

	t.Run("valid inputs agree across all six RPCs", func(t *testing.T) {
		t.Parallel()

		cases := []flexValidCase{
			{
				name: "postgres descriptor Sku and flat tags",
				rows: pgRows,
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "database/PostgreSQLFlexibleServer",
					Region:       "eastus",
					Sku:          "GP_Standard_D4ds_v5",
					Tags:         map[string]string{"storageMb": "131072"},
				},
				estimateAttr: map[string]any{
					"location":  "eastus",
					"skuName":   "GP_Standard_D4ds_v5",
					"storageMb": 131072,
				},
				wantHourly:   0.356,
				wantMonthly:  0.356*pluginsdk.HoursPerMonth + 0.115*128,
				wantFocusSvc: "Azure DB for PostgreSQL",
			},
			{
				name: "postgres native attributes with HA",
				rows: pgRows,
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzureNative,
					ResourceType: "azure-native:dbforpostgresql:Server",
					Region:       "eastus",
					Attributes: mustAttributes(t, map[string]any{
						"sku":              map[string]any{"name": "Standard_D4ds_v5", "tier": "GeneralPurpose"},
						"storage":          map[string]any{"storageSizeGB": 128, "type": "Premium_LRS"},
						"highAvailability": map[string]any{"mode": "ZoneRedundant"},
					}),
				},
				estimateAttr: map[string]any{
					"location":         "eastus",
					"sku":              map[string]any{"name": "Standard_D4ds_v5", "tier": "GeneralPurpose"},
					"storage":          map[string]any{"storageSizeGB": 128, "type": "Premium_LRS"},
					"highAvailability": map[string]any{"mode": "ZoneRedundant"},
				},
				wantHourly:   0.356,
				wantMonthly:  2 * (0.356*pluginsdk.HoursPerMonth + 0.115*128),
				wantFocusSvc: "Azure DB for PostgreSQL",
			},
			{
				name: "mysql dotted tags",
				rows: myRows,
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "azure:mysql/flexibleServer:FlexibleServer",
					Region:       "eastus",
					Tags: map[string]string{
						"sku.name":       "Standard_D4ds_v5",
						"sku.tier":       "GeneralPurpose",
						"storage.sizeGb": "100",
					},
				},
				estimateAttr: map[string]any{
					"location":       "eastus",
					"sku.name":       "Standard_D4ds_v5",
					"sku.tier":       "GeneralPurpose",
					"storage.sizeGb": 100,
				},
				wantHourly:   0.0855 * 4,
				wantMonthly:  0.0855*4*pluginsdk.HoursPerMonth + 0.115*100,
				wantFocusSvc: "Azure DB for MySQL",
			},
			{
				name: "mysql native attributes object",
				rows: myRows,
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "azure-native:dbformysql:Server",
					Region:       "eastus",
					Attributes: mustAttributes(t, map[string]any{
						"sku":     map[string]any{"name": "Standard_E4ds_v5", "tier": "MemoryOptimized"},
						"storage": map[string]any{"storageSizeGB": 200},
					}),
				},
				estimateAttr: map[string]any{
					"location": "eastus",
					"sku":      map[string]any{"name": "Standard_E4ds_v5", "tier": "MemoryOptimized"},
					"storage":  map[string]any{"storageSizeGB": 200},
				},
				wantHourly:   0.472,
				wantMonthly:  0.472*pluginsdk.HoursPerMonth + 0.115*200,
				wantFocusSvc: "Azure DB for MySQL",
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				assertFlexAllRPCsValid(t, ctx, tc)
			})
		}
	})

	t.Run("refused inputs agree across all six RPCs", func(t *testing.T) {
		t.Parallel()

		refused := []flexRefusedCase{
			{
				name: "missing region",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "database/PostgreSQLFlexibleServer",
					Sku:          "Standard_D4ds_v5",
					Tags:         map[string]string{"size_gb": "128"},
				},
				estimateAttr: map[string]any{"sku": "Standard_D4ds_v5", "size_gb": 128},
				wantSub:      "region",
			},
			{
				name: "missing sku from tier-only native sku object",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "azure-native:dbforpostgresql:Server",
					Region:       "eastus",
					Attributes: mustAttributes(t, map[string]any{
						"sku":     map[string]any{"tier": "GeneralPurpose"},
						"storage": map[string]any{"storageSizeGB": 128},
					}),
				},
				estimateAttr: map[string]any{
					"location": "eastus",
					"sku":      map[string]any{"tier": "GeneralPurpose"},
					"storage":  map[string]any{"storageSizeGB": 128},
				},
				wantSub: "sku",
			},
			{
				name: "invalid storage.type PremiumV2_LRS",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "azure-native:dbforpostgresql:Server",
					Region:       "eastus",
					Attributes: mustAttributes(t, map[string]any{
						"sku":     map[string]any{"name": "Standard_D4ds_v5", "tier": "GeneralPurpose"},
						"storage": map[string]any{"storageSizeGB": 128, "type": "PremiumV2_LRS"},
					}),
				},
				estimateAttr: map[string]any{
					"location": "eastus",
					"sku":      map[string]any{"name": "Standard_D4ds_v5", "tier": "GeneralPurpose"},
					"storage":  map[string]any{"storageSizeGB": 128, "type": "PremiumV2_LRS"},
				},
				wantSub: "PremiumV2_LRS",
			},
			{
				name: "invalid storage.type UltraSSD_LRS",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "azure-native:dbformysql:Server",
					Region:       "eastus",
					Sku:          "Standard_D4ds_v5",
					Tags:         map[string]string{"size_gb": "128", "storage.type": "UltraSSD_LRS"},
				},
				estimateAttr: map[string]any{
					"location":     "eastus",
					"sku":          "Standard_D4ds_v5",
					"size_gb":      128,
					"storage.type": "UltraSSD_LRS",
				},
				wantSub: "UltraSSD_LRS",
			},
			{
				name: "unrecognized storage.type StandardSSD_LRS",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "azure-native:dbforpostgresql:Server",
					Region:       "eastus",
					Sku:          "Standard_D4ds_v5",
					Tags:         map[string]string{"size_gb": "128", "storage.type": "StandardSSD_LRS"},
				},
				estimateAttr: map[string]any{
					"location":     "eastus",
					"sku":          "Standard_D4ds_v5",
					"size_gb":      128,
					"storage.type": "StandardSSD_LRS",
				},
				wantSub: "StandardSSD_LRS",
			},
			{
				name: "invalid highAvailability.mode",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "database/PostgreSQLFlexibleServer",
					Region:       "eastus",
					Sku:          "Standard_D4ds_v5",
					Tags:         map[string]string{"size_gb": "128", "highAvailability.mode": "GeoRedundant"},
				},
				estimateAttr: map[string]any{
					"location":         "eastus",
					"sku":              "Standard_D4ds_v5",
					"size_gb":          128,
					"highAvailability": map[string]any{"mode": "GeoRedundant"},
				},
				wantSub: "GeoRedundant",
			},
			{
				name: "Burstable BS with HA",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "database/PostgreSQLFlexibleServer",
					Region:       "eastus",
					Sku:          "B_Standard_B1ms",
					Tags:         map[string]string{"size_gb": "64", "highAvailability.mode": "ZoneRedundant"},
				},
				estimateAttr: map[string]any{
					"location":         "eastus",
					"skuName":          "B_Standard_B1ms",
					"size_gb":          64,
					"highAvailability": map[string]any{"mode": "ZoneRedundant"},
				},
				wantSub: "Burstable",
			},
			{
				name: "Burstable v2 with HA",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "database/PostgreSQLFlexibleServer",
					Region:       "eastus",
					Sku:          "Standard_B2as_v2",
					Tags:         map[string]string{"size_gb": "64", "highAvailability.mode": "SameZone"},
				},
				estimateAttr: map[string]any{
					"location":         "eastus",
					"sku":              "Standard_B2as_v2",
					"size_gb":          64,
					"highAvailability": map[string]any{"mode": "SameZone"},
				},
				wantSub: "Burstable",
			},
			{
				name: "tier prefix disagrees with size family",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "database/MySQLFlexibleServer",
					Region:       "eastus",
					Sku:          "MO_Standard_D4ds_v5",
					Tags:         map[string]string{"size_gb": "64"},
				},
				estimateAttr: map[string]any{"location": "eastus", "skuName": "MO_Standard_D4ds_v5", "size_gb": 64},
				wantSub:      "tier",
			},
			{
				name: "sku.tier disagrees with size family",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "azure-native:dbforpostgresql:Server",
					Region:       "eastus",
					Attributes: mustAttributes(t, map[string]any{
						"sku":     map[string]any{"name": "Standard_D4ds_v5", "tier": "MemoryOptimized"},
						"storage": map[string]any{"storageSizeGB": 64},
					}),
				},
				estimateAttr: map[string]any{
					"location": "eastus",
					"sku":      map[string]any{"name": "Standard_D4ds_v5", "tier": "MemoryOptimized"},
					"storage":  map[string]any{"storageSizeGB": 64},
				},
				wantSub: "MemoryOptimized",
			},
			{
				name: "confidential DC size disagrees with MemoryOptimized tier",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "database/PostgreSQLFlexibleServer",
					Region:       "eastus",
					Sku:          "MO_Standard_DC4ads_v6",
					Tags:         map[string]string{"size_gb": "64"},
				},
				estimateAttr: map[string]any{"location": "eastus", "skuName": "MO_Standard_DC4ads_v6", "size_gb": 64},
				wantSub:      "tier",
			},
			{
				name: "invalid sku.tier value",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "azure-native:dbforpostgresql:Server",
					Region:       "eastus",
					Attributes: mustAttributes(t, map[string]any{
						"sku":     map[string]any{"name": "Standard_D4ds_v5", "tier": "Hyperscale"},
						"storage": map[string]any{"storageSizeGB": 64},
					}),
				},
				estimateAttr: map[string]any{
					"location": "eastus",
					"sku":      map[string]any{"name": "Standard_D4ds_v5", "tier": "Hyperscale"},
					"storage":  map[string]any{"storageSizeGB": 64},
				},
				wantSub: "Hyperscale",
			},
			{
				name: "conflicting classic prefix and sku.tier",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "database/PostgreSQLFlexibleServer",
					Region:       "eastus",
					Sku:          "GP_Standard_D4ds_v5",
					Tags:         map[string]string{"sku.tier": "MemoryOptimized", "size_gb": "64"},
				},
				estimateAttr: map[string]any{
					"location": "eastus",
					"skuName":  "GP_Standard_D4ds_v5",
					"sku.tier": "MemoryOptimized",
					"size_gb":  64,
				},
				wantSub: "MemoryOptimized",
			},
			{
				name: "unsupported classic tier prefix",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "database/MySQLFlexibleServer",
					Region:       "eastus",
					Sku:          "BC_Standard_D4ds_v5",
					Tags:         map[string]string{"size_gb": "64"},
				},
				estimateAttr: map[string]any{"location": "eastus", "skuName": "BC_Standard_D4ds_v5", "size_gb": 64},
				wantSub:      "BC",
			},
			{
				name: "invalid SKU format",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "database/PostgreSQLFlexibleServer",
					Region:       "eastus",
					Sku:          "GP_Gen5_2",
					Tags:         map[string]string{"size_gb": "64"},
				},
				estimateAttr: map[string]any{"location": "eastus", "sku": "GP_Gen5_2", "size_gb": 64},
				wantSub:      "GP_Gen5_2",
			},
			{
				name: "non-positive storage GB",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "database/MySQLFlexibleServer",
					Region:       "eastus",
					Sku:          "Standard_D4ds_v5",
					Tags:         map[string]string{"size_gb": "0"},
				},
				estimateAttr: map[string]any{"location": "eastus", "sku": "Standard_D4ds_v5", "size_gb": 0},
				wantSub:      "size_gb",
			},
		}

		for _, tc := range refused {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				assertFlexAllRPCsRefused(t, ctx, pgRows, tc)
			})
		}
	})

	t.Run("missing size_gb refused on cost and spec RPCs including iops-only storage object", func(t *testing.T) {
		t.Parallel()

		for _, tc := range []struct {
			name         string
			desc         *finfocusv1.ResourceDescriptor
			estimateAttr map[string]any
		}{
			{
				name: "postgres missing size_gb",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "database/PostgreSQLFlexibleServer",
					Region:       "eastus",
					Sku:          "Standard_D4ds_v5",
				},
				estimateAttr: map[string]any{"location": "eastus", "sku": "Standard_D4ds_v5"},
			},
			{
				name: "mysql storage object with iops only",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "azure-native:dbformysql:Server",
					Region:       "eastus",
					Sku:          "Standard_D4ds_v5",
					Attributes: mustAttributes(t, map[string]any{
						"storage": map[string]any{"iops": 3000},
					}),
				},
				estimateAttr: map[string]any{
					"location": "eastus",
					"sku":      "Standard_D4ds_v5",
					"storage":  map[string]any{"iops": 3000},
				},
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				var calls atomic.Int32
				calc := newFlexCalc(t, pgRows, &calls)
				assertFlexCostRPCsRefused(t, ctx, calc, tc.desc, tc.estimateAttr, tagSizeGB)
				if calls.Load() != 0 {
					t.Fatalf("HTTP calls = %d, want 0", calls.Load())
				}
			})
		}
	})
}

func TestFlexServer_NearMissTokens_ReturnUnimplemented(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	calc := newFlexCalc(t, postgresFlexEastUSFixture(), nil)

	for _, token := range []string{
		"azure:postgresql/server:Server",
		"azure:mysql/server:Server",
		"azure:postgresql/flexibleServerDatabase:FlexibleServerDatabase",
		"azure-native:dbforpostgresql:Database",
		"azure-native:dbforpostgresql:SingleServer",
		"azure-native:dbformysql:SingleServer",
		"azure:mysql/flexibleDatabase:FlexibleDatabase",
		"azure-native:dbformysql:Database",
	} {
		t.Run(token, func(t *testing.T) {
			t.Parallel()

			desc := &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: token,
				Region:       "eastus",
				Sku:          "Standard_D4ds_v5",
				Tags:         map[string]string{"size_gb": "128"},
			}
			sup, err := calc.Supports(ctx, &finfocusv1.SupportsRequest{Resource: desc})
			if err != nil || sup.GetSupported() {
				t.Fatalf("Supports(%s) = (%v, %v), want unsupported", token, sup.GetSupported(), err)
			}
			dry, err := calc.DryRun(ctx, &finfocusv1.DryRunRequest{Resource: desc})
			if err != nil || dry.GetResourceTypeSupported() {
				t.Fatalf("DryRun(%s) = (%v, %v), want unsupported", token, dry.GetResourceTypeSupported(), err)
			}
			if _, err := calc.GetProjectedCost(
				ctx,
				&finfocusv1.GetProjectedCostRequest{Resource: desc},
			); status.Code(
				err,
			) != codes.Unimplemented {
				t.Fatalf("GetProjectedCost(%s) = %v, want Unimplemented", token, err)
			}
			if _, err := calc.GetActualCost(
				ctx,
				&finfocusv1.GetActualCostRequest{Resource: desc},
			); status.Code(
				err,
			) != codes.Unimplemented {
				t.Fatalf("GetActualCost(%s) = %v, want Unimplemented", token, err)
			}
			if _, err := calc.GetPricingSpec(
				ctx,
				&finfocusv1.GetPricingSpecRequest{Resource: desc},
			); status.Code(
				err,
			) != codes.Unimplemented {
				t.Fatalf("GetPricingSpec(%s) = %v, want Unimplemented", token, err)
			}
			if _, err := calc.EstimateCost(ctx, newEstimateCostRequest(t, token, map[string]any{
				"location": "eastus",
				"sku":      "Standard_D4ds_v5",
				"size_gb":  128,
			})); status.Code(err) != codes.Unimplemented {
				t.Fatalf("EstimateCost(%s) = %v, want Unimplemented", token, err)
			}
		})
	}
}

func TestEstimateCost_FlexServerUnknownInput_ReturnsInvalidArgument(t *testing.T) {
	t.Parallel()

	const (
		pg = "azure-native:dbforpostgresql:Server"
		my = "azure:mysql/flexibleServer:FlexibleServer"
	)
	unknown := pulumiUnknownValue
	rows := append(postgresFlexEastUSFixture(), mysqlFlexEastUSFixture()...)

	for _, tc := range []struct {
		name         string
		resourceType string
		attributes   map[string]any
		wantField    string
	}{
		{"pg unknown location", pg, map[string]any{"location": unknown, "sku": "Standard_D4ds_v5", "size_gb": 128}, "location"},
		{"pg unknown region", pg, map[string]any{"region": unknown, "sku": "Standard_D4ds_v5", "size_gb": 128}, "region"},
		{"pg unknown sku.name", pg, map[string]any{"sku": map[string]any{"name": unknown, "tier": "GeneralPurpose"}, "size_gb": 128}, "sku.name"},
		{"pg unknown sku.tier", pg, map[string]any{"sku": map[string]any{"name": "Standard_D4ds_v5", "tier": unknown}, "size_gb": 128}, "sku.tier"},
		{"pg unknown storage.storageSizeGB", pg, map[string]any{"sku": "Standard_D4ds_v5", "storage": map[string]any{"storageSizeGB": unknown}}, "storage.storageSizeGB"},
		{"pg unknown storage.type", pg, map[string]any{"sku": "Standard_D4ds_v5", "storage": map[string]any{"storageSizeGB": 128, "type": unknown}}, "storage.type"},
		{"pg unknown storage block", pg, map[string]any{"sku": "Standard_D4ds_v5", "storage": unknown}, "storage"},
		{"pg unknown storageMb", pg, map[string]any{"sku": "Standard_D4ds_v5", "storageMb": unknown}, "storageMb"},
		{"pg unknown highAvailability.mode", pg, map[string]any{"sku": "Standard_D4ds_v5", "size_gb": 128, "highAvailability": map[string]any{"mode": unknown}}, "highAvailability.mode"},
		{"pg unknown highAvailability block", pg, map[string]any{"sku": "Standard_D4ds_v5", "size_gb": 128, "highAvailability": unknown}, "highAvailability"},
		{"my unknown skuName", my, map[string]any{"skuName": unknown, "size_gb": 128}, "skuName"},
		{"my unknown storage.sizeGb", my, map[string]any{"skuName": "GP_Standard_D4ds_v5", "storage": map[string]any{"sizeGb": unknown}}, "storage.sizeGb"},
		{"pg unknown vmSize", pg, map[string]any{"vmSize": unknown, "size_gb": 128}, "vmSize"},
		{"pg unknown armSkuName", pg, map[string]any{"armSkuName": unknown, "size_gb": 128}, "armSkuName"},
		{"pg unknown disk_type", pg, map[string]any{"disk_type": unknown, "size_gb": 128}, "disk_type"},
		{"pg unknown diskType", pg, map[string]any{"diskType": unknown, "size_gb": 128}, "diskType"},
		{"my unknown vmSize", my, map[string]any{"vmSize": unknown, "size_gb": 128}, "vmSize"},
		{"my unknown armSkuName", my, map[string]any{"armSkuName": unknown, "size_gb": 128}, "armSkuName"},
		{"my unknown disk_type", my, map[string]any{"disk_type": unknown, "size_gb": 128}, "disk_type"},
		{"my unknown diskType", my, map[string]any{"diskType": unknown, "size_gb": 128}, "diskType"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if _, ok := tc.attributes["location"]; !ok {
				if _, hasReg := tc.attributes["region"]; !hasReg {
					tc.attributes["location"] = "eastus"
				}
			}
			_, err := newFlexCalc(t, rows, nil).EstimateCost(
				context.Background(),
				newEstimateCostRequest(t, tc.resourceType, tc.attributes),
			)
			if status.Code(err) != codes.InvalidArgument ||
				!strings.Contains(err.Error(), tc.wantField+" is not known yet") {
				t.Fatalf("EstimateCost() error = %v, want InvalidArgument naming %s", err, tc.wantField)
			}
		})
	}
}

func TestEstimateCost_FlexServerUnpricedUnknown_StillPrices(t *testing.T) {
	t.Parallel()

	resp, err := newFlexCalc(t, postgresFlexEastUSFixture(), nil).EstimateCost(
		context.Background(),
		newEstimateCostRequest(t, "azure-native:dbforpostgresql:Server", map[string]any{
			"location":                   "eastus",
			"administratorLoginPassword": pulumiUnknownValue,
			"sku":                        map[string]any{"name": "Standard_D4ds_v5", "tier": "GeneralPurpose"},
			"storage":                    map[string]any{"storageSizeGB": 128, "iops": pulumiUnknownValue},
			"highAvailability":           map[string]any{"standbyAvailabilityZone": pulumiUnknownValue},
		}),
	)
	if err != nil {
		t.Fatalf("EstimateCost() error = %v", err)
	}
	want := 0.356*pluginsdk.HoursPerMonth + 0.115*128
	if math.Abs(resp.GetCostMonthly()-want) > 1e-9 {
		t.Fatalf("cost = %v, want %v", resp.GetCostMonthly(), want)
	}
}

func TestFlexServer_HighAvailabilityNotPriced_BillingDetailSaysOneServer(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name string
		mode string
		want bool
	}{
		{"not set", "", true},
		{"unknown", pulumiUnknownValue, true},
		{"disabled", "Disabled", true},
		{"zone redundant", "ZoneRedundant", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			tags := map[string]string{"skuName": "GP_Standard_D4ds_v5", "storageMb": "131072"}
			if tc.mode != "" {
				tags["highAvailability.mode"] = tc.mode
			}
			resp, err := newFlexCalc(t, postgresFlexEastUSFixture(), nil).GetProjectedCost(
				context.Background(),
				&finfocusv1.GetProjectedCostRequest{Resource: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "azure:postgresql/flexibleServer:FlexibleServer",
					Region:       "eastus",
					Tags:         tags,
				}},
			)
			if err != nil {
				t.Fatalf("GetProjectedCost() error = %v", err)
			}
			got := strings.Contains(resp.GetBillingDetail(), "one server, high availability off or not known")
			if got != tc.want {
				t.Fatalf("billing_detail = %q, one-server note = %v, want %v", resp.GetBillingDetail(), got, tc.want)
			}
		})
	}
}

func TestFlexServer_SeriesNameInOtherProducts_NeverSelected(t *testing.T) {
	t.Parallel()

	storage := azureclient.PriceItem{
		CurrencyCode: "USD", RetailPrice: 0.115, ServiceName: postgresServiceName, ProductName: postgresStorageProduct,
		SkuName: "Storage", MeterName: "Storage Data Stored", UnitOfMeasure: "1 GB/Month", Type: "Consumption",
	}
	for _, product := range []string{
		"Azure Database for PostgreSQL Single Server General Purpose Ddsv5 Series Compute",
		"Azure Database for PostgreSQL Flexible Server Ddsv5 Extended Support",
	} {
		t.Run(product, func(t *testing.T) {
			t.Parallel()

			decoy := storage
			decoy.ProductName, decoy.SkuName, decoy.MeterName, decoy.UnitOfMeasure = product, "1 vCore", "vCore", "1 Hour"
			calc := newFlexCalc(t, []azureclient.PriceItem{storage, decoy}, nil)
			_, err := calc.GetProjectedCost(context.Background(), flexSizeRequest("GP_Standard_D4ds_v5"))
			if status.Code(err) != codes.NotFound {
				t.Fatalf("GetProjectedCost() error = %v, want NotFound", err)
			}
		})
	}
}

func TestFlexServer_SignedVersion_ReturnsInvalidArgument(t *testing.T) {
	t.Parallel()

	calc := newFlexCalc(t, postgresFlexEastUSFixture(), nil)
	_, err := calc.GetProjectedCost(context.Background(), flexSizeRequest("GP_Standard_D4ds_v+5"))
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("GetProjectedCost() error = %v, want InvalidArgument", err)
	}
}

func flexSizeRequest(size string) *finfocusv1.GetProjectedCostRequest {
	return &finfocusv1.GetProjectedCostRequest{Resource: &finfocusv1.ResourceDescriptor{
		Provider:     providerAzure,
		ResourceType: "azure:postgresql/flexibleServer:FlexibleServer",
		Region:       "eastus",
		Tags:         map[string]string{"skuName": size, "size_gb": "128"},
	}}
}

func TestFlexServer_NonASCIISize_ReturnsInvalidArgument(t *testing.T) {
	t.Parallel()

	calc := newFlexCalc(t, postgresFlexEastUSFixture(), nil)
	for _, size := range []string{strings.Repeat("\u023A", 11) + "_standard_", "\u212A_Standard_D4ds_v5"} {
		_, err := calc.GetProjectedCost(context.Background(), flexSizeRequest(size))
		if status.Code(err) != codes.InvalidArgument {
			t.Fatalf("GetProjectedCost(%q) error = %v, want InvalidArgument", size, err)
		}
	}
}
