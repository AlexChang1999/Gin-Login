// Package ginx 放 Gin 服務共用的零件；錯誤一律以 resp.Body 的形狀回給呼叫端
package ginx

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"reflect"
	"runtime/debug"
	"strings"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"

	"github.com/AlexChang1999/gokit/logx"
	"github.com/AlexChang1999/gokit/resp"
)

const HeaderTraceID = "X-Trace-Id"

// 外部帶進來的 trace id 超過這個長度就不採用，避免垃圾塞進每一行 log
const maxTraceIDLen = 64

const DefaultBodyLimit = 4 << 20

// 慢速連線只送一半 header 會一直占著連線，所以要有上限
const readHeaderTimeout = 10 * time.Second

// readTimeout 涵蓋讀完整個請求（含 body），要大於 readHeaderTimeout
const readTimeout = 30 * time.Second

const idleTimeout = 60 * time.Second

// 錯誤信封的 code：不是 resp.Error 的錯誤沒有業務狀態碼，統一用 -1
const errorCode = -1

// New 建立 Engine，並把 404/405 接到錯誤信封。
// 路徑比對是嚴格的：區分大小寫、尾斜線不同就是不同路徑（`/x/` 打不到 `/x`），一律回 404 信封，不做 301/307 轉址，
// 因為轉址的回應沒有信封也沒有 trace id
func New() *gin.Engine {
	app := gin.New()
	app.HandleMethodNotAllowed = true
	app.RedirectTrailingSlash = false
	app.NoRoute(NoRoute)
	app.NoMethod(NoMethod)
	return app
}

// Trace 沿用請求 header 帶來的 trace id（方便跨服務串接），沒帶或不合格就產生新的；
// 寫回回應 header，並掛到 c.Request.Context() 的 logger 上
func Trace() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.GetHeader(HeaderTraceID)
		if !validTraceID(id) {
			id = newTraceID()
		}
		c.Header(HeaderTraceID, id)
		c.Request = c.Request.WithContext(logx.With(c.Request.Context(), "traceId", id))
		c.Next()
	}
}

func newTraceID() string {
	var b [16]byte
	_, _ = rand.Read(b[:]) // crypto/rand.Read 不會回錯誤（Go 1.24 起失敗會直接中止程式）
	return hex.EncodeToString(b[:])
}

func validTraceID(id string) bool {
	if id == "" || len(id) > maxTraceIDLen {
		return false
	}
	for _, r := range id {
		ok := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_'
		if !ok {
			return false
		}
	}
	return true
}

// Recover 攔住 handler 的 panic，記下堆疊並回 500 錯誤信封；要排在 Trace 之後，panic 的 log 才會帶 traceId
func Recover() gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if r := recover(); r != nil {
				logx.From(c.Request.Context()).Error("panic recovered",
					"panic", r,
					"method", c.Request.Method,
					"path", c.Request.URL.Path,
					"stack", string(debug.Stack()),
				)
				c.AbortWithStatusJSON(http.StatusInternalServerError, errorBody("internal server error"))
			}
		}()
		c.Next()
	}
}

func NoRoute(c *gin.Context) { reject(c, http.StatusNotFound, "Not Found") }

// NoMethod 要先把 Engine.HandleMethodNotAllowed 設成 true 才會被呼叫
func NoMethod(c *gin.Context) { reject(c, http.StatusMethodNotAllowed, "Method Not Allowed") }

func reject(c *gin.Context, status int, message string) {
	logx.From(c.Request.Context()).Warn("request rejected",
		"status", status, "method", c.Request.Method, "path", c.Request.URL.Path)
	c.JSON(status, errorBody(message))
}

// errorBody 的訊息只放固定字串，錯誤原文只進 log，避免洩漏內部細節
func errorBody(message string) resp.Body {
	return resp.Body{RetStatus: resp.Status{Code: errorCode, Message: message}}
}

// BodyLimit 限制 request body 最多 n bytes。超過時 body 讀取（含 ShouldBindJSON）會失敗；
// 這裡不回 413，由 handler 當一般的解析失敗處理
func BodyLimit(n int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, n)
		c.Next()
	}
}

func Healthcheck(c *gin.Context) { c.String(http.StatusOK, "OK") }

// UseJSONFieldNames 讓驗證錯誤用 json tag 的名字，不是 Go 欄位名。
// 要在第一次驗證之前呼叫：validator 會快取 struct 資訊，之後再改不會生效
func UseJSONFieldNames() error {
	engine, ok := binding.Validator.Engine().(*validator.Validate)
	if !ok {
		return fmt.Errorf("ginx: binding validator is %T, want *validator.Validate", binding.Validator.Engine())
	}
	engine.RegisterTagNameFunc(func(f reflect.StructField) string {
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if name == "" || name == "-" {
			return f.Name
		}
		return name
	})
	return nil
}

// Listen 啟動服務，收到 SIGINT / SIGTERM 時優雅關機，最多等 shutdownTimeout。正常關機回 nil，埠被占用等啟動失敗立即回 error
func Listen(h http.Handler, addr string, shutdownTimeout time.Duration) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return listen(ctx, h, addr, shutdownTimeout)
}

// listen 是 Listen 去掉訊號處理的版本，ctx 被取消就關機
func listen(ctx context.Context, h http.Handler, addr string, shutdownTimeout time.Duration) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	srv := &http.Server{
		Handler:           h,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		IdleTimeout:       idleTimeout,
	}
	errCh := make(chan error, 1)
	go func() { errCh <- srv.Serve(ln) }()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}

	// 關機用新的 context：原本那個已經被取消了，沿用會讓關機立刻逾時
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("ginx: shutdown did not finish within %v: %w", shutdownTimeout, err)
	}
	if err := <-errCh; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
