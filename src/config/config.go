package config

import "github.com/AlexChang1999/gokit/configx"

type Config struct {
	Port     string           `json:"port" env:"PORT" validate:"required"` // 監聽埠，不含冒號，例如 8080
	Shutdown configx.Duration `json:"shutdown" env:"SHUTDOWN"`             // 優雅關機等待時間，<= 0 時用預設

	ActivityDSN   string `json:"activityDsn" env:"ACTIVITY_DSN" validate:"required"`      // 主庫，寫入與交易
	ActivityRODSN string `json:"activityRoDsn" env:"ACTIVITY_RO_DSN" validate:"required"` // 唯讀庫，查詢

	// 允許跨來源呼叫的來源白名單，環境變數用逗號分隔；留空 = 不允許任何跨來源，且不接受 "*"
	CORSOrigins []string `json:"corsOrigins" env:"CORS_ORIGINS" validate:"dive,ne=*"`

	// 後台登入 session；沒設定（TTL <= 0、cookie 名稱空字串）時 main 套用預設值
	AdminSessionTTL    configx.Duration `json:"adminSessionTtl" env:"ADMIN_SESSION_TTL"`
	AdminSessionCookie string           `json:"adminSessionCookie" env:"ADMIN_SESSION_COOKIE"`
}
