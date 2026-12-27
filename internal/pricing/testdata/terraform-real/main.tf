terraform {
  required_providers {
    azurerm = {
      source  = "hashicorp/azurerm"
      version = "4.81.0"
    }
  }
}

provider "azurerm" {
  features {
    storage { data_plane_available = false }
  }
  use_cli                         = false
  resource_provider_registrations = "none"
  environment                     = "stack"
  metadata_host                   = "floci-az:4577"
  subscription_id                 = "00000000-0000-0000-0000-000000000001"
  tenant_id                       = "00000000-0000-0000-0000-000000000002"
  client_id                       = "11111111-1111-1111-1111-111111111111"
  client_secret                   = "floci-az-dev-secret"
}

resource "azurerm_resource_group" "rg" {
  name     = "rg"
  location = "westeurope"
}

locals {
  rg  = "rg"
  loc = "westeurope"
  nic = "/subscriptions/00000000-0000-0000-0000-000000000001/resourceGroups/rg/providers/Microsoft.Network/networkInterfaces/n"
  sub = "/subscriptions/00000000-0000-0000-0000-000000000001/resourceGroups/rg/providers/Microsoft.Network/virtualNetworks/v/subnets/s"
}

resource "azurerm_virtual_machine" "legacy_linux" {
  name                  = "ll"
  resource_group_name   = local.rg
  location              = local.loc
  vm_size               = "Standard_D2s_v5"
  network_interface_ids = [azurerm_network_interface.nic.id]
  storage_os_disk {
    name          = "d"
    create_option = "FromImage"
  }
  os_profile {
    computer_name  = "h"
    admin_username = "azureops"
    admin_password = "Fixture-Only-1!"
  }
  os_profile_linux_config { disable_password_authentication = false }
}

resource "azurerm_virtual_machine" "legacy_windows" {
  name                  = "lw"
  resource_group_name   = local.rg
  location              = local.loc
  vm_size               = "Standard_D2s_v5"
  network_interface_ids = [azurerm_network_interface.nic.id]
  storage_os_disk {
    name          = "d"
    create_option = "FromImage"
  }
  os_profile {
    computer_name  = "h"
    admin_username = "azureops"
    admin_password = "Fixture-Only-1!"
  }
  os_profile_windows_config {}
}

resource "azurerm_windows_virtual_machine_scale_set" "win" {
  name                 = "wss"
  computer_name_prefix = "w"
  resource_group_name  = local.rg
  location             = local.loc
  sku                  = "Standard_D2s_v5"
  instances            = 2
  admin_username       = "azureops"
  admin_password       = "Fixture-Only-1!"
  source_image_reference {
    publisher = "MicrosoftWindowsServer"
    offer     = "WindowsServer"
    sku       = "2022-datacenter"
    version   = "latest"
  }
  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "Standard_LRS"
  }
  network_interface {
    name    = "n"
    primary = true
    ip_configuration {
      name      = "i"
      primary   = true
      subnet_id = local.sub
    }
  }
}

resource "azurerm_orchestrated_virtual_machine_scale_set" "o" {
  for_each                    = toset(["linux", "windows"])
  name                        = "o${each.key}"
  resource_group_name         = local.rg
  location                    = local.loc
  sku_name                    = "Standard_D2s_v5"
  instances                   = 2
  platform_fault_domain_count = 1
  source_image_reference {
    publisher = "x"
    offer     = "y"
    sku       = "z"
    version   = "latest"
  }
  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "Standard_LRS"
  }
  os_profile {
    dynamic "linux_configuration" {
      for_each = each.key == "linux" ? [1] : []
      content {
        admin_username                  = "azureops"
        admin_password                  = "Fixture-Only-1!"
        computer_name_prefix            = "l"
        disable_password_authentication = false
      }
    }
    dynamic "windows_configuration" {
      for_each = each.key == "windows" ? [1] : []
      content {
        admin_username       = "azureops"
        admin_password       = "Fixture-Only-1!"
        computer_name_prefix = "w"
      }
    }
  }
  network_interface {
    name    = "n"
    primary = true
    ip_configuration {
      name      = "i"
      primary   = true
      subnet_id = local.sub
    }
  }
}

resource "azurerm_linux_virtual_machine_scale_set" "lin" {
  name                            = "lss"
  resource_group_name             = local.rg
  location                        = local.loc
  sku                             = "Standard_D2s_v5"
  instances                       = 3
  admin_username                  = "azureops"
  admin_password                  = "Fixture-Only-1!"
  disable_password_authentication = false
  source_image_reference {
    publisher = "x"
    offer     = "y"
    sku       = "z"
    version   = "latest"
  }
  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "Standard_LRS"
  }
  network_interface {
    name    = "n"
    primary = true
    ip_configuration {
      name      = "i"
      primary   = true
      subnet_id = local.sub
    }
  }
}

resource "azurerm_managed_disk" "d" {
  name                 = "d"
  resource_group_name  = local.rg
  location             = local.loc
  storage_account_type = "Premium_LRS"
  create_option        = "Empty"
  disk_size_gb         = 256
}

