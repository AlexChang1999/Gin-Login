package common

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/AlexChang1999/gokit/resp"
	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"

	"github.com/AlexChang1999/admin-auth-go/src/tools/apiprotocol"
	"github.com/AlexChang1999/admin-auth-go/src/tools/ginx"
)

func TestMain(m *testing.M) {
	if err := resp.Register(apiprotocol.RetStatusCode); err != nil {
		panic(err)
	}
	gin.SetMode(gin.TestMode)
	if err := ginx.UseJSONFieldNames(); err != nil {
		panic(err)
	}
	m.Run()
}

// Fail 只回 service 錯誤的狀態碼，不帶 data、不洩漏 Cause
func TestFail(t *testing.T) {
	apiErr := resp.NewError(http.StatusInternalServerError, apiprotocol.Database50001, errors.New("內部細節"))

	got := Fail(apiErr)

	if got.RetStatus.Code != apiprotocol.Database50001 {
		t.Errorf("code = %d, want %d", got.RetStatus.Code, apiprotocol.Database50001)
	}
	if got.Data != nil {
		t.Errorf("data = %v, want none", got.Data)
	}
}

// BadRequest 回出錯欄位的碼：validator 錯誤取 fieldCodes 裡第一個對得上的欄位，data 列出全部欄位與規則；
// 對不上、bind 失敗回 40001（bind 失敗只給固定訊息、原文只進 log）；*FieldError 用自己的碼
func TestBadRequest(t *testing.T) {
	// 用真的 binding 產生 validator.ValidationErrors：account 缺少、password 太短
	var req struct {
		Account  string `json:"account" binding:"required"`
		Password string `json:"password" binding:"min=8"`
	}
	validateErr := binding.JSON.BindBody([]byte(`{"password":"short"}`), &req)
	if validateErr == nil {
		t.Fatal("binding passed, want validation errors")
	}
	bothCodes := map[string]int{"account": apiprotocol.AdminLoginAccount10001, "password": apiprotocol.AdminLoginPassword10002}
	tests := []struct {
		name       string
		err        error
		fieldCodes map[string]int
		wantCode   int
		wantData   string
	}{
		{"兩個欄位都出錯，取先對得上的 account", validateErr, bothCodes,
			apiprotocol.AdminLoginAccount10001, "account: required; password: min=8"},
		{"只有 password 對得上就回 password 的碼", validateErr, map[string]int{"password": apiprotocol.AdminLoginPassword10002},
			apiprotocol.AdminLoginPassword10002, "account: required; password: min=8"},
		{"對不上任何欄位回 40001，data 仍列欄位", validateErr, nil,
			apiprotocol.Request40001, "account: required; password: min=8"},
		{"bind 失敗不外洩原文", errors.New("validate: bind body: invalid character"), bothCodes,
			apiprotocol.Request40001, "JSON 無法解析或欄位型別不符"},
		{"FieldError 用自己的碼", &FieldError{Field: "account", Code: apiprotocol.AdminLoginAccount10001, Reason: "blank"}, nil,
			apiprotocol.AdminLoginAccount10001, "account: blank"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app := gin.New()
			app.GET("/x", func(c *gin.Context) {
				c.JSON(http.StatusOK, BadRequest(c, tt.err, tt.fieldCodes))
			})
			rec := httptest.NewRecorder()
			app.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/x", nil))

			var got struct {
				Data      string `json:"data"`
				RetStatus struct {
					Code int `json:"code"`
				} `json:"retStatus"`
			}
			if err := json.NewDecoder(rec.Result().Body).Decode(&got); err != nil {
				t.Fatalf("decode body: %v", err)
			}
			if got.RetStatus.Code != tt.wantCode || got.Data != tt.wantData {
				t.Errorf("(code, data) = (%d, %q), want (%d, %q)", got.RetStatus.Code, got.Data, tt.wantCode, tt.wantData)
			}
		})
	}
}
