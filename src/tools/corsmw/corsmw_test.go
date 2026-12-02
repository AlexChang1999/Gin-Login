package corsmw

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func init() { gin.SetMode(gin.TestMode) }

// allowOriginFor 對掛了 New(origins) 的 app 送一個帶 Origin 的 GET，回傳回應的 Access-Control-Allow-Origin
func allowOriginFor(t *testing.T, origins []string, origin string) string {
	t.Helper()
	app := gin.New()
	app.Use(New(origins))
	app.GET("/x", func(c *gin.Context) { c.Status(http.StatusOK) })

	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.Header.Set("Origin", origin)
	rec := httptest.NewRecorder()
	app.ServeHTTP(rec, req)
	res := rec.Result()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("http status = %d, want 200 (CORS only withholds headers, it must not block the request)", res.StatusCode)
	}
	return res.Header.Get("Access-Control-Allow-Origin")
}

// 契約：沒設白名單就不允許任何來源（尤其不能退化成 "*"）
func TestNew_EmptyAllowsNoOrigin(t *testing.T) {
	for _, origins := range [][]string{nil, {}} {
		if got := allowOriginFor(t, origins, "https://evil.example"); got != "" {
			t.Errorf("origins=%v: Access-Control-Allow-Origin = %q, want empty", origins, got)
		}
	}
}

// 契約：白名單內的來源會被回填，白名單外的不會，也不會變成 "*"；白名單外的請求照常處理，不會變成 405 或其他狀態
func TestNew_AllowsOnlyListedOrigins(t *testing.T) {
	origins := []string{"https://admin.example.com"}
	tests := []struct {
		name      string
		origin    string
		preflight bool
		want      string
	}{
		{"白名單內的一般請求", "https://admin.example.com", false, "https://admin.example.com"},
		{"白名單外的一般請求", "https://evil.example", false, ""},
		{"白名單外的 preflight", "https://evil.example", true, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got string
			if tt.preflight {
				rec := preflight(origins, tt.origin)
				if rec.Code != http.StatusNoContent {
					t.Fatalf("preflight status = %d, want 204", rec.Code)
				}
				got = rec.Header().Get("Access-Control-Allow-Origin")
			} else {
				got = allowOriginFor(t, origins, tt.origin)
			}
			if got != tt.want {
				t.Errorf("Access-Control-Allow-Origin = %q, want %q", got, tt.want)
			}
		})
	}
}
