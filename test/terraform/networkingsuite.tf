resource "sakura_networking_suite_subnet_group" "test" {
  name               = "sakumock-tf-networking-suite"
  description        = "Subnet group"
  ipv4_address_range = "10.0.0.0/20"
  region             = "is1"
}

resource "sakura_networking_suite_subnet" "test" {
  name               = "sakumock-tf-networking-suite"
  description        = "Subnet"
  ipv4_address_range = "10.0.0.0/24"
  zone               = "is1c"
  subnet_group_srn   = sakura_networking_suite_subnet_group.test.srn
}

# The mock has no IaaS API, so the NIC is not looked up: any interface SRN in
# the subnet's zone connects.
resource "sakura_networking_suite_interface_connection" "test" {
  subnet_srn             = sakura_networking_suite_subnet.test.srn
  interface_srn          = "srnv1:sakura-is1c:sakura.iaas.interface:123456789012"
  ephemeral_ipv4_address = "10.0.0.5"
}

data "sakura_networking_suite_subnet_group" "test" {
  srn = sakura_networking_suite_subnet_group.test.srn
}

# Looked up by name within its subnet group instead of by SRN.
data "sakura_networking_suite_subnet" "test" {
  name             = sakura_networking_suite_subnet.test.name
  subnet_group_srn = sakura_networking_suite_subnet_group.test.srn
}
