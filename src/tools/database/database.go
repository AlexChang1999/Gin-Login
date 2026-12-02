package database

import (
	"database/sql"
	"errors"
	"time"

	"github.com/AlexChang1999/gokit/dbx"
	"github.com/AlexChang1999/gokit/logx"
	mysqldriver "github.com/go-sql-driver/mysql"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const (
	Activity   dbx.Name = "activity"
	ActivityRO dbx.Name = "activity_ro"
)

const slowQuery = 200 * time.Millisecond

// NewGorm 包裝 dbx 已開好的連線池。連線池設定與 Ping 重試都在 dbx，這裡不 Ping；但 gorm 初始化時仍會查一次版本
func NewGorm(sqlDB *sql.DB) (*gorm.DB, error) {
	return gorm.Open(mysql.New(mysql.Config{Conn: sqlDB}), &gorm.Config{
		DisableAutomaticPing: true,
		Logger: logger.NewSlogLogger(logx.L(), logger.Config{
			SlowThreshold:             slowQuery,
			LogLevel:                  logger.Warn,
			IgnoreRecordNotFoundError: true,
			// 只記帶 ? 的 SQL，不把參數（帳號、token 雜湊）寫進 log
			ParameterizedQueries: true,
		}),
	})
}

// RequireUTC 確認 DSN 的 loc 是 UTC（沒設或 loc=UTC 都算）。
// 資料庫的時間欄位存 UTC+0 的牆上時間，driver 寫入 time.Time 時依 loc 轉換，loc 不是 UTC 就會寫成別的時區，session 到期時間因此錯位。
// 錯誤訊息不含 DSN 本身（裡面有密碼），要知道是哪個 DSN 由呼叫端加前綴
func RequireUTC(dsn string) error {
	cfg, err := mysqldriver.ParseDSN(dsn)
	if err != nil {
		return errors.New("DSN cannot be parsed; check its format")
	}
	if cfg.Loc != time.UTC {
		return errors.New("DSN loc must be UTC (omit loc or use loc=UTC): " +
			"session times are written using loc, and the database stores UTC wall-clock time")
	}
	return nil
}
