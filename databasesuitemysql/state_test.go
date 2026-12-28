package databasesuitemysql_test

import (
	"testing"

	dbsdk "github.com/sacloud/sacloud-sdk-go/api/database-suite-mysql"
	v1 "github.com/sacloud/sacloud-sdk-go/api/database-suite-mysql/apis/v1"
	"github.com/sacloud/sacloud-sdk-go/common/saclient"
	"github.com/sacloud/sacloud-sdk-go/srn"

	"github.com/sacloud/sakumock/core/coretest"
	"github.com/sacloud/sakumock/databasesuitemysql"
)

// DB services and operations survive a restart, the delete operation of a
// deleted service included.
func TestStateSurvivesRestart(t *testing.T) {
	var kept, deleted srn.SRN
	var deleteOp v1.SRN

	coretest.StateRestart(t, databasesuitemysql.Config{},
		func(t *testing.T, url string) {
			ctx := t.Context()
			client := newTestClient(t, url)
			services := dbsdk.NewDatabaseServiceOp(client)

			kept = createService(t, client, "kept")
			if _, err := services.PatchConfig(ctx, kept, v1.ConfigChangeRequest{
				Name:               v1.NewOptString("kept-renamed"),
				DeletionProtection: v1.NewOptBool(true),
				Maintenance: v1.NewOptMaintenanceUpdateRequest(v1.MaintenanceUpdateRequest{
					DayOfWeek: v1.NewOptDayOfWeek(v1.DayOfWeekSun), StartTime: v1.NewOptHHMM("23:30"),
				}),
			}); err != nil {
				t.Fatal(err)
			}
			if _, err := services.Stop(ctx, kept); err != nil {
				t.Fatal(err)
			}

			deleted = createService(t, client, "deleted")
			if _, err := services.Stop(ctx, deleted); err != nil {
				t.Fatal(err)
			}
			accepted, err := services.Delete(ctx, deleted)
			if err != nil {
				t.Fatal(err)
			}
			deleteOp = accepted.OperationSrn
		},
		func(t *testing.T, url string) {
			ctx := t.Context()
			client := newTestClient(t, url)
			services := dbsdk.NewDatabaseServiceOp(client)

			list, err := services.List(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if len(list) != 1 || list[0].ServiceSrn != v1.SRN(kept.String()) || list[0].Name != "kept-renamed" ||
				list[0].State != v1.DbServiceStateStopped || !list[0].DeletionProtection ||
				list[0].Maintenance.DayOfWeek != v1.DayOfWeekSun || list[0].Maintenance.StartTime != "23:30" ||
				list[0].Db.Version != "9.7.4" || list[0].Db.InstanceType != "4core_8gb_100gb" || list[0].Db.Port != 3306 {
				t.Errorf("restored services = %+v", list)
			}

			ops, err := dbsdk.NewOperationOp(client).List(ctx, kept)
			if err != nil {
				t.Fatal(err)
			}
			if len(ops) != 2 || ops[0].Operation != "stop" || ops[1].Operation != "provision" {
				t.Errorf("restored operations = %+v, want stop and provision", ops)
			}

			if _, err := services.Read(ctx, deleted); !saclient.IsNotFoundError(err) {
				t.Errorf("read of the deleted service: err = %v, want not found", err)
			}
			assertSucceeded(t, client, deleteOp, "delete")
		})
}
