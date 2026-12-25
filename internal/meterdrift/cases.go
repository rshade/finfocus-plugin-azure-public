package meterdrift

import (
	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
)

const (
	providerAzure = "azure"

	regionEastUS        = "eastus"
	regionGlobal        = "Global"
	regionIsraelCentral = "israelcentral"
	regionSwedenCentral = "swedencentral"

	unitOneHour    = "1 Hour"
	unitPerHour    = "1/Hour"
	unitOneGB      = "1 GB"
	unitOneGBMonth = "1 GB/Month"
	unitPerMonth   = "1/Month"
	unitPerDay     = "1/Day"

	skuStandard = "Standard"
	skuBasic    = "Basic"
	skuPremium  = "Premium"
	skuHotLRS   = "Hot LRS"
	skuVCore    = "vCore"
	skuOneVCore = "1 vCore"
	skuStorage  = "Storage"
	skuB1MS     = "B1MS"
	skuRUs      = "RUs"

	tagSizeGB          = "size_gb"
	tagPricingModel    = "pricing_model"
	tagRUPerSecond     = "ru_per_second"
	tagDataProcessedGB = "data_processed_gb"
)

// Cases returns the hand-written table of Azure resource cases and the exact
// retail meters each quote selects. No retail price is stored in this table.
func Cases() []Case {
	var all []Case
	all = append(all, computeCases()...)
	all = append(all, storageCases()...)
	all = append(all, appAndContainerCases()...)
	all = append(all, databaseCases()...)
	all = append(all, networkCases()...)
	all = append(all, redisAndRegistryCases()...)
	all = append(all, aiDeploymentCases()...)
	return all
}

func desc(resourceType, region, sku string, tags map[string]string) *finfocusv1.ResourceDescriptor {
	return &finfocusv1.ResourceDescriptor{
		Provider:     providerAzure,
		ResourceType: resourceType,
		Region:       region,
		Sku:          sku,
		Tags:         tags,
	}
}

func computeCases() []Case {
	const (
		svcVM        = "Virtual Machines"
		prodBS       = "Virtual Machines BS Series"
		prodBSWin    = "Virtual Machines BS Series Windows"
		prodDSv3     = "Virtual Machines DSv3 Series"
		skuB1s       = "B1s"
		skuD2sv3     = "D2s v3"
		skuD2sv3Spot = "D2s v3 Spot"
	)
	return []Case{
		{
			Name:     "vm-linux",
			Resource: desc("compute/VirtualMachine", regionEastUS, "Standard_B1s", nil),
			Meters: []Meter{{
				Region: regionEastUS, Service: svcVM, Product: prodBS,
				SkuName: skuB1s, MeterName: skuB1s, Unit: unitOneHour,
			}},
		},
		{
			Name: "vm-windows",
			Resource: desc(
				"azure:compute/windowsVirtualMachine:WindowsVirtualMachine",
				regionEastUS,
				"Standard_B1s",
				nil,
			),
			Meters: []Meter{{
				Region: regionEastUS, Service: svcVM, Product: prodBSWin,
				SkuName: skuB1s, MeterName: skuB1s, Unit: unitOneHour,
			}},
		},
		{
			Name: "vm-spot",
			Resource: desc(
				"compute/VirtualMachine",
				regionEastUS,
				"Standard_D2s_v3",
				map[string]string{"priority": "Spot"},
			),
			Meters: []Meter{{
				Region: regionEastUS, Service: svcVM, Product: prodDSv3,
				SkuName: skuD2sv3Spot, MeterName: skuD2sv3Spot, Unit: unitOneHour,
			}},
		},
		{
			Name: "vm-windows-spot",
			Resource: desc(
				"azure:compute/windowsVirtualMachine:WindowsVirtualMachine",
				regionEastUS,
				"Standard_D2s_v3",
				map[string]string{"priority": "Spot"},
			),
			Meters: []Meter{{
				Region: regionEastUS, Service: svcVM, Product: prodDSv3 + " Windows",
				SkuName: skuD2sv3Spot, MeterName: skuD2sv3Spot, Unit: unitOneHour,
			}},
		},
		{
			Name: "vmss-linux",
			Resource: desc(
				"azure:compute/linuxVirtualMachineScaleSet:LinuxVirtualMachineScaleSet",
				regionEastUS,
				"Standard_D2s_v3",
				map[string]string{"instances": "2"},
			),
			Meters: []Meter{{
				Region: regionEastUS, Service: svcVM, Product: prodDSv3,
				SkuName: skuD2sv3, MeterName: skuD2sv3, Unit: unitOneHour,
			}},
		},
	}
}

