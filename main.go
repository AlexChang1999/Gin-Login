package main

import (
	"context"
	"log"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	_ "github.com/go-sql-driver/mysql"

	"github.com/AlexChang1999/gokit/dbx"
	"github.com/AlexChang1999/gokit/logx"
	"github.com/AlexChang1999/gokit/resp"

	"github.com/AlexChang1999/admin-auth-go/src/config"
	"github.com/AlexChang1999/admin-auth-go/src/container"
	"github.com/AlexChang1999/admin-auth-go/src/router"
	"github.com/AlexChang1999/admin-auth-go/src/tools/apiprotocol"
	"github.com/AlexChang1999/admin-auth-go/src/tools/corsmw"
	"github.com/AlexChang1999/admin-auth-go/src/tools/database"
	"github.com/AlexChang1999/admin-auth-go/src/tools/ginx"
)

// 預設值給本機開發用，正式建置以 -ldflags "-X main.version=... -X main.commitID=..." 覆寫
var (
	version  = "0.0.0"
	commitID = "dev"
)

const (
	serviceName     = "admin-auth-go"
	defaultShutdown = 15 * time.Second
	configFile      = "config.json"

	defaultSessionTTL    = 8 * time.Hour
	defaultSessionCookie = "adminSession"

	// 回應超過這個時間算慢，RequestLog 會連 response body 一起記
	slowRequest = 500 * time.Millisecond
)

var excludedLogPaths = []string{"/healthcheck", "/version"}

var (
	cfg      *config.Config
	db       *dbx.Pools
	handlers router.Handlers
)

// init 初始化失敗就直接結束行程
func init() {
	logx.Init(logx.Options{JSON: true, Level: slog.LevelInfo})

	var err error
	if cfg, err = config.Load(configFile); err != nil {
		log.Fatal(err)
	}

	if err = resp.Register(apiprotocol.RetStatusCode); err != nil {
		log.Fatal(err)
	}

	gin.SetMode(gin.ReleaseMode)
	if err = ginx.UseJSONFieldNames(); err != nil {
		log.Fatal(err)
	}

	for name, dsn := range map[string]string{"ACTIVITY_DSN": cfg.ActivityDSN, "ACTIVITY_RO_DSN": cfg.ActivityRODSN} {
		if err = database.RequireUTC(dsn); err != nil {
			log.Fatalf("%s: %v", name, err)
		}
	}

	db, err = dbx.Open(context.Background(), "mysql", dbx.Options{},
		dbx.Config{Name: database.Activity, DSN: cfg.ActivityDSN},
		dbx.Config{Name: database.ActivityRO, DSN: cfg.ActivityRODSN, ReadOnly: true},
	)
	if err != nil {
		log.Fatal(err)
	}

	primaryDB, err := db.GetDB(database.Activity)
	if err != nil {
		log.Fatal(err)
	}
	roDB, err := db.GetDB(database.ActivityRO)
	if err != nil {
		log.Fatal(err)
	}
	primary, err := database.NewGorm(primaryDB)
	if err != nil {
		log.Fatal(err)
	}
	ro, err := database.NewGorm(roDB)
	if err != nil {
		log.Fatal(err)
	}

	sessionTTL := cfg.AdminSessionTTL.Std()
	if sessionTTL <= 0 {
		sessionTTL = defaultSessionTTL
	}
	sessionCookie := cfg.AdminSessionCookie
	if sessionCookie == "" {
		sessionCookie = defaultSessionCookie
	}
	handlers = container.New(container.Deps{
		Primary:            primary,
		RO:                 ro,
		AdminSessionTTL:    sessionTTL,
		AdminSessionCookie: sessionCookie,
	})
}

func main() {
	defer func() {
		if err := db.Close(); err != nil {
			logx.L().Error("close databases", "err", err)
		}
	}()

	app := newApp(cfg.CORSOrigins)
	router.Register(app, handlers)

	shutdown := cfg.Shutdown.Std()
	if shutdown <= 0 {
		shutdown = defaultShutdown
	}
	logx.L().Info("admin-auth-go starting", "port", cfg.Port, "version", version, "commitID", commitID)
	if err := ginx.Listen(app, ":"+cfg.Port, shutdown); err != nil {
		logx.L().Error("server stopped", "err", err)
		return
	}
	logx.L().Info("admin-auth-go stopped")
}

// newApp 的 corsOrigins 是允許跨來源的白名單，空 = 都不允許
func newApp(corsOrigins []string) *gin.Engine {
	app := ginx.New()
	app.Use(
		corsmw.New(corsOrigins),
		ginx.BodyLimit(ginx.DefaultBodyLimit),
		ginx.Trace(),
		ginx.Recover(),
		ginx.RequestLog(ginx.LogOptions{SlowThreshold: slowRequest, ExcludePaths: excludedLogPaths}),
	)
	// 維運端點同時開 HEAD，用 HEAD 探活的負載平衡器才拿得到 200
	probe := []string{http.MethodGet, http.MethodHead}
	app.Match(probe, "/healthcheck", ginx.Healthcheck)
	app.Match(probe, "/version", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"Service": serviceName, "Version": version, "CommitID": commitID})
	})
	return app
}
