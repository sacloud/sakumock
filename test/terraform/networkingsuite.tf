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

# A service endpoint gateway address, at a given address and at the lowest free
# one.
resource "sakura_networking_suite_address" "specified" {
  subnet_srn = sakura_networking_suite_subnet.test.srn
  ip_address = "10.0.0.10"
}

resource "sakura_networking_suite_address" "auto" {
  subnet_srn = sakura_networking_suite_subnet.test.srn
}

data "sakura_networking_suite_address" "by_srn" {
  srn = sakura_networking_suite_address.specified.srn
}

# The ephemeral address of the interface connection, looked up by IP address
# within its subnet.
data "sakura_networking_suite_address" "by_ip" {
  ip_address = sakura_networking_suite_interface_connection.test.ephemeral_ipv4_address
  subnet_srn = sakura_networking_suite_subnet.test.srn
}