func storageCases() []Case {
	const (
		svcStorage      = "Storage"
		prodPremiumDisk = "Premium SSD Managed Disks"
		prodStdSSDDisk  = "Standard SSD Managed Disks"
		prodStdHDDDisk  = "Standard HDD Managed Disks"
		prodGPv2        = "General Block Blob v2"
		prodLegacyBlob  = "Blob Storage"
		typeDisk        = "storage/ManagedDisk"
		typeBlob        = "storage/BlobStorage"
	)
	size128 := map[string]string{tagSizeGB: "128"}
	size100 := map[string]string{tagSizeGB: "100"}
	return []Case{
		{
			Name:     "managed-disk-premium-ssd-lrs",
			Resource: desc(typeDisk, regionEastUS, "Premium_SSD_LRS", size128),
			Meters: []Meter{{
				Region: regionEastUS, Service: svcStorage, Product: prodPremiumDisk,
				SkuName: "P10 LRS", MeterName: "P10 LRS Disk", Unit: unitPerMonth,
			}},
		},
		{
			Name:     "managed-disk-premium-ssd-zrs",
			Resource: desc(typeDisk, regionEastUS, "Premium_ZRS", size128),
			Meters: []Meter{{
				Region: regionEastUS, Service: svcStorage, Product: prodPremiumDisk,
				SkuName: "P10 ZRS", MeterName: "P10 ZRS Disk", Unit: unitPerMonth,
			}},
		},
		{
			Name:     "managed-disk-standard-ssd-lrs",
			Resource: desc(typeDisk, regionEastUS, "StandardSSD_LRS", size128),
			Meters: []Meter{{
				Region: regionEastUS, Service: svcStorage, Product: prodStdSSDDisk,
				SkuName: "E10 LRS", MeterName: "E10 LRS Disk", Unit: unitPerMonth,
			}},
		},
		{
			Name:     "managed-disk-standard-ssd-zrs",
			Resource: desc(typeDisk, regionEastUS, "StandardSSD_ZRS", size128),
			Meters: []Meter{{
				Region: regionEastUS, Service: svcStorage, Product: prodStdSSDDisk,
				SkuName: "E10 ZRS", MeterName: "E10 ZRS Disk", Unit: unitPerMonth,
			}},
		},
		{
			Name:     "managed-disk-standard-hdd-lrs",
			Resource: desc(typeDisk, regionEastUS, "Standard_LRS", size128),
			Meters: []Meter{{
				Region: regionEastUS, Service: svcStorage, Product: prodStdHDDDisk,
				SkuName: "S10 LRS", MeterName: "S10 LRS Disk", Unit: unitPerMonth,
			}},
		},
		{
			Name:     "storage-account-hot-lrs",
			Resource: desc("storage/StorageAccount", regionEastUS, skuHotLRS, size100),
			Meters: []Meter{{
				Region: regionEastUS, Service: svcStorage, Product: prodGPv2,
				SkuName: skuHotLRS, MeterName: "Hot LRS Data Stored", Unit: unitOneGBMonth,
			}},
		},
		{
			Name:     "blob-storage-hot-zrs",
			Resource: desc(typeBlob, regionEastUS, "Hot ZRS", size100),
			Meters: []Meter{{
				Region: regionEastUS, Service: svcStorage, Product: prodGPv2,
				SkuName: "Hot ZRS", MeterName: "Hot ZRS Data Stored", Unit: unitOneGBMonth,
			}},
		},
		{
			Name:     "blob-storage-legacy-fallback",
			Resource: desc(typeBlob, regionIsraelCentral, "Hot GRS", size100),
			Meters: []Meter{{
				Region: regionIsraelCentral, Service: svcStorage, Product: prodLegacyBlob,
				SkuName: "Hot GRS", MeterName: "Hot GRS Data Stored", Unit: unitOneGBMonth,
			}},
		},
	}
}

