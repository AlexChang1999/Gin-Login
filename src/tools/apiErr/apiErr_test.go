package apiErr_test

import (
	"errors"
	"net/http"
	"testing"

	"github.com/AlexChang1999/admin-auth-go/src/tools/apiErr"
	"github.com/AlexChang1999/admin-auth-go/src/tools/apiprotocol"
)

func TestDB(t *testing.T) {
	cause := errors.New("connection refused")
	got := apiErr.DB(apiprotocol.Database50002, "查詢失敗", cause)

	if got.HTTPStatus != http.StatusInternalServerError {
		t.Errorf("HTTPStatus = %d, want 500", got.HTTPStatus)
	}
	if got.Code != apiprotocol.Database50002 {
		t.Errorf("Code = %d, want %d", got.Code, apiprotocol.Database50002)
	}
	if !errors.Is(got.Cause, cause) {
		t.Errorf("Cause 應能 errors.Is 到原始錯誤，got %v", got.Cause)
	}
	if want := "查詢失敗: connection refused"; got.Cause.Error() != want {
		t.Errorf("Cause = %q, want %q", got.Cause.Error(), want)
	}
}
