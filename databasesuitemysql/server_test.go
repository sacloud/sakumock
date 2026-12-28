package databasesuitemysql_test

import (
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	dbsdk "github.com/sacloud/sacloud-sdk-go/api/database-suite-mysql"
	v1 "github.com/sacloud/sacloud-sdk-go/api/database-suite-mysql/apis/v1"
	"github.com/sacloud/sacloud-sdk-go/common/saclient"
	"github.com/sacloud/sacloud-sdk-go/srn"

	"github.com/sacloud/sakumock/databasesuitemysql"
)

func newTestClient(t *testing.T, serverURL string) *v1.Client {
	t.Helper()
	var sa saclient.Client
	if err := sa.SetEnviron([]string{
		"SAKURA_ENDPOINTS_DATABASE_SUITE_MYSQL=" + serverURL,
		"SAKURA_ACCESS_TOKEN=dummy",
		"SAKURA_ACCESS_TOKEN_SECRET=dummy",
		// The SDK client throttles to 5 requests/second by default, which
		// would make this suite needlessly slow against a local mock.
		"SAKURA_RATE_LIMIT=1000",
	}); err != nil {
		t.Fatal(err)
	}
	client, err := dbsdk.NewClient(&sa)
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func closeAndCheck(t *testing.T, srv *databasesuitemysql.Server) {
	t.Helper()
	srv.Close()
	if v := srv.SpecViolations(); len(v) != 0 {
		t.Errorf("spec violations recorded: %+v", v)
	}
}

func newServer(t *testing.T) (*databasesuitemysql.Server, *v1.Client) {
	t.Helper()
	srv := databasesuitemysql.NewTestServer(databasesuitemysql.Config{})
	t.Cleanup(func() { closeAndCheck(t, srv) })
	return srv, newTestClient(t, srv.TestURL())
}

// provisionRequest returns a creation request built from the catalog, as a
// client of the real API has to.
func provisionRequest(t *testing.T, client *v1.Client, name string) v1.ProvisionRequest {
	t.Helper()
	catalog := dbsdk.NewCatalogOp(client)
	versions, err := catalog.ListDbVersions(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	types, err := catalog.ListInstanceTypes(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(versions) == 0 || len(versions[0].Versions) == 0 || len(types) == 0 {
		t.Fatalf("empty catalog: versions = %+v, instance types = %+v", versions, types)
	}
	return v1.ProvisionRequest{
		Name: name,
		Db: v1.ProvisionDatabase{
			EngineVersion: versions[0].Versions[0].Version,
			InstanceType:  types[0].InstanceType,
			Topology:      v1.ProvisionDatabaseTopologySingle,
			User:          "db_admin",
			Password:      "Example-password-123!",
		},
		Backup:      v1.ProvisionBackup{Enabled: false},
		Maintenance: v1.ProvisionMaintenance{DayOfWeek: v1.DayOfWeekMon, StartTime: "02:00"},
	}
}

func mustParseSRN(t *testing.T, s v1.SRN) srn.SRN {
	t.Helper()
	parsed, err := srn.Parse(string(s))
	if err != nil {
		t.Fatalf("SRN %q: %v", s, err)
	}
	return parsed
}

// createService creates a DB service and returns its SRN.
func createService(t *testing.T, client *v1.Client, name string) srn.SRN {
	t.Helper()
	created, err := dbsdk.NewDatabaseServiceOp(client).Create(t.Context(), provisionRequest(t, client, name))
	if err != nil {
		t.Fatal(err)
	}
	return mustParseSRN(t, created.ServiceSrn)
}

// assertSucceeded checks that the operation an asynchronous request returned
// is of the given type and already done.
func assertSucceeded(t *testing.T, client *v1.Client, operationSRN v1.SRN, typ string) {
	t.Helper()
	parsed := mustParseSRN(t, operationSRN)
	if parsed.Location != "sakura-is1" || parsed.Resource != "sakura.database-suite.mysql.operation" {
		t.Errorf("operation SRN = %q", operationSRN)
	}
	op, err := dbsdk.NewOperationOp(client).Read(t.Context(), parsed)
	if err != nil {
		t.Fatal(err)
	}
	if op.OperationSrn != operationSRN || string(op.Operation) != typ || op.State != "succeeded" {
		t.Errorf("operation = %+v, want a succeeded %s", op, typ)
	}
	if op.Error.Set && !op.Error.Null {
		t.Errorf("operation error = %+v, want null", op.Error)
	}
	if !op.StartedAt.Set || op.StartedAt.Null || !op.EndedAt.Set || op.EndedAt.Null {
		t.Errorf("operation times = %+v / %+v, want both set", op.StartedAt, op.EndedAt)
	}
}

func TestCatalog(t *testing.T) {
	_, client := newServer(t)
	catalog := dbsdk.NewCatalogOp(client)

	versions, err := catalog.ListDbVersions(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(versions) != 1 || len(versions[0].Versions) != 1 || versions[0].Versions[0].Version != "9.7.4" {
		t.Errorf("versions = %+v", versions)
	}

	types, err := catalog.ListInstanceTypes(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(types) != 1 || types[0].InstanceType != "4core_8gb_100gb" || types[0].CPU != 4 ||
		types[0].MemoryGB != 8 || types[0].DiskGB != 100 || types[0].Status != "available" {
		t.Errorf("instance types = %+v", types)
	}
}

func TestServiceLifecycle(t *testing.T) {
	_, client := newServer(t)
	ctx := t.Context()
	services := dbsdk.NewDatabaseServiceOp(client)

	before := time.Now().Add(-time.Second)
	created, err := services.Create(ctx, provisionRequest(t, client, "example-db"))
	if err != nil {
		t.Fatal(err)
	}
	id := mustParseSRN(t, created.ServiceSrn)
	if id.Location != "sakura-is1" || id.Resource != "sakura.database-suite.mysql.database-service" ||
		!regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`).MatchString(id.ID) {
		t.Errorf("service SRN = %q, want a UUID v7 in sakura-is1", created.ServiceSrn)
	}
	assertSucceeded(t, client, created.OperationSrn, "provision")

	svc, err := services.Read(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if svc.ServiceSrn != created.ServiceSrn || svc.Name != "example-db" || svc.State != v1.DbServiceStateRunning ||
		svc.Db.Version != "9.7.4" || svc.Db.InstanceType != "4core_8gb_100gb" || svc.Db.Topology != "single" || svc.Db.Port != 3306 ||
		svc.Backup.Enabled || svc.MonitoringSuite.Enabled || svc.DeletionProtection ||
		svc.Maintenance.DayOfWeek != v1.DayOfWeekMon || svc.Maintenance.StartTime != "02:00" {
		t.Errorf("service = %+v", svc)
	}
	if at := time.Time(svc.CreatedAt); at.Before(before) || at.After(time.Now().Add(time.Second)) {
		t.Errorf("created_at = %v, want now", at)
	}

	// A running service can be neither started nor deleted.
	if _, err := services.Start(ctx, id); !saclient.IsConflictError(err) {
		t.Errorf("start of a running service: err = %v, want a conflict", err)
	}
	if _, err := services.Delete(ctx, id); !saclient.IsConflictError(err) {
		t.Errorf("delete of a running service: err = %v, want a conflict", err)
	}

	// A settings change creates no operation and keeps what it does not name.
	accepted, err := services.PatchConfig(ctx, id, v1.ConfigChangeRequest{
		Name:               v1.NewOptString("example-db-renamed"),
		DeletionProtection: v1.NewOptBool(true),
		Maintenance:        v1.NewOptMaintenanceUpdateRequest(v1.MaintenanceUpdateRequest{StartTime: v1.NewOptHHMM("03:30")}),
	})
	if err != nil {
		t.Fatal(err)
	}
	if accepted.OperationSrn != "" {
		t.Errorf("config change operation_srn = %q, want empty", accepted.OperationSrn)
	}
	svc, err = services.Read(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if svc.Name != "example-db-renamed" || !svc.DeletionProtection ||
		svc.Maintenance.DayOfWeek != v1.DayOfWeekMon || svc.Maintenance.StartTime != "03:30" {
		t.Errorf("service after the config change = %+v", svc)
	}

	changed, err := services.UpdatePassword(ctx, id, v1.PasswordChangeRequest{Password: "Example-new-password-123!"})
	if err != nil {
		t.Fatal(err)
	}
	assertSucceeded(t, client, changed.OperationSrn, "change_password")

	stopped, err := services.Stop(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	assertSucceeded(t, client, stopped.OperationSrn, "stop")
	if svc, err = services.Read(ctx, id); err != nil || svc.State != v1.DbServiceStateStopped {
		t.Fatalf("after stop: service = %+v, err = %v", svc, err)
	}

	// A stopped service takes no stop, settings change or password change.
	if _, err := services.Stop(ctx, id); !saclient.IsConflictError(err) {
		t.Errorf("stop of a stopped service: err = %v, want a conflict", err)
	}
	if _, err := services.PatchConfig(ctx, id, v1.ConfigChangeRequest{DeletionProtection: v1.NewOptBool(false)}); !saclient.IsConflictError(err) {
		t.Errorf("config change of a stopped service: err = %v, want a conflict", err)
	}
	if _, err := services.UpdatePassword(ctx, id, v1.PasswordChangeRequest{Password: "Example-new-password-123!"}); !saclient.IsConflictError(err) {
		t.Errorf("password change of a stopped service: err = %v, want a conflict", err)
	}
	// Deletion protection refuses the delete even though the service is stopped.
	if _, err := services.Delete(ctx, id); !saclient.IsConflictError(err) {
		t.Errorf("delete of a protected service: err = %v, want a conflict", err)
	}

	started, err := services.Start(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	assertSucceeded(t, client, started.OperationSrn, "start")
	if _, err := services.PatchConfig(ctx, id, v1.ConfigChangeRequest{DeletionProtection: v1.NewOptBool(false)}); err != nil {
		t.Fatal(err)
	}
	if _, err := services.Stop(ctx, id); err != nil {
		t.Fatal(err)
	}

	list, err := services.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].ServiceSrn != created.ServiceSrn || list[0].State != v1.DbServiceStateStopped {
		t.Errorf("services = %+v", list)
	}

	deleted, err := services.Delete(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	// The delete operation is all that stays readable of a deleted service.
	assertSucceeded(t, client, deleted.OperationSrn, "delete")
	if _, err := services.Read(ctx, id); !saclient.IsNotFoundError(err) {
		t.Errorf("read of a deleted service: err = %v, want not found", err)
	}
	operations := dbsdk.NewOperationOp(client)
	if _, err := operations.List(ctx, id); !saclient.IsNotFoundError(err) {
		t.Errorf("operations of a deleted service: err = %v, want not found", err)
	}
	if _, err := operations.Read(ctx, mustParseSRN(t, created.OperationSrn)); !saclient.IsNotFoundError(err) {
		t.Errorf("provision operation of a deleted service: err = %v, want not found", err)
	}
	if list, err = services.List(ctx); err != nil || len(list) != 0 {
		t.Errorf("services after the delete = %+v, err = %v", list, err)
	}
}

func TestListOrder(t *testing.T) {
	_, client := newServer(t)
	ctx := t.Context()
	services := dbsdk.NewDatabaseServiceOp(client)

	first := createService(t, client, "first")
	second := createService(t, client, "second")
	list, err := services.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].Name != "second" || list[1].Name != "first" {
		t.Errorf("services = %+v, want the newest first", list)
	}

	if _, err := services.Stop(ctx, first); err != nil {
		t.Fatal(err)
	}
	if _, err := services.Start(ctx, first); err != nil {
		t.Fatal(err)
	}
	ops, err := dbsdk.NewOperationOp(client).List(ctx, first)
	if err != nil {
		t.Fatal(err)
	}
	var types []string
	for _, op := range ops {
		types = append(types, string(op.Operation))
	}
	if got := strings.Join(types, ","); got != "start,stop,provision" {
		t.Errorf("operations of the first service = %s, want start,stop,provision", got)
	}
	if ops, err = dbsdk.NewOperationOp(client).List(ctx, second); err != nil || len(ops) != 1 {
		t.Errorf("operations of the second service = %+v, err = %v", ops, err)
	}
}

func TestNotificationsAndAnnouncements(t *testing.T) {
	srv, client := newServer(t)
	ctx := t.Context()
	id := createService(t, client, "example-db")

	notifications, err := dbsdk.NewNotificationOp(client).List(ctx, dbsdk.NotificationsListParams{ServiceSRN: id, Limit: new(10)})
	if err != nil || len(notifications) != 0 {
		t.Errorf("notifications = %+v, err = %v, want none", notifications, err)
	}
	unknown := id
	unknown.ID = "019a5566-7788-7999-8aaa-bbccddeeff00"
	if _, err := dbsdk.NewNotificationOp(client).List(ctx, dbsdk.NotificationsListParams{ServiceSRN: unknown}); !saclient.IsNotFoundError(err) {
		t.Errorf("notifications of an unknown service: err = %v, want not found", err)
	}

	announcements, err := dbsdk.NewAnnouncementOp(client).List(ctx, dbsdk.AnnouncementsListParams{})
	if err != nil || len(announcements) != 0 {
		t.Errorf("announcements = %+v, err = %v, want none", announcements, err)
	}

	// The SDK refuses an out-of-range limit itself, so send these raw.
	for _, path := range []string{
		"/announcements?limit=0",
		"/announcements?limit=1001",
		"/database-services/" + id.ID + "/notifications?limit=abc",
	} {
		status, body := do(t, srv, http.MethodGet, path, "")
		if status != http.StatusBadRequest || body.ErrorCode != "bad_request" {
			t.Errorf("GET %s = %d %+v, want 400 bad_request", path, status, body)
		}
	}
}

// httpError is the spec's HTTPError.
type httpError struct {
	Serial    string `json:"serial"`
	ErrorCode string `json:"error_code"`
	ErrorMsg  string `json:"error_msg"`
}

// do sends a raw request and decodes the response as an HTTPError (left zero
// when the response is something else).
func do(t *testing.T, srv *databasesuitemysql.Server, method, path, body string) (int, httpError) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, srv.TestURL()+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	var e httpError
	_ = json.Unmarshal(raw, &e)
	return resp.StatusCode, e
}

func TestErrors(t *testing.T) {
	srv, client := newServer(t)
	id := createService(t, client, "example-db")
	const unknown = "019a5566-7788-7999-8aaa-bbccddeeff00"

	status, e := do(t, srv, http.MethodGet, "/database-services/"+unknown, "")
	if status != http.StatusNotFound || e.ErrorCode != "not_found" || e.ErrorMsg != "db service not found" ||
		!regexp.MustCompile(`^[0-9a-f]{32}$`).MatchString(e.Serial) {
		t.Errorf("unknown service = %d %+v", status, e)
	}
	status, e = do(t, srv, http.MethodGet, "/operations/"+unknown, "")
	if status != http.StatusNotFound || e.ErrorCode != "not_found" || e.ErrorMsg != "operation not found" {
		t.Errorf("unknown operation = %d %+v", status, e)
	}
	status, e = do(t, srv, http.MethodPost, "/database-services/"+id.ID+"/start", "")
	if status != http.StatusConflict || e.ErrorCode != "conflict" {
		t.Errorf("start of a running service = %d %+v", status, e)
	}

	valid := `{"name":"n","db":{"engine_version":"9.7.4","instance_type":"4core_8gb_100gb","topology":"single","user":"db_admin","password":"Example-password-123!"},"backup":{"enabled":false},"maintenance":{"day_of_week":"mon","start_time":"02:00"}}`
	config := "/database-services/" + id.ID + "/config"
	password := "/database-services/" + id.ID + "/password"
	for _, tt := range []struct {
		name, method, path, body string
	}{
		{"unknown version", http.MethodPost, "/database-services", strings.Replace(valid, "9.7.4", "8.0.1", 1)},
		{"unknown instance type", http.MethodPost, "/database-services", strings.Replace(valid, "4core_8gb_100gb", "1core_1gb_10gb", 1)},
		{"cluster topology", http.MethodPost, "/database-services", strings.Replace(valid, "single", "cluster", 1)},
		{"short password", http.MethodPost, "/database-services", strings.Replace(valid, "Example-password-123!", "short", 1)},
		{"user starting with a digit", http.MethodPost, "/database-services", strings.Replace(valid, "db_admin", "1admin", 1)},
		{"backup enabled", http.MethodPost, "/database-services", strings.Replace(valid, `"backup":{"enabled":false}`, `"backup":{"enabled":true}`, 1)},
		{"maintenance off the half hour", http.MethodPost, "/database-services", strings.Replace(valid, "02:00", "02:15", 1)},
		{"blank name", http.MethodPost, "/database-services", strings.Replace(valid, `"name":"n"`, `"name":" "`, 1)},
		{"missing maintenance", http.MethodPost, "/database-services", strings.Replace(valid, `,"maintenance":{"day_of_week":"mon","start_time":"02:00"}`, "", 1)},
		{"empty config change", http.MethodPatch, config, `{}`},
		{"empty maintenance change", http.MethodPatch, config, `{"maintenance":{}}`},
		{"null name", http.MethodPatch, config, `{"name":null}`},
		{"monitoring enabled", http.MethodPatch, config, `{"monitoring_suite":{"enabled":true}}`},
		{"missing password", http.MethodPut, password, `{}`},
		{"non-ASCII password", http.MethodPut, password, `{"password":"パスワードパスワードパスワード"}`},
		{"empty body", http.MethodPut, password, ``},
	} {
		t.Run(tt.name, func(t *testing.T) {
			status, e := do(t, srv, tt.method, tt.path, tt.body)
			if status != http.StatusBadRequest || e.ErrorCode != "bad_request" || e.ErrorMsg == "" {
				t.Errorf("%s %s %s = %d %+v, want 400 bad_request", tt.method, tt.path, tt.body, status, e)
			}
		})
	}
}
