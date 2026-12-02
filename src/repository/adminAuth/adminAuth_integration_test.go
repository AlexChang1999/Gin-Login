//go:build integration

package adminAuth

import (
	"database/sql"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"gorm.io/gorm"

	"github.com/AlexChang1999/admin-auth-go/src/tools/database"
)

// 需要真實 MySQL，表要先由 cmd/migrate 建好；DSN 取自 ADMIN_AUTH_TEST_DSN，沒設就略過。每個案例在自己的交易裡跑並 Rollback

const (
	testDSNEnv = "ADMIN_AUTH_TEST_DSN"
	// 長得像 bcrypt 的占位字串，只驗欄位原樣讀回，不經過 bcrypt 驗證
	fakeBcryptHash = "$2a$10$abcdefghijklmnopqrstuuABCDEFGHIJKLMNOPQRSTUVWXYZ01234"
)

// errDupEntry 是 MySQL 違反 UNIQUE 約束的錯誤碼
const errDupEntry = 1062

// newTx 回傳一個交易；測試結束時自動 Rollback 並關閉連線池
func newTx(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := os.Getenv(testDSNEnv)
	if dsn == "" {
		t.Skipf("%s 未設定，略過整合測試", testDSNEnv)
	}
	sqlDB, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	db, err := database.NewGorm(sqlDB)
	if err != nil {
		t.Fatalf("database.NewGorm: %v", err)
	}
	tx := db.Begin()
	if tx.Error != nil {
		t.Fatalf("Begin: %v", tx.Error)
	}
	t.Cleanup(func() { _ = tx.Rollback() })
	return tx
}

// insertAccount 新增 status=1 的帳號。status 固定非 0：repository 的 Select 漏掉該欄時會停在 Go 零值 0，用 0 就看不出漏了
func insertAccount(t *testing.T, tx *gorm.DB, account string) int64 {
	t.Helper()
	res := tx.Exec("INSERT INTO admin_account (account, password_hash, status) VALUES (?, ?, 1)",
		account, fakeBcryptHash)
	if res.Error != nil {
		t.Fatalf("insert admin_account: %v", res.Error)
	}
	var id int64
	if err := tx.Raw("SELECT LAST_INSERT_ID()").Scan(&id).Error; err != nil {
		t.Fatalf("LAST_INSERT_ID: %v", err)
	}
	return id
}

func countSessions(t *testing.T, tx *gorm.DB, tokenHash string) int64 {
	t.Helper()
	var n int64
	if err := tx.Raw("SELECT COUNT(*) FROM admin_session WHERE token_hash = ?", tokenHash).Scan(&n).Error; err != nil {
		t.Fatalf("count admin_session: %v", err)
	}
	return n
}

// ---- GetAccountByAccount ----

func TestIntegrationGetAccountByAccount(t *testing.T) {
	repo := NewRepo()

	t.Run("帳號存在時四個欄位都讀得回來", func(t *testing.T) {
		tx := newTx(t)
		id := insertAccount(t, tx, "it-existing")

		got, found, err := repo.GetAccountByAccount(tx, "it-existing")
		if err != nil || !found {
			t.Fatalf("GetAccountByAccount = (%v, %v, %v), want found", got, found, err)
		}
		if got.ID != id || got.Account != "it-existing" || got.PasswordHash != fakeBcryptHash || got.Status != 1 {
			t.Errorf("got %+v, want id=%d account=it-existing hash=%s status=1", got, id, fakeBcryptHash)
		}
	})

	t.Run("帳號不存在時回 nil, false, nil", func(t *testing.T) {
		tx := newTx(t)

		got, found, err := repo.GetAccountByAccount(tx, "it-missing")
		if got != nil || found || err != nil {
			t.Errorf("GetAccountByAccount = (%v, %v, %v), want (nil, false, nil)", got, found, err)
		}
	})
}

// ---- InsertSession ----

