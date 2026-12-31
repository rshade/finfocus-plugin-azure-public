resource rg 'Microsoft.Resources/resourceGroups@2024-03-01' = {
  name: 'demo-rg'
  location: 'eastus'
}

resource vm 'Microsoft.Compute/virtualMachines@2024-07-01' = {
  name: 'demo-vm'
  location: 'eastus'
  properties: {
    hardwareProfile: {
      vmSize: 'Standard_B1s'
    }
  }
}
