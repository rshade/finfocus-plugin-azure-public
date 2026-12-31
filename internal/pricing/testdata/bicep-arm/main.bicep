resource vm 'Microsoft.Compute/virtualMachines@2024-07-01' = {
  name: 'vm'
  location: 'westeurope'
  properties: { hardwareProfile: { vmSize: 'Standard_B2s' } }
}
resource vmss 'Microsoft.Compute/virtualMachineScaleSets@2024-07-01' = {
  name: 'vmss'
  location: 'westeurope'
  sku: { name: 'Standard_D2s_v5', capacity: 2 }
}
resource disk 'Microsoft.Compute/disks@2024-03-02' = {
  name: 'disk'
  location: 'westeurope'
  sku: { name: 'Premium_LRS' }
  properties: { diskSizeGB: 256 }
}
resource storage 'Microsoft.Storage/storageAccounts@2023-05-01' = {
  name: 'stacct'
  location: 'westeurope'
  kind: 'StorageV2'
  sku: { name: 'Standard_LRS' }
}
resource plan 'Microsoft.Web/serverfarms@2023-12-01' = {
  name: 'plan'
  location: 'westeurope'
  sku: { name: 'P1v3', capacity: 1 }
}
resource fn 'Microsoft.Web/sites@2023-12-01' = {
  name: 'fn'
  location: 'westeurope'
  kind: 'functionapp,linux'
}
resource aks 'Microsoft.ContainerService/managedClusters@2024-09-01' = {
  name: 'aks'
  location: 'westeurope'
  sku: { name: 'Base', tier: 'Standard' }
  properties: {
    agentPoolProfiles: [
      { name: 'system', count: 3, vmSize: 'Standard_D4s_v5' }
    ]
  }
}
resource acr 'Microsoft.ContainerRegistry/registries@2023-07-01' = {
  name: 'acr'
  location: 'westeurope'
  sku: { name: 'Premium' }
}
resource sqldb 'Microsoft.Sql/servers/databases@2023-08-01-preview' = {
  name: 'srv/db'
  location: 'westeurope'
  sku: { name: 'GP_Gen5', capacity: 2 }
}
resource pg 'Microsoft.DBforPostgreSQL/flexibleServers@2024-08-01' = {
  name: 'pg'
  location: 'westeurope'
  sku: { name: 'Standard_D4s_v3', tier: 'GeneralPurpose' }
  properties: { storage: { storageSizeGB: 256 } }
}
resource mysql 'Microsoft.DBforMySQL/flexibleServers@2023-12-30' = {
  name: 'mysql'
  location: 'westeurope'
  sku: { name: 'Standard_D4ds_v5', tier: 'GeneralPurpose' }
  properties: { storage: { storageSizeGB: 256 } }
}
resource cosmos 'Microsoft.DocumentDB/databaseAccounts@2024-05-15' = {
  name: 'cosmos'
  location: 'westeurope'
}
resource redis 'Microsoft.Cache/redis@2024-03-01' = {
  name: 'redis'
  location: 'westeurope'
  properties: { sku: { name: 'Premium', family: 'P', capacity: 1 } }
}
resource managedRedis 'Microsoft.Cache/redisEnterprise@2024-09-01-preview' = {
  name: 'mredis'
  location: 'westeurope'
  sku: { name: 'Balanced_B1' }
}
resource aiDeploy 'Microsoft.CognitiveServices/accounts/deployments@2024-10-01' = {
  name: 'acct/dep'
  location: 'westeurope'
  sku: { name: 'GlobalProvisionedManaged', capacity: 50 }
  properties: { model: { format: 'OpenAI', name: 'gpt-4o' } }
}
resource lb 'Microsoft.Network/loadBalancers@2024-05-01' = {
  name: 'lb'
  location: 'westeurope'
  sku: { name: 'Standard' }
}
resource nat 'Microsoft.Network/natGateways@2024-05-01' = {
  name: 'nat'
  location: 'westeurope'
  sku: { name: 'Standard' }
}
resource pip 'Microsoft.Network/publicIPAddresses@2024-05-01' = {
  name: 'pip'
  location: 'westeurope'
  sku: { name: 'Standard' }
}
resource appgw 'Microsoft.Network/applicationGateways@2024-05-01' = {
  name: 'appgw'
  location: 'westeurope'
  properties: { sku: { name: 'Standard_v2', tier: 'Standard_v2', capacity: 1 } }
}
resource fw 'Microsoft.Network/azureFirewalls@2024-05-01' = {
  name: 'fw'
  location: 'westeurope'
  properties: { sku: { name: 'AZFW_VNet', tier: 'Standard' } }
}
resource bastion 'Microsoft.Network/bastionHosts@2024-05-01' = {
  name: 'bastion'
  location: 'westeurope'
  sku: { name: 'Standard' }
}
resource vpn 'Microsoft.Network/virtualNetworkGateways@2024-05-01' = {
  name: 'vpn'
  location: 'westeurope'
  properties: { sku: { name: 'VpnGw2', tier: 'VpnGw2' } }
}
resource rg 'Microsoft.Resources/resourceGroups@2024-03-01' = {
  name: 'rg'
  location: 'westeurope'
}
resource vnet 'Microsoft.Network/virtualNetworks@2024-05-01' = {
  name: 'vnet'
  location: 'westeurope'
  properties: {
    subnets: [
      { name: 'default', properties: { addressPrefix: '10.0.0.0/24' } }
    ]
  }
}
resource nic 'Microsoft.Network/networkInterfaces@2024-05-01' = {
  name: 'nic'
  location: 'westeurope'
}
resource nsg 'Microsoft.Network/networkSecurityGroups@2024-05-01' = {
  name: 'nsg'
  location: 'westeurope'
  properties: {
    securityRules: [
      { name: 'allow-https', properties: { priority: 100 } }
    ]
  }
}
resource rt 'Microsoft.Network/routeTables@2024-05-01' = {
  name: 'rt'
  location: 'westeurope'
  properties: {
    routes: [
      { name: 'default-route', properties: { addressPrefix: '0.0.0.0/0' } }
    ]
  }
}
resource uami 'Microsoft.ManagedIdentity/userAssignedIdentities@2023-01-31' = {
  name: 'uami'
  location: 'westeurope'
}
resource ra 'Microsoft.Authorization/roleAssignments@2022-04-01' = {
  name: 'ra'
}