// 契約：寫入的是 UTC 牆上時間，且截到秒；DATETIME(0) 對小數秒是四捨五入，不截會多 1 秒
func TestIntegrationInsertSessionTruncatesToUTCSecond(t *testing.T) {
	tx := newTx(t)
	repo := NewRepo()

	utc8 := time.FixedZone("UTC+8", 8*3600)
	// 小數 .987654321 與 .999999999 四捨五入都會進位：前者進到下一秒，後者連分、時都跟著進
	createTime := time.Date(2026, 11, 30, 15, 4, 5, 987654321, utc8)
	expireTime := time.Date(2026, 11, 30, 23, 59, 59, 999999999, utc8)
	const tokenHash = "it-token-truncate"

	if err := repo.InsertSession(tx, 1, tokenHash, createTime, expireTime); err != nil {
		t.Fatalf("InsertSession: %v", err)
	}

	var create, expire string
	row := tx.Raw("SELECT CAST(create_time AS CHAR), CAST(expire_time AS CHAR) FROM admin_session WHERE token_hash = ?", tokenHash).Row()
	if err := row.Scan(&create, &expire); err != nil {
		t.Fatalf("read back admin_session: %v", err)
	}
	if want := "2026-11-30 07:04:05"; create != want {
		t.Errorf("create_time = %q, want %q", create, want)
	}
	if want := "2026-11-30 15:59:59"; expire != want {
		t.Errorf("expire_time = %q, want %q", expire, want)
	}
}

// ---- DeleteSessionByTokenHash ----

func TestIntegrationDeleteSessionByTokenHash(t *testing.T) {
	repo := NewRepo()
	now := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)

	t.Run("刪掉符合的 session，其他列不動", func(t *testing.T) {
		tx := newTx(t)
		if err := repo.InsertSession(tx, 1, "it-token-delete", now, now.Add(time.Hour)); err != nil {
			t.Fatalf("InsertSession: %v", err)
		}
		if err := repo.InsertSession(tx, 1, "it-token-keep", now, now.Add(time.Hour)); err != nil {
			t.Fatalf("InsertSession: %v", err)
		}

		if err := repo.DeleteSessionByTokenHash(tx, "it-token-delete"); err != nil {
			t.Fatalf("DeleteSessionByTokenHash: %v", err)
		}
		if n := countSessions(t, tx, "it-token-delete"); n != 0 {
			t.Errorf("被刪的 session 還剩 %d 列", n)
		}
		if n := countSessions(t, tx, "it-token-keep"); n != 1 {
			t.Errorf("不相關的 session 剩 %d 列, want 1", n)
		}
	})

	t.Run("刪不存在的 token 不是錯誤", func(t *testing.T) {
		tx := newTx(t)

		if err := repo.DeleteSessionByTokenHash(tx, "it-token-never-inserted"); err != nil {
			t.Errorf("DeleteSessionByTokenHash = %v, want nil", err)
		}
	})
}

// ---- UNIQUE 約束 ----

// 契約：同一個 account、同一個 token_hash 不能寫兩次，由 DB 的 uk_account、uk_token_hash 擔保，只能在真實 MySQL 上驗

func isDupEntry(err error) bool {
	var me *mysql.MySQLError
	return errors.As(err, &me) && me.Number == errDupEntry
}

func TestIntegrationUniqueAccount(t *testing.T) {
	tx := newTx(t)
	insertAccount(t, tx, "it-dup-account")

	err := tx.Exec("INSERT INTO admin_account (account, password_hash, status) VALUES (?, ?, ?)",
		"it-dup-account", fakeBcryptHash, 1).Error
	if !isDupEntry(err) {
		t.Errorf("重複帳號的錯誤 = %v, want MySQL 1062 duplicate entry", err)
	}
}

func TestIntegrationUniqueTokenHash(t *testing.T) {
	tx := newTx(t)
	repo := NewRepo()
	now := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	if err := repo.InsertSession(tx, 1, "it-token-dup", now, now.Add(time.Hour)); err != nil {
		t.Fatalf("InsertSession: %v", err)
	}

	err := repo.InsertSession(tx, 2, "it-token-dup", now, now.Add(time.Hour))
	if !isDupEntry(err) {
		t.Errorf("重複 token_hash 的錯誤 = %v, want MySQL 1062 duplicate entry", err)
	}
}