func appAndContainerCases() []Case {
	const (
		svcAppService = "Azure App Service"
		svcFunctions  = "Functions"
		svcAKS        = "Azure Kubernetes Service"
		typePlan      = "web/AppServicePlan"
		typeFunc      = "web/FunctionApp"
		typeAKS       = "containerservice/KubernetesCluster"
		skuP1v3       = "P1 v3"
		meterP1v3App  = "P1 v3 App"
		meterAKSSLA   = "Standard Uptime SLA"
	)
	return []Case{
		{
			Name:     "app-service-linux",
			Resource: desc(typePlan, regionEastUS, "P1v3", nil),
			Meters: []Meter{{
				Region: regionEastUS, Service: svcAppService,
				Product: "Azure App Service Premium v3 Plan - Linux",
				SkuName: skuP1v3, MeterName: meterP1v3App, Unit: unitOneHour,
			}},
		},
		{
			Name:     "app-service-windows",
			Resource: desc(typePlan, regionEastUS, "P1v3", map[string]string{"os": "Windows"}),
			Meters: []Meter{{
				Region: regionEastUS, Service: svcAppService,
				Product: "Azure App Service Premium v3 Plan",
				SkuName: skuP1v3, MeterName: meterP1v3App, Unit: unitOneHour,
			}},
		},
		{
			Name: "functions-consumption",
			Resource: desc(typeFunc, regionEastUS, "Y1", map[string]string{
				"executions": "3000000",
				"gb_seconds": "600000",
			}),
			Meters: []Meter{
				{
					Region: regionEastUS, Service: svcFunctions, Product: svcFunctions,
					SkuName: skuStandard, MeterName: "Standard Total Executions", Unit: "10",
				},
				{
					Region: regionEastUS, Service: svcFunctions, Product: svcFunctions,
					SkuName: skuStandard, MeterName: "Standard Execution Time", Unit: "1 GB Second",
				},
			},
		},
		{
			Name: "functions-premium",
			Resource: desc(typeFunc, regionEastUS, "", map[string]string{
				tagPricingModel: "premium",
				"vcpu_count":    "1",
				"memory_gib":    "3.5",
			}),
			Meters: []Meter{
				{
					Region: regionEastUS, Service: svcFunctions, Product: "Premium Functions",
					SkuName: skuPremium, MeterName: "Premium vCPU Duration", Unit: unitOneHour,
				},
				{
					Region: regionEastUS, Service: svcFunctions, Product: "Premium Functions",
					SkuName: skuPremium, MeterName: "Premium Memory Duration", Unit: "1 GiB Hour",
				},
			},
		},
		{
			Name:     "aks-standard",
			Resource: desc(typeAKS, regionEastUS, skuStandard, nil),
			Meters: []Meter{{
				Region: regionEastUS, Service: svcAKS, Product: svcAKS,
				SkuName: skuStandard, MeterName: meterAKSSLA, Unit: unitOneHour,
			}},
		},
		{
			Name:     "aks-lts",
			Resource: desc(typeAKS, regionEastUS, skuPremium, nil),
			Meters: []Meter{{
				Region: regionEastUS, Service: svcAKS, Product: svcAKS,
				SkuName: skuStandard, MeterName: "Standard Long Term Support", Unit: unitOneHour,
			}},
		},
		{
			Name: "aks-node-pool",
			Resource: desc(typeAKS, regionEastUS, skuStandard, map[string]string{
				"node_pool_1_name":  "system",
				"node_pool_1_sku":   "Standard_D2s_v3",
				"node_pool_1_count": "2",
			}),
			Meters: []Meter{
				{
					Region: regionEastUS, Service: svcAKS, Product: svcAKS,
					SkuName: skuStandard, MeterName: meterAKSSLA, Unit: unitOneHour,
				},
				{
					Region: regionEastUS, Service: "Virtual Machines", Product: "Virtual Machines DSv3 Series",
					SkuName: "D2s v3", MeterName: "D2s v3", Unit: unitOneHour,
				},
			},
		},
	}
}

func databaseCases() []Case {
	var all []Case
	all = append(all, sqlCases()...)
	all = append(all, cosmosCases()...)
	all = append(all, flexibleServerCases()...)
	return all
}

func sqlCases() []Case {
	const (
		svcSQL         = "SQL Database"
		prodSQLCompute = "SQL Database Single/Elastic Pool General Purpose - Compute Gen5"
		prodSQLStorage = "SQL Database Single/Elastic Pool General Purpose - Storage"
		prodSQLLicense = "SQL Database Single/Elastic Pool General Purpose - SQL License"
		typeSQL        = "sql/Database"
	)
	sqlCompute := Meter{
		Region: regionEastUS, Service: svcSQL, Product: prodSQLCompute,
		SkuName: "2 vCore", MeterName: skuVCore, Unit: unitOneHour,
	}
	sqlLicense := Meter{
		Region: regionGlobal, Service: svcSQL, Product: prodSQLLicense,
		SkuName: skuVCore, MeterName: skuVCore, Unit: unitOneHour,
	}
	return []Case{
		{
			Name:     "sql-gp-gen5",
			Resource: desc(typeSQL, regionEastUS, "GP_Gen5_2", map[string]string{tagSizeGB: "100"}),
			Meters: []Meter{
				sqlCompute,
				{
					Region: regionEastUS, Service: svcSQL, Product: prodSQLStorage,
					SkuName: "General Purpose", MeterName: "General Purpose Data Stored", Unit: unitOneGBMonth,
				},
				sqlLicense,
			},
		},
		{
			Name: "sql-gp-gen5-zone-redundant",
			Resource: desc(typeSQL, regionEastUS, "GP_Gen5_2", map[string]string{
				tagSizeGB:        "100",
				"zone_redundant": "true",
			}),
			Meters: []Meter{
				sqlCompute,
				{
					Region: regionEastUS, Service: svcSQL, Product: prodSQLCompute,
					SkuName: "2 vCore Zone Redundancy", MeterName: "Zone Redundancy vCore", Unit: unitOneHour,
				},
				{
					Region: regionEastUS, Service: svcSQL, Product: prodSQLStorage,
					SkuName:   "General Purpose Zone Redundancy",
					MeterName: "General Purpose Zone Redundancy Data Stored",
					Unit:      unitOneGBMonth,
				},
				sqlLicense,
			},
		},
	}
}

