// Package apiErr 組出 service 層回傳的 *resp.Error：Code 會回給前端，Cause 只進 log
package apiErr

import (
	"fmt"
	"net/http"

	"github.com/AlexChang1999/gokit/logx"
	"github.com/AlexChang1999/gokit/resp"
)

// DB 記錄資料庫錯誤並包成 HTTP 500 的 *resp.Error
func DB(code int, msg string, err error) *resp.Error {
	logx.L().Error(msg, "code", code, "err", err)
	return resp.NewError(http.StatusInternalServerError, code, fmt.Errorf("%s: %w", msg, err))
}
