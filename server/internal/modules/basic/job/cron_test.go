package job

import (
	"context"
	"testing"
	"time"

	"keel/server/internal/shared/apperror"
)

type previewRepository struct{ Repository }

func (previewRepository) List(context.Context, Filter) (Page, error) {
	return Page{Items: []Task{
		{Status: "enabled", CronExpr: "CRON_TZ=UTC * * * * *"},
		{Status: "disabled", CronExpr: "* * * * *"},
		{Status: "enabled", CronExpr: "TZ=UTC"},
		{Status: "enabled", CronExpr: "0 0 31 2 *"},
	}}, nil
}

func TestListNextRun(t *testing.T) {
	before := time.Now()
	page, err := NewService(previewRepository{}, nil).List(t.Context(), Actor{}, Filter{})
	after := time.Now()
	if err != nil || len(page.Items) != 4 {
		t.Fatalf("List = %+v, %v", page, err)
	}
	next := page.Items[0].NextRunAt
	if next == nil || !next.After(before) || next.After(after.Add(time.Minute)) || next.Second() != 0 ||
		toView(page.Items[0]).NextRunAt == nil {
		t.Fatalf("unexpected next run: %v", next)
	}
	for _, task := range page.Items[1:] {
		if task.NextRunAt != nil || toView(task).NextRunAt != nil {
			t.Errorf("unexpected next run for %q (%s): %v", task.CronExpr, task.Status, task.NextRunAt)
		}
	}
}

func TestValidCron(t *testing.T) {
	for _, expr := range []string{"0 3 * * *", "*/5 * * * *", "15 1 * * 1-5", "CRON_TZ=UTC 0 3 * * *", "@daily"} {
		if !validCron(expr) {
			t.Fatalf("expected cron %q to be valid", expr)
		}
	}
	for _, expr := range []string{"", "* * *", "not a cron", "0 0 0 0 0 0", "TZ=UTC", "CRON_TZ=UTC"} {
		if validCron(expr) {
			t.Fatalf("expected cron %q to be invalid", expr)
		}
	}
}

func TestJobInputParamsJSON(t *testing.T) {
	for _, tc := range []struct {
		name string
		json string
		want string
	}{
		{name: "default", want: "{}"},
		{name: "object", json: `{"nested":[true,null]}`, want: `{"nested":[true,null]}`},
		{name: "array", json: `[1,2]`, want: `[1,2]`},
		{name: "unquoted key", json: `{a:1}`},
		{name: "multiple values", json: `{}{}`},
		{name: "whitespace", json: " "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := Input{Name: "Job", JobType: TypeGo, TargetKey: "test", CronExpr: "0 3 * * *", ParamsJSON: tc.json}
			err := input.Validate()
			if tc.want == "" {
				if err == nil || apperror.As(err).Code != apperror.CodeInvalidArgument {
					t.Fatalf("expected invalid params_json, got %v", err)
				}
				return
			}
			if err != nil || input.ParamsJSON != tc.want {
				t.Fatalf("params_json = %q, err = %v", input.ParamsJSON, err)
			}
		})
	}
}
