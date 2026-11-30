package app

import (
	"fmt"
	"testing"

	"keel/server/internal/modules/basic/file"
	"keel/server/internal/modules/basic/job"
	model "keel/server/internal/persistence"
	"keel/server/internal/platform/datascope"
	"keel/server/internal/shared/contextx"
)

func TestLatencyScopedExactCounts(t *testing.T) {
	f := setupX1(t, true)
	tenantID := f.tenant.ID
	t.Cleanup(func() {
		if err := f.db.Exec("DELETE FROM sys_files WHERE tenant_id = ?", tenantID).Error; err != nil {
			t.Error(err)
		}
		if err := f.db.Exec("DELETE FROM sys_jobs WHERE tenant_id = ?", tenantID).Error; err != nil {
			t.Error(err)
		}
	})
	for i, owner := range []int64{f.user.ID, f.user.ID, 0} {
		base := model.SoftAuditBase{AuditBase: model.AuditBase{TenantID: tenantID, CreatedBy: owner}}
		task := model.Job{SoftAuditBase: base, Name: fmt.Sprintf("latency-%d", i), JobType: "go",
			TargetKey: "latency", ParamsJSON: "{}", CronExpr: "0 * * * *", TimeoutSeconds: 60, Status: "enabled"}
		record := model.File{SoftAuditBase: base, Provider: "local", ObjectKey: fmt.Sprintf("%s-%d", f.tenant.Code, i),
			OriginalName: "latency", UploaderID: owner, Status: "active", ScanStatus: "pending_scan"}
		for _, row := range []any{&task, &record} {
			if err := f.db.Create(row).Error; err != nil {
				t.Fatal(err)
			}
			if i == 1 {
				if err := f.db.Delete(row).Error; err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	ctx := contextx.WithPrincipal(t.Context(), contextx.Principal{TenantID: tenantID, UserID: f.user.ID})
	scope := datascope.Scope{Self: true, UserID: f.user.ID}
	condition, args := scope.UserCondition("scope_user")
	for _, page := range []int{1, 2} {
		files, err := file.NewGormRepository(f.db).List(ctx, file.Filter{
			TenantID: tenantID, ScopeCondition: condition, ScopeConditionArg: args, Page: page, PageSize: 1,
		})
		if err != nil || files.Total != 1 || len(files.Items) != 2-page {
			t.Fatalf("file page %d: %+v (%v)", page, files, err)
		}
		jobs, err := job.NewGormRepository(f.db).List(ctx, job.Filter{
			TenantID: tenantID, ScopeCondition: condition, ScopeConditionArg: args, Page: page, PageSize: 1,
		})
		if err != nil || jobs.Total != 1 || len(jobs.Items) != 2-page {
			t.Fatalf("job page %d: %+v (%v)", page, jobs, err)
		}
	}
}