resource "azurerm_service_plan" "p" {
  name                = "p"
  resource_group_name = local.rg
  location            = local.loc
  os_type             = "Linux"
  sku_name            = "P1v3"
  worker_count        = 2
}

resource "azurerm_service_plan" "w" {
  name                = "w"
  resource_group_name = local.rg
  location            = local.loc
  os_type             = "Windows"
  sku_name            = "S1"
  worker_count        = 1
}

resource "azurerm_lb" "l" {
  name                = "l"
  resource_group_name = local.rg
  location            = local.loc
  sku                 = "Standard"
}

resource "azurerm_linux_virtual_machine" "linux" {
  name                  = "linux"
  resource_group_name   = local.rg
  location              = local.loc
  size                  = "Standard_B2s"
  admin_username        = "azureops"
  network_interface_ids = [azurerm_network_interface.nic.id]
  admin_ssh_key {
    username   = "azureops"
    public_key = "ssh-rsa AAAAB3NzaC1yc2EAAAADAQABAAABAQDVxrNRWNU7jYe6/NRiTMaLVbRmAjnaaCDe2X9RjdSDm6lGlb5IROpI4YJOoOeaKwfcTSYXclSKcURWWc0BjA8hFGHYulydXLYzEypsCGem+i7SAghSN+WFINn5Ort5C2GFYTyqMM3oa/z9/W4ZMvX2lSGYem6aBvh+rH4vaVCpJioOEnWYfAe1EEO4IAH9fJCgn7VF9ORiIsdRFwCNHxA8dtiqWRaVXCeW37LrAdHnZZM1ZA3GzR+roHdl8dF+q8UJ8IXZMsH4FVHRdDC3aCaDK+9VjwTDgISlPtbAQairWiROi9DRZX/weckKtx79n8DAXF4g6rxRe5GM1/u9I9p1 fixture"
  }
  source_image_reference {
    publisher = "x"
    offer     = "y"
    sku       = "z"
    version   = "latest"
  }
  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "Standard_LRS"
  }
}

resource "azurerm_windows_virtual_machine" "windows" {
  name                  = "windows"
  resource_group_name   = local.rg
  location              = local.loc
  size                  = "Standard_D4s_v5"
  admin_username        = "azureops"
  admin_password        = "Fixture-Only-1!"
  network_interface_ids = [azurerm_network_interface.nic.id]
  source_image_reference {
    publisher = "MicrosoftWindowsServer"
    offer     = "WindowsServer"
    sku       = "2022-datacenter"
    version   = "latest"
  }
  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "Standard_LRS"
  }
}

resource "azurerm_kubernetes_cluster" "aks" {
  name                = "aks"
  resource_group_name = local.rg
  location            = local.loc
  dns_prefix          = "aks"
  sku_tier            = "Standard"
  default_node_pool {
    name       = "default"
    vm_size    = "Standard_D4s_v5"
    node_count = 3
    upgrade_settings { max_surge = "10%" }
  }
  identity { type = "SystemAssigned" }
}

resource "azurerm_kubernetes_cluster" "autoscaled" {
  name                = "aks-autoscaled"
  resource_group_name = local.rg
  location            = local.loc
  dns_prefix          = "aks-autoscaled"
  sku_tier            = "Standard"
  default_node_pool {
    name                 = "default"
    vm_size              = "Standard_D4s_v5"
    auto_scaling_enabled = true
    min_count            = 2
    max_count            = 5
    upgrade_settings { max_surge = "10%" }
  }
  identity { type = "SystemAssigned" }
}

resource "azurerm_storage_account" "storage" {
  name                     = "fixturestorage"
  resource_group_name      = local.rg
  location                 = local.loc
  account_tier             = "Standard"
  account_replication_type = "LRS"
}

resource "azurerm_cosmosdb_account" "cosmos" {
  name                = "fixture-cosmos"
  resource_group_name = local.rg
  location            = local.loc
  offer_type          = "Standard"
  consistency_policy { consistency_level = "Session" }
  geo_location {
    location          = local.loc
    failover_priority = 0
  }
}

resource "azurerm_mssql_database" "sql" {
  name        = "sql"
  server_id   = azurerm_mssql_server.sql.id
  sku_name    = "GP_Gen5_2"
  max_size_gb = 32
}

resource "azurerm_virtual_network" "vnet" {
  name                = "vnet"
  resource_group_name = local.rg
  location            = local.loc
  address_space       = ["10.0.0.0/16"]
}

resource "azurerm_subnet" "subnet" {
  name                 = "subnet"
  resource_group_name  = local.rg
  virtual_network_name = azurerm_virtual_network.vnet.name
  address_prefixes     = ["10.0.1.0/24"]
}

resource "azurerm_network_interface" "nic" {
  name                = "nic"
  resource_group_name = local.rg
  location            = local.loc
  ip_configuration {
    name                          = "ip"
    subnet_id                     = azurerm_subnet.subnet.id
    private_ip_address_allocation = "Dynamic"
  }
}

resource "azurerm_mssql_server" "sql" {
  name                         = "fixture-sql"
  resource_group_name          = local.rg
  location                     = local.loc
  version                      = "12.0"
  administrator_login          = "azureops"
  administrator_login_password = "Fixture-Only-1!"
}
