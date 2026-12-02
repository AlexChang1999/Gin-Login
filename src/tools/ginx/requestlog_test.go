package ginx

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/AlexChang1999/gokit/logx"
)

// logApp 建一個掛了 RequestLog 的 engine，log 寫進回傳的 buffer。
// logger 直接放進 request context，不動全域 logger
func logApp(o LogOptions, h gin.HandlerFunc) (*gin.Engine, *bytes.Buffer) {
	buf := &bytes.Buffer{}
	logger := slog.New(slog.NewJSONHandler(buf, nil))
	app := New()
	app.Use(func(c *gin.Context) {
		c.Request = c.Request.WithContext(logx.Into(c.Request.Context(), logger))
	}, RequestLog(o))
	app.Any("/*path", h)
	return app, buf
}

// logLines 把 buffer 裡每一行 JSON log 解成 map
func logLines(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()
	var lines []map[string]any
	for raw := range strings.SplitSeq(strings.TrimSpace(buf.String()), "\n") {
		if raw == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(raw), &m); err != nil {
			t.Fatalf("log line is not JSON: %q: %v", raw, err)
		}
		lines = append(lines, m)
	}
	return lines
}

func respond(c *gin.Context) { c.String(http.StatusOK, "hello") }

// 契約：回應超過 SlowThreshold 才記 response body（慢請求才需要追內容）；
// SlowThreshold <= 0 代表不記，再慢也一樣；無論記不記，回應都原樣送給 client
func TestRequestLog_ResponseBodyOnlyWhenSlow(t *testing.T) {
	tests := []struct {
		name      string
		threshold time.Duration
		wantBody  bool
	}{
		{"沒超過門檻不記", time.Hour, false},
		{"超過門檻記", time.Millisecond, true},
		{"門檻 0 不記", 0, false},
		{"門檻為負不記", -time.Second, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			slow := func(c *gin.Context) {
				time.Sleep(5 * time.Millisecond)
				c.String(http.StatusOK, "hello")
			}
			app, buf := logApp(LogOptions{SlowThreshold: tt.threshold}, slow)

			rec := serve(app, httptest.NewRequest(http.MethodGet, "/ping", nil))

			if rec.Code != http.StatusOK || rec.Body.String() != "hello" {
				t.Fatalf("client got %d %q, want 200 \"hello\"", rec.Code, rec.Body.String())
			}
			logged := false
			for _, line := range logLines(t, buf) {
				if body, ok := line["response"]; ok {
					logged = true
					if body != "hello" {
						t.Errorf("logged response = %v, want hello", body)
					}
				}
			}
			if logged != tt.wantBody {
				t.Errorf("response body logged = %v, want %v: %s", logged, tt.wantBody, buf)
			}
		})
	}
}

// 契約：排除路徑（含底下的子路徑）不寫 log，但請求照常處理；不在清單裡的路徑照常記
func TestRequestLog_ExcludedPaths(t *testing.T) {
	tests := []struct {
		path    string
		wantLog bool
	}{
		{"/healthcheck", false},
		{"/healthcheck/deep", false},
		{"/version", false},
		{"/admin/login", true},
		{"/x/healthcheck", true}, // 前綴比對，不是包含比對
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			app, buf := logApp(LogOptions{ExcludePaths: []string{"/healthcheck", "/version"}}, respond)

			rec := serve(app, httptest.NewRequest(http.MethodGet, tt.path, nil))

			if rec.Code != http.StatusOK || rec.Body.String() != "hello" {
				t.Fatalf("response = %d %q, want 200 hello", rec.Code, rec.Body.String())
			}
			if got := buf.Len() > 0; got != tt.wantLog {
				t.Errorf("logged = %v, want %v: %s", got, tt.wantLog, buf)
			}
		})
	}
}

// 契約：request body（登入的密碼）絕不進 log，即使是慢請求
func TestRequestLog_NeverLogsRequestBody(t *testing.T) {
	slow := func(c *gin.Context) {
		time.Sleep(5 * time.Millisecond)
		c.String(http.StatusOK, "ok")
	}
	app, buf := logApp(LogOptions{SlowThreshold: time.Millisecond}, slow)

	req := httptest.NewRequest(http.MethodPost, "/admin/login", strings.NewReader(`{"password":"s3cret-pw"}`))
	serve(app, req)

	if strings.Contains(buf.String(), "s3cret-pw") {
		t.Errorf("request body leaked into log: %s", buf)
	}
}
