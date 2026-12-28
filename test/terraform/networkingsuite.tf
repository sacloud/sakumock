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

# The service endpoint gateway (SEG) of the Networking Suite: a gateway in the
# subnet group, a route to a service, and the gateway's endpoint in a subnet.
resource "sakura_networking_suite_seg_gateway" "test" {
  name             = "sakumock-tf-seg"
  description      = "Gateway"
  region           = "is1"
  gateway_class    = "private_access_p2p"
  subnet_group_srn = sakura_networking_suite_subnet_group.test.srn
}

# The mock offers one fixed service access profile (a Database Suite instance).
data "sakura_networking_suite_seg_service_access_profile" "test" {
  name = "db-suite"
}

resource "sakura_networking_suite_seg_service_route" "test" {
  name        = "sakumock-tf-seg"
  region      = "is1"
  gateway_srn = sakura_networking_suite_seg_gateway.test.srn
  rule = {
    backend = {
      service_access_profile_srn = data.sakura_networking_suite_seg_service_access_profile.test.srn
    }
  }
}

# The endpoint takes a service endpoint gateway address of the subnet.
resource "sakura_networking_suite_address" "seg" {
  subnet_srn = sakura_networking_suite_subnet.test.srn
  ip_address = "10.0.0.20"
}

resource "sakura_networking_suite_seg_subnet_association" "test" {
  name        = "sakumock-tf-seg"
  zone        = "is1c" # the subnet's zone; the provider's default zone otherwise
  gateway_srn = sakura_networking_suite_seg_gateway.test.srn
  subnet_srn  = sakura_networking_suite_subnet.test.srn
  address_srn = sakura_networking_suite_address.seg.srn

  # Created after the route, so the routes active on it are settled.
  depends_on = [sakura_networking_suite_seg_service_route.test]
}

data "sakura_networking_suite_seg_gateway" "test" {
  srn = sakura_networking_suite_seg_gateway.test.srn
}

data "sakura_networking_suite_seg_service_route" "test" {
  srn = sakura_networking_suite_seg_service_route.test.srn
}

data "sakura_networking_suite_seg_subnet_association" "test" {
  srn = sakura_networking_suite_seg_subnet_association.test.srn
}