func cosmosCases() []Case {
	const (
		svcCosmos       = "Azure Cosmos DB"
		typeCosmos      = "cosmosdb/Account"
		meterDataStored = "Data Stored"
	)
	cosmosDataStored := Meter{
		Region: regionEastUS, Service: svcCosmos, Product: svcCosmos,
		SkuName: skuRUs, MeterName: meterDataStored, Unit: unitOneGBMonth,
	}
	return []Case{
		{
			Name: "cosmosdb-provisioned",
			Resource: desc(typeCosmos, regionEastUS, "", map[string]string{
				tagRUPerSecond: "400",
				tagSizeGB:      "10",
			}),
			Meters: []Meter{
				{
					Region: regionEastUS, Service: svcCosmos, Product: svcCosmos,
					SkuName: skuRUs, MeterName: "100 RU/s", Unit: unitPerHour,
				},
				cosmosDataStored,
			},
		},
		{
			Name: "cosmosdb-multi-master",
			Resource: desc(typeCosmos, regionEastUS, "", map[string]string{
				tagRUPerSecond: "400",
				tagSizeGB:      "10",
				"multi_master": "true",
			}),
			Meters: []Meter{
				{
					Region: regionEastUS, Service: svcCosmos, Product: svcCosmos,
					SkuName: "mRUs", MeterName: "100 Multi-master RU/s", Unit: unitPerHour,
				},
				{
					Region: regionEastUS, Service: svcCosmos, Product: svcCosmos,
					SkuName: "mRUs", MeterName: meterDataStored, Unit: unitOneGBMonth,
				},
			},
		},
		{
			Name: "cosmosdb-serverless",
			Resource: desc(typeCosmos, regionEastUS, "", map[string]string{
				tagPricingModel: "serverless",
				"request_units": "1000000",
			}),
			Meters: []Meter{{
				Region: regionEastUS, Service: svcCosmos, Product: "Azure Cosmos DB serverless",
				SkuName: skuRUs, MeterName: "1M RUs", Unit: "1M",
			}},
		},
		{
			Name: "cosmosdb-autoscale",
			Resource: desc(typeCosmos, regionEastUS, "", map[string]string{
				tagPricingModel: "autoscale",
				tagRUPerSecond:  "4000",
				tagSizeGB:       "10",
			}),
			Meters: []Meter{
				{
					Region: regionEastUS, Service: svcCosmos, Product: "Azure Cosmos DB autoscale",
					SkuName: "AP1", MeterName: "AP1 100 RUs", Unit: unitPerHour,
				},
				cosmosDataStored,
			},
		},
	}
}

func flexibleServerCases() []Case {
	const (
		svcPG          = "Azure Database for PostgreSQL"
		svcMySQL       = "Azure Database for MySQL"
		typePG         = "database/PostgreSQLFlexibleServer"
		typeMySQL      = "database/MySQLFlexibleServer"
		meterFlexStore = "Storage Data Stored"
	)
	pgStorage := Meter{
		Region: regionEastUS, Service: svcPG,
		Product: "Azure Database for PostgreSQL Flex Server Storage",
		SkuName: skuStorage, MeterName: meterFlexStore, Unit: unitOneGBMonth,
	}
	mysqlStorage := Meter{
		Region: regionEastUS, Service: svcMySQL,
		Product: "Azure Database for MySQL Flexible Server Storage",
		SkuName: skuStorage, MeterName: meterFlexStore, Unit: unitOneGBMonth,
	}
	size128 := map[string]string{tagSizeGB: "128"}
	size32 := map[string]string{tagSizeGB: "32"}
	return []Case{
		{
			Name:     "postgresql-flex-whole-size",
			Resource: desc(typePG, regionEastUS, "GP_Standard_D4ds_v5", size128),
			Meters: []Meter{
				{
					Region: regionEastUS, Service: svcPG,
					Product: "Azure Database for PostgreSQL Flexible Server General Purpose Ddsv5 Series Compute",
					SkuName: "4 vCore", MeterName: skuVCore, Unit: unitOneHour,
				},
				pgStorage,
			},
		},
		{
			Name:     "postgresql-flex-per-vcore",
			Resource: desc(typePG, regionEastUS, "GP_Standard_D4ds_v6", size128),
			Meters: []Meter{
				{
					Region: regionEastUS, Service: svcPG,
					Product: "Azure Database for PostgreSQL Flexible Server General Purpose Ddsv6 Series Compute",
					SkuName: skuOneVCore, MeterName: skuOneVCore, Unit: unitOneHour,
				},
				pgStorage,
			},
		},
		{
			Name:     "postgresql-flex-burstable",
			Resource: desc(typePG, regionEastUS, "B_Standard_B1ms", size32),
			Meters: []Meter{
				{
					Region: regionEastUS, Service: svcPG,
					Product: "Azure Database for PostgreSQL Flexible Server Burstable BS Series Compute",
					SkuName: skuB1MS, MeterName: skuB1MS, Unit: unitOneHour,
				},
				pgStorage,
			},
		},
		{
			Name:     "mysql-flex-whole-size",
			Resource: desc(typeMySQL, regionEastUS, "MO_Standard_E4ds_v5", size128),
			Meters: []Meter{
				{
					Region: regionEastUS, Service: svcMySQL,
					Product: "Azure Database for MySQL Flexible Server Memory Optimized Edsv5 Series Compute",
					SkuName: "Standard_E4d_v5", MeterName: "4 vCore", Unit: unitOneHour,
				},
				mysqlStorage,
			},
		},
		{
			Name:     "mysql-flex-per-vcore",
			Resource: desc(typeMySQL, regionEastUS, "GP_Standard_D4ds_v5", size128),
			Meters: []Meter{
				{
					Region: regionEastUS, Service: svcMySQL,
					Product: "Azure Database for MySQL Flexible Server General Purpose Ddsv5 Series Compute",
					SkuName: skuOneVCore, MeterName: skuOneVCore, Unit: unitOneHour,
				},
				mysqlStorage,
			},
		},
		{
			Name:     "mysql-flex-burstable",
			Resource: desc(typeMySQL, regionEastUS, "B_Standard_B1ms", size32),
			Meters: []Meter{
				{
					Region: regionEastUS, Service: svcMySQL,
					Product: "Azure Database for MySQL Flexible Server Burstable BS Series Compute",
					SkuName: skuB1MS, MeterName: skuB1MS, Unit: unitOneHour,
				},
				mysqlStorage,
			},
		},
	}
}

