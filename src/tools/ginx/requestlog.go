package ginx

import (
	"bytes"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/AlexChang1999/gokit/logx"
)

type LogOptions struct {
	// SlowThreshold 是慢回應的門檻，超過的回應多記 response body。<= 0 表示永遠不記 response body
	SlowThreshold time.Duration
	// ExcludePaths 以前綴比對，所以 /healthcheck 底下的路徑也不記
	ExcludePaths []string
}

type bodyRecorder struct {
	gin.ResponseWriter
	body bytes.Buffer
}

func (w *bodyRecorder) Write(b []byte) (int, error) {
	w.body.Write(b)
	return w.ResponseWriter.Write(b)
}

func (w *bodyRecorder) WriteString(s string) (int, error) {
	w.body.WriteString(s)
	return w.ResponseWriter.WriteString(s)
}

// RequestLog 記錄每個請求的進出，log 用 c.Request.Context() 上的 logger，所以要掛在 Trace 之後才帶 traceId。
// 不記 request body：登入請求帶有密碼，不該進 log
func RequestLog(o LogOptions) gin.HandlerFunc {
	return func(c *gin.Context) {
		path := c.Request.URL.Path
		if hasAnyPrefix(path, o.ExcludePaths) {
			c.Next()
			return
		}
		start := time.Now()
		l := logx.From(c.Request.Context())
		scheme := "http"
		if c.Request.TLS != nil {
			scheme = "https"
		}
		fullURL := scheme + "://" + c.Request.Host + c.Request.RequestURI
		l.Info("Request Info",
			"method", c.Request.Method,
			"fullURL", fullURL,
			"path", path,
		)
		recorder := &bodyRecorder{ResponseWriter: c.Writer}
		c.Writer = recorder
		c.Next()
		latency := time.Since(start)
		if o.SlowThreshold > 0 && latency > o.SlowThreshold {
			l.Info("[SLOW] Response Info",
				"method", c.Request.Method,
				"fullURL", fullURL,
				"path", path,
				"response", recorder.body.String(),
				"latency_seconds", latency.Seconds(),
			)
		} else {
			l.Info("Response Info",
				"method", c.Request.Method,
				"fullURL", fullURL,
				"path", path,
				"latency_seconds", latency.Seconds(),
			)
		}
	}
}

func hasAnyPrefix(s string, prefixes []string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}
