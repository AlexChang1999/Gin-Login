// Command migrate 依 po 的 gorm tag 建立或補齊資料表。服務啟動時不跑 DDL，結構變更只走這裡。
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	_ "github.com/go-sql-driver/mysql"

	"github.com/AlexChang1999/gokit/dbx"
	"github.com/AlexChang1999/gokit/logx"

	"github.com/AlexChang1999/admin-auth-go/src/config"
	"github.com/AlexChang1999/admin-auth-go/src/repository"
	"github.com/AlexChang1999/admin-auth-go/src/tools/database"
)

const configFile = "config.json"

func main() {
	logx.Init(logx.Options{JSON: true, Level: slog.LevelInfo})
	if err := run(); err != nil {
		logx.L().Error("migrate failed", "err", err)
		os.Exit(1)
	}
	logx.L().Info("migrate done")
}

func run() error {
	cfg, err := config.Load(configFile)
	if err != nil {
		return err
	}

	// 只開主庫：DDL 不能走唯讀庫
	pools, err := dbx.Open(context.Background(), "mysql", dbx.Options{},
		dbx.Config{Name: database.Activity, DSN: cfg.ActivityDSN},
	)
	if err != nil {
		return err
	}
	defer func() {
		if err := pools.Close(); err != nil {
			logx.L().Error("close databases", "err", err)
		}
	}()

	sqlDB, err := pools.GetDB(database.Activity)
	if err != nil {
		return err
	}
	gormDB, err := database.NewGorm(sqlDB)
	if err != nil {
		return err
	}
	if err := repository.AutoMigrate(gormDB); err != nil {
		return fmt.Errorf("auto migrate: %w", err)
	}
	return nil
}
