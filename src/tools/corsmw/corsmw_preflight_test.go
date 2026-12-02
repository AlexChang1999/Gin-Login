package corsmw

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// preflight 對只註冊了 POST 的路徑送 OPTIONS，與正式 app 一樣開 HandleMethodNotAllowed
func preflight(origins []string, origin string) *httptest.ResponseRecorder {
	app := gin.New()
	app.HandleMethodNotAllowed = true
	app.Use(New(origins))
	app.POST("/x", func(c *gin.Context) { c.Status(http.StatusOK) })

	req := httptest.NewRequest(http.MethodOptions, "/x", nil)
	req.Header.Set("Origin", origin)
	req.Header.Set("Access-Control-Request-Method", http.MethodPost)
	rec := httptest.NewRecorder()
	app.ServeHTTP(rec, req)
	return rec
}

// 契約：白名單內來源的 preflight 在只註冊 POST 的路徑上也由 middleware 先接手，回 204、回填來源，
// 並允許 Content-Type（application/json 不在 CORS 預設允許的標頭內）
func TestNew_PreflightFromListedOrigin(t *testing.T) {
	rec := preflight([]string{"https://admin.example.com"}, "https://admin.example.com")

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", rec.Code)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "https://admin.example.com" {
		t.Errorf("Allow-Origin = %q, want it echoed", got)
	}
	if got := rec.Header().Get("Access-Control-Allow-Headers"); !listHas(got, "Content-Type") {
		t.Errorf("Allow-Headers = %q, want it to include Content-Type", got)
	}
}

// listHas 回報逗號分隔的標頭值是否含 want（不分大小寫）
func listHas(header, want string) bool {
	for _, item := range strings.Split(header, ",") {
		if strings.EqualFold(strings.TrimSpace(item), want) {
			return true
		}
	}
	return false
}
