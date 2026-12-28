package databasesuitemysql

// The catalog is seeded static content: the control plane cannot change it.
// The published spec documents one MySQL version and one instance type in its
// examples; the mock offers exactly those.

// dbVersions are the MySQL versions a DB service can be created with.
var dbVersions = []string{"9.7.4"}

// instanceTypes are the instance types of the catalog.
var instanceTypes = []InstanceType{
	{Name: "4core_8gb_100gb", CPU: 4, MemoryGB: 8, DiskGB: 100, Status: InstanceTypeAvailable},
}

func findInstanceType(name string) (InstanceType, bool) {
	for _, it := range instanceTypes {
		if it.Name == name {
			return it, true
		}
	}
	return InstanceType{}, false
}
