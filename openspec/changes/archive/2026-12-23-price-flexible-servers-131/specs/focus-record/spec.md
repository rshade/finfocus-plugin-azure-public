## MODIFIED Requirements

### Requirement: Service name and category follow the Microsoft mapping

`ServiceName`, category, and subcategory SHALL follow finops-toolkit Services.csv by resource
type: virtual machines and managed disks are `Virtual Machines` / Compute / `Virtual Machines`;
scale sets are `Virtual Machine Scale Sets` / Compute / `Virtual Machines`; storage accounts and
blob storage are `Storage Accounts` / Storage / `Storage Platforms`; Function Apps on Consumption
are `Functions` / Compute / `Serverless Compute`; AKS is `Azure Kubernetes Service` / Compute /
`Containers`; SQL is `Azure SQL Database` / Database / `Relational Databases`; PostgreSQL
Flexible Server is `Azure DB for PostgreSQL` / Database / `Relational Databases`; MySQL Flexible
Server is `Azure DB for MySQL` / Database / `Relational Databases`; Cosmos DB is
`Cosmos DB` / Database / `NoSQL Databases`; Load Balancer is `Load Balancer` / Network /
`Application Networking`; NAT Gateway is `Azure NAT Gateway` / Network / `Network Connectivity`;
Public IP and VPN Gateway are `Virtual Network` / Network / `Network Infrastructure`; Application
Gateway is `Application Gateway` / Network / `Application Networking`; Azure Firewall is
`Azure Firewall` / Network / `Network Security`; Azure Bastion is `Azure Bastion` / Network /
`Network Security`. A native
`azure-native:web:WebApp` SHALL be a Function App only with
`kind=FunctionApp`; without it, and for an unknown type, the builder SHALL return an error naming
the type and SHALL NOT default to Other. Every billable supported type's record SHALL pass aggregate FOCUS
validation with a non-empty subcategory. Zero-cost resource types SHALL NOT build a FOCUS record
(`focus_record` stays nil even when a billing account id is set), because Azure bills no charge
line for them, and `GetActualCost` SHALL NOT log the FOCUS validation warning for them.

#### Scenario: Managed disk

- **WHEN** a record is built for `storage/ManagedDisk`
- **THEN** the service is `Virtual Machines` in category Compute

#### Scenario: Unknown type

- **WHEN** a record is built for `compute/VirtualMachineScaleSet`
- **THEN** the builder returns an error naming that type

Tested by: TestFocusServiceClass_EverySupportedType_MatchesMicrosoftMapping, TestFocusServiceCategory, TestFocusNativeFunctionWebApp, TestFocusUnknownType, TestBuildFocusRecord_EverySupportedType_PassesAggregateValidation, TestZeroCostGetActualCost_WindowsAndFocus_LogsNoWarningAndHandlesZeroHours
