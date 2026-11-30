package audit

import (
	"net/http"
	"testing"
)

func TestResultForStatus(t *testing.T) {
	for _, tc := range []struct {
		status int
		want   string
	}{
		{http.StatusOK, ResultSucceeded},
		{http.StatusNoContent, ResultSucceeded},
		{299, ResultSucceeded},
		{http.StatusMultipleChoices, ResultFailed},
		{http.StatusBadRequest, ResultFailed},
		{http.StatusUnauthorized, ResultDenied},
		{http.StatusForbidden, ResultDenied},
		{http.StatusNotFound, ResultFailed},
		{http.StatusInternalServerError, ResultFailed},
		{http.StatusServiceUnavailable, ResultFailed},
	} {
		if got := resultForStatus(tc.status); got != tc.want {
			t.Errorf("result for %d = %q, want %q", tc.status, got, tc.want)
		}
	}
}