func networkCases() []Case {
	var all []Case
	all = append(all, loadBalancerAndNATCases()...)
	all = append(all, publicIPAndAppGatewayCases()...)
	all = append(all, firewallAndBastionCases()...)
	all = append(all, vpnGatewayCases()...)
	return all
}

func loadBalancerAndNATCases() []Case {
	const (
		svcLB  = "Load Balancer"
		svcNAT = "NAT Gateway"
	)
	return []Case{
		{
			Name: "load-balancer-standard",
			Resource: desc("network/LoadBalancer", regionEastUS, skuStandard, map[string]string{
				"rule_count":       "8",
				tagDataProcessedGB: "100",
			}),
			Meters: []Meter{
				{
					Region: regionGlobal, Service: svcLB, Product: svcLB,
					SkuName: skuStandard, MeterName: "Standard Included LB Rules and Outbound Rules", Unit: unitOneHour,
				},
				{
					Region: regionGlobal, Service: svcLB, Product: svcLB,
					SkuName: skuStandard, MeterName: "Standard Overage LB Rules and Outbound Rules", Unit: unitPerHour,
				},
				{
					Region: regionGlobal, Service: svcLB, Product: svcLB,
					SkuName: skuStandard, MeterName: "Standard Data Processed", Unit: unitOneGB,
				},
			},
		},
		{
			Name: "nat-gateway-standard",
			Resource: desc("network/NatGateway", regionEastUS, skuStandard, map[string]string{
				tagDataProcessedGB: "100",
			}),
			Meters: []Meter{
				{
					Region: regionGlobal, Service: svcNAT, Product: svcNAT,
					SkuName: skuStandard, MeterName: "Standard Gateway", Unit: unitOneHour,
				},
				{
					Region: regionGlobal, Service: svcNAT, Product: svcNAT,
					SkuName: skuStandard, MeterName: "Standard Data Processed", Unit: unitOneGB,
				},
			},
		},
	}
}

