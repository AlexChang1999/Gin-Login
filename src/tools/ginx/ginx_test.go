package ginx

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"

	"github.com/AlexChang1999/gokit/logx"
)

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)
	if err := UseJSONFieldNames(); err != nil {
		panic(err)
	}
	m.Run()
}

// serve 對 engine 送一個請求，回傳錄下的回應
func serve(app *gin.Engine, req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	app.ServeHTTP(rec, req)
	return rec
}

// ---- Trace ----

// 契約：合格的 X-Trace-Id 原樣沿用，回應 header 與 log context 都帶同一個 id
func TestTrace_ReusesValidIncomingID(t *testing.T) {
	var logs bytes.Buffer
	app := gin.New()
	app.Use(func(c *gin.Context) {
		logger := logx.New(logx.Options{JSON: true, Writer: &logs})
		c.Request = c.Request.WithContext(logx.Into(c.Request.Context(), logger))
	}, Trace())
	app.GET("/x", func(c *gin.Context) {
		logx.From(c.Request.Context()).Info("in handler")
	})

	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.Header.Set(HeaderTraceID, "upstream-Trace_01")
	rec := serve(app, req)

	if got := rec.Header().Get(HeaderTraceID); got != "upstream-Trace_01" {
		t.Errorf("response %s = %q, want the incoming id", HeaderTraceID, got)
	}
	if !strings.Contains(logs.String(), `"traceId":"upstream-Trace_01"`) {
		t.Errorf("handler log %q does not carry the trace id", logs.String())
	}
}

// 契約：合格的 id（1~64 字元、字元集合內）原樣沿用，沒帶、超過 64 字元、含不合格字元的一律重新產生（32 位 hex）。
// 63/64/65 是長度上限的邊界
func TestTrace_ValidatesIncomingID(t *testing.T) {
	tests := []struct {
		name      string
		incoming  string
		wantReuse bool
	}{
		{"沒帶", "", false},
		{"63 字元沿用", strings.Repeat("a", maxTraceIDLen-1), true},
		{"剛好 64 字元沿用", strings.Repeat("a", maxTraceIDLen), true},
		{"65 字元重新產生", strings.Repeat("a", maxTraceIDLen+1), false},
		{"含空白", "bad id", false},
		{"含分號", "id;drop", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app := gin.New()
			app.Use(Trace())
			app.GET("/x", func(c *gin.Context) {})

			req := httptest.NewRequest(http.MethodGet, "/x", nil)
			if tt.incoming != "" {
				req.Header.Set(HeaderTraceID, tt.incoming)
			}
			got := serve(app, req).Header().Get(HeaderTraceID)

			if tt.wantReuse {
				if got != tt.incoming {
					t.Errorf("trace id = %q, want the incoming id %q", got, tt.incoming)
				}
				return
			}
			if got == tt.incoming || len(got) != 32 || strings.Trim(got, "0123456789abcdef") != "" {
				t.Errorf("trace id = %q, want a fresh 32-char hex id", got)
			}
		})
	}
}

// ---- Recover ----

// 契約：handler panic → 500 錯誤信封（code -1、固定訊息），panic 內容不外洩，行程不受影響
func TestRecover_ReturnsEnvelope(t *testing.T) {
	app := gin.New()
	app.Use(Trace(), Recover())
	app.GET("/boom", func(c *gin.Context) { panic("secret internal detail") })

	rec := serve(app, httptest.NewRequest(http.MethodGet, "/boom", nil))

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rec.Code)
	}
	const want = `{"retStatus":{"code":-1,"message":"internal server error"}}`
	if rec.Body.String() != want {
		t.Errorf("body = %s, want %s", rec.Body.String(), want)
	}
}

// ---- NoRoute / NoMethod ----

func fallbackApp() *gin.Engine {
	app := New()
	app.Use(Trace())
	app.GET("/x", func(c *gin.Context) {})
	return app
}

