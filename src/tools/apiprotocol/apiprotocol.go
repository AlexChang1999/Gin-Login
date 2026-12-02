package apiprotocol

import "github.com/AlexChang1999/gokit/resp"

type APIResponse struct {
	Data any `json:"data,omitempty" swaggertype:"object"`
	// RetStatus 回應狀態，code 為 0 代表成功
	RetStatus resp.Status `json:"retStatus"`
}

const (
	// Success 成功碼，訊息由 resp 預先註冊，不在 RetStatusCode 裡
	Success = resp.Success

	// Request40001 整個請求無法解析、指不出欄位；指得出欄位的錯誤改回該欄位自己的碼
	Request40001 = 40001
	// AdminLoginAccount10001 account 缺漏或去掉前後空白後是空的；data 為 "account: <規則>"
	AdminLoginAccount10001 = 10001
	// AdminLoginPassword10002 password 缺漏或是空字串（只有空白不算空）；data 為 "password: <規則>"
	AdminLoginPassword10002 = 10002
	// AdminLoginCredential10003 帳號不存在、密碼錯誤、帳號停用都回這個碼，不讓呼叫端分辨
	AdminLoginCredential10003 = 10003

	// Database50001 資料庫連線、交易、寫入或刪除失敗
	Database50001 = 50001
	// Database50002 資料庫查詢失敗
	Database50002 = 50002
)

var RetStatusCode = map[int]string{
	Request40001:              "請求內容無法解析（不是合法 JSON、body 為空或欄位型別不符）",
	AdminLoginAccount10001:    "account 欄位缺漏或為空白",
	AdminLoginPassword10002:   "password 欄位缺漏或為空字串",
	AdminLoginCredential10003: "帳號或密碼錯誤",

	Database50001: "資料庫連線、交易、寫入或刪除失敗（與請求內容無關，可稍後重試）",
	Database50002: "資料庫查詢失敗（與請求內容無關，可稍後重試）",
}