func publicIPAndAppGatewayCases() []Case {
	const (
		svcVNet    = "Virtual Network"
		prodIP     = "IP Addresses"
		svcAppGW   = "Application Gateway"
		typeIP     = "network/PublicIPAddress"
		typeAppGW  = "network/ApplicationGateway"
		meterFixed = "Standard Fixed Cost"
		meterCU    = "Standard Capacity Units"
	)
	cap2 := map[string]string{"sku.capacity": "2"}
	return []Case{
		{
			Name:     "public-ip-standard-regional",
			Resource: desc(typeIP, regionEastUS, skuStandard, nil),
			Meters: []Meter{{
				Region: regionEastUS, Service: svcVNet, Product: prodIP,
				SkuName: skuStandard, MeterName: "Standard IPv4 Static Public IP", Unit: unitOneHour,
			}},
		},
		{
			Name:     "public-ip-standard-global",
			Resource: desc(typeIP, regionEastUS, skuStandard, map[string]string{"sku.tier": regionGlobal}),
			Meters: []Meter{{
				Region: regionEastUS, Service: svcVNet, Product: prodIP,
				SkuName: regionGlobal, MeterName: "Global IPv4 Static Public IP", Unit: unitOneHour,
			}},
		},
		{
			Name:     "public-ip-basic-static",
			Resource: desc(typeIP, regionEastUS, skuBasic, map[string]string{"allocationMethod": "Static"}),
			Meters: []Meter{{
				Region: regionEastUS, Service: svcVNet, Product: prodIP,
				SkuName: skuBasic, MeterName: "Basic IPv4 Static Public IP", Unit: unitOneHour,
			}},
		},
		{
			Name:     "public-ip-basic-dynamic",
			Resource: desc(typeIP, regionEastUS, skuBasic, map[string]string{"allocationMethod": "Dynamic"}),
			Meters: []Meter{{
				Region: regionEastUS, Service: svcVNet, Product: prodIP,
				SkuName: skuBasic, MeterName: "Basic IPv4 Dynamic Public IP", Unit: unitOneHour,
			}},
		},
		{
			Name:     "app-gateway-standard-v2",
			Resource: desc(typeAppGW, regionEastUS, "Standard_v2", cap2),
			Meters: []Meter{
				{
					Region: regionEastUS, Service: svcAppGW, Product: "Application Gateway Standard v2",
					SkuName: skuStandard, MeterName: meterFixed, Unit: unitPerHour,
				},
				{
					Region: regionEastUS, Service: svcAppGW, Product: "Application Gateway Standard v2",
					SkuName: skuStandard, MeterName: meterCU, Unit: unitPerHour,
				},
			},
		},
		{
			Name:     "app-gateway-waf-v2",
			Resource: desc(typeAppGW, regionEastUS, "WAF_v2", cap2),
			Meters: []Meter{
				{
					Region: regionEastUS, Service: svcAppGW, Product: "Application Gateway WAF v2",
					SkuName: skuStandard, MeterName: meterFixed, Unit: unitPerHour,
				},
				{
					Region: regionEastUS, Service: svcAppGW, Product: "Application Gateway WAF v2",
					SkuName: skuStandard, MeterName: meterCU, Unit: unitPerHour,
				},
			},
		},
		{
			Name:     "app-gateway-basic",
			Resource: desc(typeAppGW, regionEastUS, skuBasic, cap2),
			Meters: []Meter{
				{
					Region: regionEastUS, Service: svcAppGW, Product: "Application Gateway Basic v2",
					SkuName: skuBasic, MeterName: "Basic Fixed Cost", Unit: unitPerHour,
				},
				{
					Region: regionEastUS, Service: svcAppGW, Product: "Application Gateway Basic v2",
					SkuName: skuBasic, MeterName: "Basic Capacity Units", Unit: unitPerHour,
				},
			},
		},
	}
}

func firewallAndBastionCases() []Case {
	const (
		svcFW      = "Azure Firewall"
		svcBastion = "Azure Bastion"
		typeFW     = "network/AzureFirewall"
		typeBast   = "network/BastionHost"
	)
	fwCase := func(name, placement, tier, retailSKU string) Case {
		return Case{
			Name: name,
			Resource: desc(typeFW, regionEastUS, "", map[string]string{
				"skuName":          placement,
				"skuTier":          tier,
				tagDataProcessedGB: "100",
			}),
			Meters: []Meter{
				{
					Region: regionEastUS, Service: svcFW, Product: svcFW,
					SkuName: retailSKU, MeterName: retailSKU + " Deployment", Unit: unitOneHour,
				},
				{
					Region: regionEastUS, Service: svcFW, Product: svcFW,
					SkuName: retailSKU, MeterName: retailSKU + " Data Processed", Unit: unitOneGB,
				},
			},
		}
	}
	return []Case{
		fwCase("firewall-basic-vnet", "AZFW_VNet", skuBasic, skuBasic),
		fwCase("firewall-standard-vnet", "AZFW_VNet", skuStandard, skuStandard),
		fwCase("firewall-premium-vnet", "AZFW_VNet", skuPremium, skuPremium),
		fwCase("firewall-basic-hub", "AZFW_Hub", skuBasic, "Basic Secured Virtual Hub"),
		fwCase("firewall-standard-hub", "AZFW_Hub", skuStandard, "Standard Secure Virtual Hub"),
		fwCase("firewall-premium-hub", "AZFW_Hub", skuPremium, "Premium Secured Virtual Hub"),
		{
			Name:     "bastion-basic",
			Resource: desc(typeBast, regionEastUS, skuBasic, nil),
			Meters: []Meter{{
				Region: regionEastUS, Service: svcBastion, Product: svcBastion,
				SkuName: skuBasic, MeterName: "Basic Gateway", Unit: unitOneHour,
			}},
		},
		{
			Name:     "bastion-standard",
			Resource: desc(typeBast, regionEastUS, skuStandard, map[string]string{"scaleUnits": "3"}),
			Meters: []Meter{
				{
					Region: regionEastUS, Service: svcBastion, Product: svcBastion,
					SkuName: skuStandard, MeterName: "Standard Gateway", Unit: unitOneHour,
				},
				{
					Region: regionEastUS, Service: svcBastion, Product: svcBastion,
					SkuName: skuStandard, MeterName: "Standard Additional Gateway", Unit: unitOneHour,
				},
			},
		},
		{
			Name:     "bastion-premium",
			Resource: desc(typeBast, regionEastUS, skuPremium, map[string]string{"scaleUnits": "3"}),
			Meters: []Meter{
				{
					Region: regionEastUS, Service: svcBastion, Product: svcBastion,
					SkuName: skuPremium, MeterName: "Premium Gateway", Unit: unitOneHour,
				},
				{
					Region: regionEastUS, Service: svcBastion, Product: svcBastion,
					SkuName: skuPremium, MeterName: "Premium Additional Gateway", Unit: unitOneHour,
				},
			},
		},
	}
}

