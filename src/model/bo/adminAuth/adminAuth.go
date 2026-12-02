package adminAuth

import "time"

// AdminLogin 登入請求，account 已去空白；password 原樣保留，空白也算密碼的一部分
type AdminLogin struct {
	Account  string
	Password string
}

// AdminSession 登入成功發出的 session。Token 只在這一刻拿得到明文，資料庫只存它的雜湊
type AdminSession struct {
	Token     string
	ExpiresAt time.Time // UTC
}
