package corsmw

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

const allowMethods = "GET, POST, HEAD, PUT, DELETE, PATCH"

// allowHeaders 要有 Content-Type：application/json 不在 CORS 預設允許的標頭內，少了瀏覽器的 preflight 會擋下 JSON 請求
const allowHeaders = "Origin, Content-Type, Accept, Authorization"

// New 只對 origins 內的來源回填 Access-Control-Allow-Origin（比對不分大小寫，回填請求原本的 Origin）。
// 白名單外的請求照常處理（不回 403），只是不帶該標頭。origins 為空時完全不介入
func New(origins []string) gin.HandlerFunc {
	if len(origins) == 0 {
		return func(c *gin.Context) { c.Next() }
	}
	allowed := make(map[string]struct{}, len(origins))
	for _, origin := range origins {
		allowed[strings.ToLower(origin)] = struct{}{}
	}

	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if origin == "" {
			c.Header("Vary", "Origin")
			c.Next()
			return
		}
		isPreflight := c.Request.Method == http.MethodOptions && c.GetHeader("Access-Control-Request-Method") != ""
		if c.Request.Method == http.MethodOptions && !isPreflight {
			// 沒帶 Access-Control-Request-Method 的 OPTIONS 不是 preflight，不在 CORS 範圍內
			c.Header("Vary", "Origin")
			c.Next()
			return
		}

		if _, ok := allowed[strings.ToLower(origin)]; ok {
			c.Header("Access-Control-Allow-Origin", origin)
		}
		if !isPreflight {
			c.Header("Vary", "Origin")
			c.Next()
			return
		}
		c.Header("Vary", "Access-Control-Request-Method, Access-Control-Request-Headers, Origin")
		c.Header("Access-Control-Allow-Methods", allowMethods)
		c.Header("Access-Control-Allow-Headers", allowHeaders)
		c.AbortWithStatus(http.StatusNoContent)
	}
}