func vpnGatewayCases() []Case {
	const (
		svcVPN  = "VPN Gateway"
		typeVPN = "network/VirtualNetworkGateway"
	)
	skus := []struct {
		name  string
		sku   string
		meter string
	}{
		{"vpn-gateway-basic", skuBasic, "Basic Gateway"},
		{"vpn-gateway-vpngw1", "VpnGw1", "VpnGw1"},
		{"vpn-gateway-vpngw2", "VpnGw2", "VpnGw2"},
		{"vpn-gateway-vpngw3", "VpnGw3", "VpnGw3"},
		{"vpn-gateway-vpngw4", "VpnGw4", "VpnGw4"},
		{"vpn-gateway-vpngw5", "VpnGw5", "VpnGw5"},
		{"vpn-gateway-vpngw1az", "VpnGw1AZ", "VpnGw1AZ"},
		{"vpn-gateway-vpngw2az", "VpnGw2AZ", "VpnGw2AZ"},
		{"vpn-gateway-vpngw3az", "VpnGw3AZ", "VpnGw3AZ"},
		{"vpn-gateway-vpngw4az", "VpnGw4AZ", "VpnGw4AZ"},
		{"vpn-gateway-vpngw5az", "VpnGw5AZ", "VpnGw5AZ"},
	}
	cases := make([]Case, 0, len(skus))
	for _, s := range skus {
		cases = append(cases, Case{
			Name:     s.name,
			Resource: desc(typeVPN, regionEastUS, s.sku, nil),
			Meters: []Meter{{
				Region: regionEastUS, Service: svcVPN, Product: svcVPN,
				SkuName: s.sku, MeterName: s.meter, Unit: unitOneHour,
			}},
		})
	}
	return cases
}

