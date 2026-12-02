package router_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/AlexChang1999/gokit/resp"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/AlexChang1999/admin-auth-go/src/container"
	"github.com/AlexChang1999/admin-auth-go/src/router"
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

// 契約：container.New 組出的 handler 經 router.Register 掛上 POST /admin/login 與 /admin/logout，回應是 apiprotocol 信封。
// 兩條請求都在碰資料庫之前就結束（壞 JSON、沒帶 cookie），所以 *gorm.DB 給空值即可
func TestRegister_AdminAuthRoutesAreWired(t *testing.T) {
	app := gin.New()
	router.Register(app, container.New(container.Deps{
		Primary: &gorm.DB{}, RO: &gorm.DB{},
		AdminSessionTTL: time.Hour, AdminSessionCookie: "adminSession",
	}))

	tests := []struct {
		name     string
		path     string
		body     string
		wantCode int
	}{
		{"login 壞 JSON → 40001", "/admin/login", `{`, apiprotocol.Request40001},
		{"logout 沒帶 cookie → 成功", "/admin/logout", ``, apiprotocol.Success},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, tt.path, strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			app.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("http status = %d, want 200 (route not registered?)", rec.Code)
			}
			var out struct {
				RetStatus struct {
					Code int `json:"code"`
				} `json:"retStatus"`
			}
			if err := json.NewDecoder(rec.Body).Decode(&out); err != nil {
				t.Fatalf("response is not the apiprotocol envelope: %v", err)
			}
			if out.RetStatus.Code != tt.wantCode {
				t.Errorf("retStatus.code = %d, want %d", out.RetStatus.Code, tt.wantCode)
			}
		})
	}
}