// 契約：對不到路由 → 404 錯誤信封，且帶 trace id。
// 路徑比對嚴格（區分大小寫、尾斜線不同就是不同路徑），不轉址：301/307 沒有信封，也不經過 middleware
func TestNew_UnmatchedPathGives404Envelope(t *testing.T) {
	tests := []struct {
		name string
		path string
	}{
		{"不存在的路徑", "/nope"},
		{"多一個尾斜線", "/x/"},
		{"大小寫不同", "/X"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := serve(fallbackApp(), httptest.NewRequest(http.MethodGet, tt.path, nil))

			if rec.Code != http.StatusNotFound {
				t.Errorf("status = %d, want 404 (Location %q)", rec.Code, rec.Header().Get("Location"))
			}
			const want = `{"retStatus":{"code":-1,"message":"Not Found"}}`
			if rec.Body.String() != want {
				t.Errorf("body = %s, want %s", rec.Body.String(), want)
			}
			if rec.Header().Get(HeaderTraceID) == "" {
				t.Errorf("response has no %s", HeaderTraceID)
			}
		})
	}
}

// 契約：路徑存在但 method 不符 → 405 錯誤信封
func TestNoMethod_Envelope(t *testing.T) {
	rec := serve(fallbackApp(), httptest.NewRequest(http.MethodPost, "/x", nil))

	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("status = %d, want 405", rec.Code)
	}
	const want = `{"retStatus":{"code":-1,"message":"Method Not Allowed"}}`
	if rec.Body.String() != want {
		t.Errorf("body = %s, want %s", rec.Body.String(), want)
	}
}

// ---- BodyLimit ----

// 契約：body 不超過上限可讀完；多 1 byte 就讀取失敗（MaxBytesError）
func TestBodyLimit(t *testing.T) {
	const limit = 8
	tests := []struct {
		name    string
		body    string
		wantErr bool
	}{
		{"剛好等於上限", strings.Repeat("a", limit), false},
		{"超過上限 1 byte", strings.Repeat("a", limit+1), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var readErr error
			app := gin.New()
			app.Use(BodyLimit(limit))
			app.POST("/x", func(c *gin.Context) { _, readErr = io.ReadAll(c.Request.Body) })

			serve(app, httptest.NewRequest(http.MethodPost, "/x", strings.NewReader(tt.body)))

			var tooLarge *http.MaxBytesError
			if got := errors.As(readErr, &tooLarge); got != tt.wantErr {
				t.Errorf("read error = %v, want MaxBytesError: %v", readErr, tt.wantErr)
			}
		})
	}
}

// ---- UseJSONFieldNames ----

// 契約：驗證錯誤的欄位名是 json tag 的名字，不是 Go 欄位名
func TestUseJSONFieldNames(t *testing.T) {
	var req struct {
		AccountName string `json:"account" binding:"required"`
	}
	err := binding.JSON.BindBody([]byte(`{}`), &req)

	var errs validator.ValidationErrors
	if !errors.As(err, &errs) || len(errs) != 1 {
		t.Fatalf("err = %v, want one validator.ValidationErrors entry", err)
	}
	if got := errs[0].Field(); got != "account" {
		t.Errorf("Field() = %q, want the json name %q", got, "account")
	}
}

// ---- listen ----

// 契約：ctx 取消後優雅關機並回 nil；關機前服務確實有在回應
func TestListen_ReturnsNilAfterCancel(t *testing.T) {
	addr := freeAddr(t)
	app := gin.New()
	app.GET("/healthcheck", Healthcheck)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- listen(ctx, app, addr, time.Second) }()

	// 等服務起來：沒有就緒訊號，只能輪詢
	var res *http.Response
	var err error
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if res, err = http.Get("http://" + addr + "/healthcheck"); err == nil {
			break
		}
	}
	if err != nil {
		t.Fatalf("server never became ready: %v", err)
	}
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if string(body) != "OK" {
		t.Errorf("healthcheck body = %q, want OK", body)
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("listen returned %v after cancel, want nil", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("listen did not return after cancel")
	}
}

// 契約：ctx 在服務開始前就取消，也回 nil（關機訊號比啟動早到）
func TestListen_CancelBeforeServing(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if err := listen(ctx, gin.New(), "127.0.0.1:0", time.Second); err != nil {
		t.Errorf("listen returned %v, want nil", err)
	}
}

// 契約：埠被占用立即回 error，不等 ctx
func TestListen_PortInUse(t *testing.T) {
	occupied, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer occupied.Close()

	if err := listen(context.Background(), gin.New(), occupied.Addr().String(), time.Second); err == nil {
		t.Error("listen on an occupied port returned nil, want an error")
	}
}

// freeAddr 取一個目前沒人用的本機位址
func freeAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().String()
}
