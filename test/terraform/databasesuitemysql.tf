# The mock offers the one MySQL version and instance type the published spec
# documents; the real catalog is read from the API.
resource "sakura_database_suite_mysql_service" "test" {
  name           = "sakumock-tf-database-suite-mysql"
  engine_version = "9.7.4"
  instance_type  = "4core_8gb_100gb"
  user           = "db_admin"

  password_wo         = "Example-password-123!"
  password_wo_version = 1

  maintenance = {
    day_of_week = "mon"
    start_time  = "02:00"
  }
}

data "sakura_database_suite_mysql_service" "test" {
  srn = sakura_database_suite_mysql_service.test.srn
}
