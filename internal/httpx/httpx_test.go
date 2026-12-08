package httpx

import (
	"net/http/httptest"
	"testing"
	"time"

	"github.com/v3danth/free-chat/internal/apperr"
)

// An error that names a date sends it, so the sign-in card can say when
// the account was deleted, and when it is erased for good once that is
// set; any other error sends no date at all.
func TestErrorSendsItsDateOnlyWhenItHasOne(t *testing.T) {
	deleted := &apperr.Error{Kind: apperr.Forbidden, Msg: "deleted", Code: "account_deleted", At: time.Date(2026, 12, 7, 9, 30, 0, 0, time.UTC)}
	erased := *deleted
	erased.EraseAt = deleted.At.AddDate(0, 0, 28)
	for _, tc := range []struct {
		err  error
		want string
	}{
		{deleted, `{"error":"deleted","code":"account_deleted","at":"2026-12-07T09:30:00Z"}`},
		{&erased, `{"error":"deleted","code":"account_deleted","at":"2026-12-07T09:30:00Z","erase_at":"2027-01-04T09:30:00Z"}`},
		{apperr.New(apperr.Invalid, "bad"), `{"error":"bad"}`},
	} {
		rec := httptest.NewRecorder()
		Error(rec, tc.err)
		if got := rec.Body.String(); got != tc.want+"\n" {
			t.Errorf("body = %q, want %q", got, tc.want)
		}
	}
}
