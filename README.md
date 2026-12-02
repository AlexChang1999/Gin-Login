# admin-auth-go

後台登入、登出服務。以個人共用套件 [gokit](https://github.com/AlexChang1999/gokit)、[Gin](https://github.com/gin-gonic/gin) 與 [GORM](https://gorm.io) 組成，分層與命名依專案慣例：`router → handler → service → repository`，由 `container` 組裝。

## 功能範圍

| 路徑 | 說明 |
|---|---|
| `POST /admin/login` | 驗證帳號密碼，成功就在 cookie 設定 session token |
| `POST /admin/logout` | 刪除 cookie 內 token 對應的 session 並清掉 cookie |
| `GET /healthcheck`、`GET /version` | 維運端點，不寫 request log |

目前**只有登入與登出**。沒有驗證 middleware（沒有任何地方讀取 session）、沒有建立帳號的 API。

## 環境需求

- Go 1.26 以上
- MySQL 8
- gokit 是 private repo，第一次要設定 `go env -w GOPRIVATE=github.com/AlexChang1999/*`，並讓 git 能讀該 repo（`gh auth login` 即可）

## 本機執行

```bash
cp .env.example .env                 # 開發用占位值
docker compose up -d mysql           # 首次啟動只會建 activity 庫並授權，不建資料表
set -a; . ./.env; set +a             # 把 .env 載入 shell（PowerShell 請自行設定環境變數）
go run ./cmd/migrate                 # 依 po 的 gorm tag 建立資料表（MySQL 還沒就緒時會重試）
docker compose exec -T mysql mysql -uadminauth -pdev-app-pass activity < migrations/seed-admin.example.sql
go run .
curl localhost:8080/healthcheck      # OK
```

compose 的初始化腳本只在 MySQL 資料目錄為空時執行，而且只建庫。資料表一律由 `go run ./cmd/migrate` 建立，範例帳號要像上面那樣手動匯入（`-pdev-app-pass` 是 `.env` 裡 `MYSQL_PASSWORD` 的開發預設值，改過就換成你的）。範例帳號是 `admin01`，密碼 `change-me-dev-only`，只能給本機開發用。

```bash
curl -i -X POST localhost:8080/admin/login \
  -H 'Content-Type: application/json' \
  -d '{"account":"admin01","password":"change-me-dev-only"}'
# 回應帶 Set-Cookie: adminSession=...; HttpOnly; SameSite=Lax

curl -i -X POST localhost:8080/admin/logout -b 'adminSession=<上面拿到的 token>'
```

## 設定

`config.json`（工作目錄）是選用的：存在就先讀它，不存在則設定全由環境變數提供，缺必填項時啟動會失敗並指出欄位。環境變數優先於 JSON。範例見 `config.example.json`。

| 環境變數 | 必填 | 說明 |
|---|---|---|
| `PORT` | 是 | 監聽埠 |
| `ACTIVITY_DSN` | 是 | activity 庫的讀寫連線，登入時寫入與登出時刪除 session 用 |
| `ACTIVITY_RO_DSN` | 是 | activity 庫的唯讀連線，查帳號用 |
| `SHUTDOWN` | 否 | 優雅關機等待時間，預設 `15s` |
| `CORS_ORIGINS` | 否 | 允許跨來源的白名單，逗號分隔；留空 = 都不允許，不接受 `*` |
| `ADMIN_SESSION_TTL` | 否 | session 有效時間，預設 `8h` |
| `ADMIN_SESSION_COOKIE` | 否 | 存放 token 的 cookie 名稱，預設 `adminSession` |

## 資料庫與建立第一個管理員

資料表結構的唯一來源是 `src/model/po` 的 gorm tag，由 `go run ./cmd/migrate`（`repository.AutoMigrate`）建立；服務本身啟動時不跑 DDL。`cmd/migrate` 與服務讀同一份設定，只連主庫（`ACTIVITY_DSN`），但設定驗證仍要求 `ACTIVITY_RO_DSN` 有值。兩張表都在 `activity` 庫：

- `admin_account`：帳號、bcrypt 雜湊、狀態（1 啟用、0 停用）。`account` 有唯一鍵。
- `admin_session`：`token_hash`（token 的 SHA-256）、所屬帳號、登入與到期時間（UTC+0）。`token_hash` 有唯一鍵。

沒有建立帳號的 API，帳號要自己寫進資料庫：

1. 產生 bcrypt 雜湊。把下面存成專案外的 `genhash.go`，在專案目錄執行 `go run /path/to/genhash.go '你的密碼'`：

   ```go
   package main

   import (
   	"fmt"
   	"os"

   	"golang.org/x/crypto/bcrypt"
   )

   func main() {
   	hash, err := bcrypt.GenerateFromPassword([]byte(os.Args[1]), bcrypt.DefaultCost)
   	if err != nil {
   		fmt.Fprintln(os.Stderr, err)
   		os.Exit(1)
   	}
   	fmt.Println(string(hash))
   }
   ```

2. 照 `migrations/seed-admin.example.sql` 的格式 `INSERT` 進 `admin_account`。範例檔裡的雜湊只是占位值，不要用在正式環境，也不要把真實雜湊提交進 repo。

停用帳號：把 `admin_account.status` 改成 `0`，該帳號就無法登入。

## 設計說明

- **token**：登入時用 `crypto/rand` 產生 32 bytes，以 base64url 放進 cookie（`HttpOnly`、`SameSite=Lax`、`Path=/`，到期時間等於 session 到期時間）。資料庫只存它的 SHA-256，所以資料庫外洩也拿不到可用的 token。
- **密碼**：bcrypt 比對。密碼不去前後空白，前後空白也可能是密碼的一部分；帳號會去前後空白。
- **錯誤碼不分辨原因**：帳號不存在、密碼錯誤、帳號停用都回 `10003`（HTTP 401），原因只進 log，呼叫端無法用回應探測帳號是否存在。帳號不存在時也會用一組假雜湊做一次 bcrypt 比對，避免用回應時間分辨。
- **登出**：依 token 的雜湊刪除 session；沒帶 cookie、token 不存在或已刪除都回成功（冪等）。資料庫刪除失敗時回錯誤碼，且不清 cookie，讓使用者可以重試。
- **資料庫連線**：帳號查詢走唯讀連線，session 的寫入與刪除走 activity 主庫的交易。
- **時間**：資料庫裡的時間一律 UTC+0。session 的時間由 MySQL driver 依 DSN 的 `loc` 序列化，所以 `ACTIVITY_DSN`、`ACTIVITY_RO_DSN`（整合測試的 `ADMIN_AUTH_TEST_DSN` 也一樣）的 `loc` 只能是 UTC：不設或 `loc=UTC`。服務啟動時會檢查，不是 UTC 就直接結束。
- **路由比對**：路徑區分大小寫，尾斜線也嚴格比對（`/Admin/Login`、`/admin/login/` 都是 404），不會轉址；未知路徑與錯誤的 method 一律回 404 與 405 的錯誤信封。這與先前的 Fiber 版不同，是刻意接受的。`/healthcheck`、`/version` 同時接受 `GET` 與 `HEAD`。

回應格式固定為 `{"data": ..., "retStatus": {"code": 0, "message": "..."}}`，業務失敗的 HTTP 狀態仍是 200（登入被拒的內部狀態是 401，但回應只看 `retStatus.code`）。

| code | 意義 | 備註 |
|---|---|---|
| 0 | 成功 | 沒有 `data` |
| 40001 | 請求內容無法解析：不是合法 JSON、body 為空、欄位型別不符 | 指不出是哪個欄位，`data` 是固定訊息 |
| 10001 | `account` 缺漏，或去掉前後空白後是空的 | `data` 列出沒通過的欄位與規則；兩個欄位都缺時只回這個碼 |
| 10002 | `password` 缺漏或是空字串 | 只有空白不算空，是合法密碼 |
| 10003 | 帳號或密碼錯誤 | 不分辨帳號不存在、密碼錯誤、帳號停用 |
| 50001 | 資料庫連線、交易、寫入或刪除失敗 | 與請求內容無關，可稍後重試 |
| 50002 | 資料庫查詢失敗 | 與請求內容無關，可稍後重試 |

## 已知缺口

- **沒有讀取 session 的 middleware**：`admin_session.expire_time` 目前只是記錄，沒有任何地方檢查到期，也還沒有受保護的路由。
- **cookie 沒有 `Secure` 旗標**：走純 HTTP 時 token 會明文傳送，上線前要加。
- **沒有登入次數限制或帳號鎖定**，可被暴力猜密碼。
- **沒有清除過期 session 的機制**：到期的列會一直留在 `admin_session`。
- 登入被拒時的 warn log 會記下送進來的帳號名稱，包含不存在的帳號。
- `cmd/migrate` 產生的資料表與 repository 的 SQL 只在 MySQL 8.0（拋棄式容器）上驗證過，其他版本（含 MariaDB）沒有測。

## 測試

```bash
go build ./... && go vet ./... && go test -count=1 ./...
```

service 與 handler 的測試用假的依賴，不需要資料庫。

repository 另有整合測試（build tag `integration`），要連真實 MySQL，且資料表要先由 `go run ./cmd/migrate` 建好。DSN 由 `ADMIN_AUTH_TEST_DSN` 提供，沒設定就整組略過；每個案例都在自己的交易裡執行並 Rollback，不留資料：

```bash
ADMIN_AUTH_TEST_DSN='adminauth:dev-app-pass@tcp(127.0.0.1:3306)/activity?charset=utf8mb4'   go test -tags integration -count=1 ./src/repository/...
```

## Swagger

handler 上有 swaggo 註解，但沒有掛 Swagger UI，也沒有提交產生的 `docs/`。需要時：

```bash
go run github.com/swaggo/swag/cmd/swag@v1.16.6 init --parseDependency --parseInternal -o docs
```

## 目錄

```
main.go                      組裝與啟動：logger → 設定 → 狀態碼 → 資料庫 → 依賴注入 → 啟動（優雅關機）
cmd/migrate/                 建表指令：依 po 的 gorm tag 執行 AutoMigrate
migrations/                  seed-admin.example.sql 是範例帳號，要手動匯入
docker/dev-init/             僅限本機開發的 MySQL 初始化
src/
  config/                    設定結構與載入規則
  container/                 組裝 repository → service → handler
  router/                    router.go 的 Register 統一掛載各模組路由
  router/adminAuth/          登入、登出路由
  handler/adminAuth/         登入、登出的請求處理（cookie 在這裡設定與清除）
  handler/common/            共用的錯誤回應組裝
  service/adminAuth/         驗證密碼、建立與刪除 session
  repository/adminAuth/      admin_account、admin_session 的資料存取
  model/{bo,po,enum}/adminAuth/  內部資料結構與常數
  model/dto/input/adminAuth/ 請求結構
  （model 底下的 bo、po、enum、dto/input、dto/output 一律按領域分資料夾，新領域另開一個）
  model/dto/output/<領域>/   回應結構（目前沒有，新增時照 input 的結構放）
  tools/                     apiprotocol（狀態碼）、apiErr、dbhelper、database、corsmw
```