func redisAndRegistryCases() []Case {
	const (
		svcRedis   = "Redis Cache"
		svcACR     = "Container Registry"
		typeRedis  = "cache/Redis"
		typeMRedis = "cache/ManagedRedis"
		typeACR    = "containerregistry/Registry"
	)
	acrCase := func(name, tier, sizeGB string) Case {
		return Case{
			Name:     name,
			Resource: desc(typeACR, regionEastUS, tier, map[string]string{tagSizeGB: sizeGB}),
			Meters: []Meter{
				{
					Region: regionEastUS, Service: svcACR, Product: svcACR,
					SkuName: tier, MeterName: tier + " Registry Unit", Unit: unitPerDay,
				},
				{
					Region: regionEastUS, Service: svcACR, Product: svcACR,
					SkuName: tier, MeterName: "Data Stored", Unit: unitOneGBMonth,
				},
			},
		}
	}
	return []Case{
		{
			Name:     "redis-basic",
			Resource: desc(typeRedis, regionEastUS, "Basic_C1", nil),
			Meters: []Meter{{
				Region: regionEastUS, Service: svcRedis, Product: "Azure Redis Cache Basic",
				SkuName: "C1", MeterName: "C1 Cache", Unit: unitOneHour,
			}},
		},
		{
			Name:     "redis-standard",
			Resource: desc(typeRedis, regionEastUS, "Standard_C1", nil),
			Meters: []Meter{{
				Region: regionEastUS, Service: svcRedis, Product: "Azure Redis Cache Standard",
				SkuName: "C1", MeterName: "C1 Cache", Unit: unitOneHour,
			}},
		},
		{
			Name:     "redis-premium-extra-replica",
			Resource: desc(typeRedis, regionEastUS, "Premium_P1", map[string]string{"replicasPerPrimary": "2"}),
			Meters: []Meter{
				{
					Region: regionEastUS, Service: svcRedis, Product: "Azure Redis Cache Premium",
					SkuName: "P1", MeterName: "P1 Cache", Unit: unitOneHour,
				},
				{
					Region: regionEastUS, Service: svcRedis, Product: "Azure Redis Cache Premium",
					SkuName: "P1", MeterName: "P1 Cache Instance", Unit: unitOneHour,
				},
			},
		},
		{
			Name:     "managed-redis-balanced",
			Resource: desc(typeMRedis, regionEastUS, "Balanced_B10", nil),
			Meters: []Meter{{
				Region: regionEastUS, Service: svcRedis, Product: "Azure Managed Redis - Balanced",
				SkuName: "B10", MeterName: "B10 Cache Instance", Unit: unitOneHour,
			}},
		},
		{
			Name:     "managed-redis-memory",
			Resource: desc(typeMRedis, regionEastUS, "MemoryOptimized_M10", nil),
			Meters: []Meter{{
				Region: regionEastUS, Service: svcRedis, Product: "Azure Managed Redis - Memory Optimized",
				SkuName: "M10", MeterName: "M10 Cache Instance", Unit: unitOneHour,
			}},
		},
		{
			Name:     "managed-redis-compute",
			Resource: desc(typeMRedis, regionEastUS, "ComputeOptimized_X10", nil),
			Meters: []Meter{{
				Region: regionEastUS, Service: svcRedis, Product: "Azure Managed Redis - Compute Optimized",
				SkuName: "X10", MeterName: "X10 Cache Instance", Unit: unitOneHour,
			}},
		},
		{
			Name:     "managed-redis-flash",
			Resource: desc(typeMRedis, regionEastUS, "FlashOptimized_A250", nil),
			Meters: []Meter{{
				Region: regionEastUS, Service: svcRedis, Product: "Azure Managed Redis - Flash Optimized",
				SkuName: "A250", MeterName: "A250 Cache Instance", Unit: unitOneHour,
			}},
		},
		acrCase("acr-basic", skuBasic, "20"),
		acrCase("acr-standard", skuStandard, "150"),
		acrCase("acr-premium", skuPremium, "600"),
	}
}

func aiDeploymentCases() []Case {
	const (
		typeAI       = "cognitiveservices/Deployment"
		skuGlobal    = "Provisioned Managed Global"
		skuDataZone  = "Provisioned Managed Data Zone"
		skuRegional  = "Provisioned Managed Regional"
		meterGlobal  = "Provisioned Managed Global Unit"
		meterDZ      = "Provisioned Managed Data Zone Unit"
		meterReg     = "Provisioned Managed Regional Unit"
		typeGlobal   = "GlobalProvisionedManaged"
		typeDataZone = "DataZoneProvisionedManaged"
		typeRegional = "ProvisionedManaged"
		prodOpenAI   = "Azure OpenAI"
	)
	aiCase := func(name, region, depType, capacity, format, modelName, product, retailSKU, meter string) Case {
		return Case{
			Name: name,
			Resource: desc(typeAI, region, "", map[string]string{
				"sku.name":     depType,
				"sku.capacity": capacity,
				"model.format": format,
				"model.name":   modelName,
			}),
			Meters: []Meter{{
				Region: region, Service: serviceFoundryModels, Product: product,
				SkuName: retailSKU, MeterName: meter, Unit: unitPerHour,
			}},
		}
	}
	return []Case{
		aiCase("ai-deployment-openai-global", "", typeGlobal, "50", "OpenAI", "gpt-4o",
			prodOpenAI, skuGlobal, meterGlobal),
		aiCase("ai-deployment-openai-datazone", regionEastUS, typeDataZone, "50", "OpenAI", "gpt-4o",
			prodOpenAI, skuDataZone, meterDZ),
		aiCase("ai-deployment-openai-regional", regionEastUS, typeRegional, "15", "OpenAI", "gpt-4o",
			prodOpenAI, skuRegional, meterReg),
		aiCase("ai-deployment-deepseek-datazone", regionSwedenCentral, typeDataZone, "100", "DeepSeek", "DeepSeek-R1",
			"Azure Deepseek Models", skuDataZone, meterDZ),
		aiCase("ai-deployment-meta-global", "", typeGlobal, "50", "Meta", "Meta-Llama-3.3-70B-Instruct",
			"Azure Llama Models", skuGlobal, meterGlobal),
		aiCase("ai-deployment-mistral-global", "", typeGlobal, "50", "Mistral AI", "Mistral-Large-2411",
			"Azure Mistral Models", skuGlobal, meterGlobal),
		aiCase("ai-deployment-xai-global", "", typeGlobal, "50", "xAI", "grok-3",
			"Azure Grok Models", skuGlobal, meterGlobal),
		aiCase("ai-deployment-microsoft-mai-global", "", typeGlobal, "50", "Microsoft", "MAI-DS-R1",
			"MAI Models", skuGlobal, meterGlobal),
	}
}
