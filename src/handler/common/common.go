// Package common 組出各 handler 共用的錯誤回應，由 handler 自己 c.JSON 送出
package common

import (
	"errors"
	"strings"

	"github.com/AlexChang1999/gokit/logx"
	"github.com/AlexChang1999/gokit/resp"
	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"

	"github.com/AlexChang1999/admin-auth-go/src/tools/apiprotocol"
)

// FieldError 指名某個欄位出錯（validator 規則表達不了的檢查用），BadRequest 直接採用它的 Code，data 為 "Field: Reason"
type FieldError struct {
	Field  string // json 欄位名
	Code   int
	Reason string // 沒通過的規則，如 "blank"
}

func (e *FieldError) Error() string { return e.Field + ": " + e.Reason }

// BadRequest 把請求解析或驗證失敗轉成回應，並記 warn log。
//   - validator 失敗：fieldCodes 是 json 欄位名 → 狀態碼，多個欄位出錯時取第一個對得上的（依 struct 欄位順序），
//     data 列出全部沒通過的欄位與規則（如 "account: required"）；對不上任何欄位就回 40001
//   - *FieldError：用它自己的 Code
//   - 其他（壞 JSON、空 body、型別不符）：40001 與固定訊息，不外洩 bind 錯誤原文
func BadRequest(c *gin.Context, err error, fieldCodes map[string]int) apiprotocol.APIResponse {
	logx.From(c.Request.Context()).Warn("request validation failed", "path", c.Request.URL.Path, "err", err)
	code, data := classifyParseError(err, fieldCodes)
	return apiprotocol.APIResponse{Data: data, RetStatus: resp.Create(code)}
}

func classifyParseError(err error, fieldCodes map[string]int) (int, string) {
	var fieldErr *FieldError
	if errors.As(err, &fieldErr) {
		return fieldErr.Code, fieldErr.Error()
	}
	var validationErrs validator.ValidationErrors
	if !errors.As(err, &validationErrs) {
		return apiprotocol.Request40001, "JSON 無法解析或欄位型別不符"
	}
	code, matched := apiprotocol.Request40001, false
	parts := make([]string, 0, len(validationErrs))
	for _, field := range validationErrs {
		rule := field.Tag()
		if field.Param() != "" {
			rule += "=" + field.Param()
		}
		// 要先呼叫 ginx.UseJSONFieldNames，Field() 才是 json 名稱，fieldCodes 才對得上
		parts = append(parts, field.Field()+": "+rule)
		if fieldCode, ok := fieldCodes[field.Field()]; ok && !matched {
			code, matched = fieldCode, true
		}
	}
	return code, strings.Join(parts, "; ")
}

// Fail 把 service 的錯誤轉成回應，只回狀態碼，Cause 與資料庫細節不交給呼叫端
func Fail(apiErr *resp.Error) apiprotocol.APIResponse {
	return apiprotocol.APIResponse{RetStatus: resp.Create(apiErr.Code)}
}
