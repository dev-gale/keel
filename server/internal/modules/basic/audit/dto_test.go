package audit

import (
	"testing"

	"keel/server/internal/shared/apperror"
)

func TestLogListQuery(t *testing.T) {
	for _, tc := range []struct {
		name, logType, result, success, mine string
		invalid, wantSuccess, wantMine       bool
	}{
		{name: "omitted"},
		{name: "successful login", logType: TypeLogin, success: "true", wantSuccess: true},
		{name: "failed login", success: "false", result: ResultFailed, mine: "true", wantMine: true},
		{name: "operation", logType: TypeOperation},
		{name: "denied request", logType: TypeRequest, result: ResultDenied},
		{name: "invalid type", logType: "access", invalid: true},
		{name: "exact result filter", result: "attempted"},
		{name: "invalid success", success: "yes", invalid: true},
		{name: "invalid mine", mine: "mine", invalid: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			query := logListQuery{LogFilter: LogFilter{Type: tc.logType, Result: tc.result}, success: tc.success, mine: tc.mine}
			err := query.Validate()
			if tc.invalid {
				if err == nil || apperror.As(err).Code != apperror.CodeInvalidArgument {
					t.Fatalf("expected invalid query, got %v", err)
				}
				return
			}
			if err != nil || (query.Success == nil) != (tc.success == "") ||
				(query.Success != nil && *query.Success != tc.wantSuccess) || query.Mine != tc.wantMine {
				t.Fatalf("unexpected query: %+v (%v)", query, err)
			}
		})
	}
}

func TestLogTimeQuery(t *testing.T) {
	const start = "2026-01-01T00:00:00Z"
	for _, tc := range []struct {
		name, from, to string
		invalid        bool
	}{
		{name: "omitted"},
		{name: "start only", from: start},
		{name: "end only", to: start},
		{name: "equal instants", from: start, to: "2026-01-01T08:00:00+08:00"},
		{name: "exactly 90 days", from: start, to: "2026-04-01T00:00:00Z"},
		{name: "over 90 days", from: start, to: "2026-04-01T00:00:00.000000001Z", invalid: true},
		{name: "reversed", from: start, to: "2025-12-31T23:59:59Z", invalid: true},
		{name: "malformed start", from: "2026-01-01", invalid: true},
		{name: "malformed end", to: "2026-02-30T00:00:00Z", invalid: true},
		{name: "missing zone", from: "2026-01-01T00:00:00", invalid: true},
		{name: "comma fraction", from: "2026-01-01T00:00:00,5Z", invalid: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			query := logTimeQuery{StartAt: tc.from, EndAt: tc.to}
			err := query.Validate()
			if tc.invalid {
				if err == nil || apperror.As(err).Code != apperror.CodeInvalidArgument {
					t.Fatalf("expected invalid query, got %v", err)
				}
				return
			}
			if err != nil || (query.start == nil) != (tc.from == "") || (query.end == nil) != (tc.to == "") {
				t.Fatalf("unexpected parsed range: %v to %v (%v)", query.start, query.end, err)
			}
		})
	}
}
