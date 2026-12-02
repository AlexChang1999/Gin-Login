package adminAuth

import (
	"database/sql"
	"encoding/base64"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	adminAuthBo "github.com/AlexChang1999/admin-auth-go/src/model/bo/adminAuth"
	adminAuthEnum "github.com/AlexChang1999/admin-auth-go/src/model/enum/adminAuth"
	adminAuthPo "github.com/AlexChang1999/admin-auth-go/src/model/po/adminAuth"
	adminAuthRepo "github.com/AlexChang1999/admin-auth-go/src/repository/adminAuth"
	"github.com/AlexChang1999/admin-auth-go/src/tools/apiprotocol"
)

// 資料庫錯誤與登入被拒都會寫 log，預設丟掉免得洗版
func TestMain(m *testing.M) {
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	os.Exit(m.Run())
}

const testPassword = "correct-horse"

var (
	fixedNow = time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	testTTL  = 8 * time.Hour
)

// ---- fakes ----

// fakeRepo 只實作 service 會用到的三個方法；內嵌的 nil 介面讓其他方法一被呼叫就 panic
type fakeRepo struct {
	adminAuthRepo.IRepo

	account    *adminAuthPo.AdminAccount // nil = 帳號不存在
	getErr     error
	insertErr  error
	deleteErr  error
	getAccount []string

	inserts []insertedSession
	deletes []string

	// 各方法收到的 handle，用來確認讀走唯讀庫、寫走交易
	getDBs, insertDBs, deleteDBs []*gorm.DB
}

type insertedSession struct {
	adminID             int64
	tokenHash           string
	createTime, expTime time.Time
}

func (f *fakeRepo) GetAccountByAccount(_db *gorm.DB, account string) (*adminAuthPo.AdminAccount, bool, error) {
	f.getDBs = append(f.getDBs, _db)
	f.getAccount = append(f.getAccount, account)
	return f.account, f.account != nil, f.getErr
}

func (f *fakeRepo) InsertSession(_db *gorm.DB, adminID int64, tokenHash string, createTime, expireTime time.Time) error {
	f.insertDBs = append(f.insertDBs, _db)
	f.inserts = append(f.inserts, insertedSession{adminID, tokenHash, createTime, expireTime})
	return f.insertErr
}

func (f *fakeRepo) DeleteSessionByTokenHash(_db *gorm.DB, tokenHash string) error {
	f.deleteDBs = append(f.deleteDBs, _db)
	f.deletes = append(f.deletes, tokenHash)
	return f.deleteErr
}

// fakeTransactor 照真實行為：Transaction 的 fn 回錯誤即回滾，否則提交；固定把 tx 交給 fn
type fakeTransactor struct {
	tx *gorm.DB

	txCalls    int
	committed  bool
	rolledBack bool
}

func (f *fakeTransactor) Transaction(fc func(*gorm.DB) error, _ ...*sql.TxOptions) error {
	f.txCalls++
	if err := fc(f.tx); err != nil {
		f.rolledBack = true
		return err
	}
	f.committed = true
	return nil
}

// newTestService 的 ro 與 tx 是兩個不同的指標，測試靠指標比對確認 service 用對了連線
func newTestService(repo *fakeRepo) (*service, *fakeTransactor) {
	primary := &fakeTransactor{tx: &gorm.DB{}}
	return &service{
		repo: repo, primary: primary, ro: &gorm.DB{}, ttl: testTTL,
		now:    func() time.Time { return fixedNow },
		verify: verifyPassword,
	}, primary
}

// accountWith 回一個密碼是 testPassword 的帳號。bcrypt.MinCost 只為了讓測試快，格式與正式雜湊相同
func accountWith(t *testing.T, status int) *adminAuthPo.AdminAccount {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte(testPassword), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	return &adminAuthPo.AdminAccount{ID: 7, Account: "admin01", PasswordHash: string(hash), Status: status}
}

// ---- Login ----

// 契約：帳號啟用且密碼正確 → 回 token 與到期時間（現在 + TTL），帳號走唯讀庫查，session 在主庫交易寫入並提交
func TestLogin_SuccessCreatesSession(t *testing.T) {
	repo := &fakeRepo{account: accountWith(t, adminAuthEnum.AdminStatusEnabled)}
	svc, db := newTestService(repo)

	session, apiE := svc.Login(adminAuthBo.AdminLogin{Account: "admin01", Password: testPassword})
	if apiE != nil {
		t.Fatalf("unexpected error: %v", apiE)
	}
	if session.Token == "" {
		t.Fatal("token is empty")
	}
	if want := fixedNow.Add(testTTL); !session.ExpiresAt.Equal(want) {
		t.Errorf("ExpiresAt = %v, want %v", session.ExpiresAt, want)
	}
	if len(repo.getAccount) != 1 || repo.getAccount[0] != "admin01" {
		t.Errorf("account lookups = %v, want [admin01]", repo.getAccount)
	}
	if len(repo.getDBs) != 1 || repo.getDBs[0] != svc.ro {
		t.Errorf("read handles = %v, want [ro]", repo.getDBs)
	}
	if db.txCalls != 1 || !db.committed {
		t.Errorf("tx calls = %d committed=%v, want one commit", db.txCalls, db.committed)
	}
	if len(repo.insertDBs) != 1 || repo.insertDBs[0] != db.tx {
		t.Errorf("insert handles = %v, want [tx]", repo.insertDBs)
	}
	if len(repo.inserts) != 1 {
		t.Fatalf("inserted %d sessions, want 1", len(repo.inserts))
	}
	got := repo.inserts[0]
	if got.adminID != 7 || !got.createTime.Equal(fixedNow) || !got.expTime.Equal(session.ExpiresAt) {
		t.Errorf("inserted = %+v", got)
	}
}

// 契約：資料庫只存 token 的 SHA-256，不存明文；token 是 32 bytes 的 base64url（雜湊演算法由 TestLogout_DeletesByTokenHash 釘住）
func TestLogin_StoresOnlyTokenHash(t *testing.T) {
	repo := &fakeRepo{account: accountWith(t, adminAuthEnum.AdminStatusEnabled)}
	svc, _ := newTestService(repo)

	session, apiE := svc.Login(adminAuthBo.AdminLogin{Account: "admin01", Password: testPassword})
	if apiE != nil {
		t.Fatalf("unexpected error: %v", apiE)
	}
	stored := repo.inserts[0].tokenHash
	if stored == session.Token {
		t.Fatal("plaintext token was stored")
	}
	if want := hashToken(session.Token); stored != want {
		t.Errorf("stored hash = %q, want sha256(token) = %q", stored, want)
	}
	raw, err := base64.RawURLEncoding.DecodeString(session.Token)
	if err != nil || len(raw) != 32 {
		t.Errorf("token decodes to %d bytes (err %v), want 32", len(raw), err)
	}
}

// 契約：帳號不存在、密碼錯誤、帳號停用（即使密碼正確）都回同一個碼與 HTTP 狀態，不建立 session、不開交易
func TestLogin_RejectionsAreIndistinguishable(t *testing.T) {
	tests := []struct {
		name    string
		account func(t *testing.T) *adminAuthPo.AdminAccount
		pw      string
	}{
		{"帳號不存在", func(*testing.T) *adminAuthPo.AdminAccount { return nil }, testPassword},
		{"密碼錯誤", func(t *testing.T) *adminAuthPo.AdminAccount { return accountWith(t, adminAuthEnum.AdminStatusEnabled) }, "wrong"},
		{"停用帳號密碼正確", func(t *testing.T) *adminAuthPo.AdminAccount { return accountWith(t, adminAuthEnum.AdminStatusDisabled) }, testPassword},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeRepo{account: tt.account(t)}
			svc, db := newTestService(repo)

			session, apiE := svc.Login(adminAuthBo.AdminLogin{Account: "admin01", Password: tt.pw})
			if apiE == nil || session != nil {
				t.Fatalf("got session=%v err=%v, want rejection", session, apiE)
			}
			if apiE.Code != apiprotocol.AdminLoginCredential10003 || apiE.HTTPStatus != http.StatusUnauthorized {
				t.Errorf("code=%d http=%d, want %d / %d", apiE.Code, apiE.HTTPStatus, apiprotocol.AdminLoginCredential10003, http.StatusUnauthorized)
			}
			if len(repo.inserts) != 0 || db.txCalls != 0 {
				t.Errorf("rejected login wrote: inserts=%d txs=%d", len(repo.inserts), db.txCalls)
			}
		})
	}
}

// 契約：每次被拒都做過一次密碼比對（帳號不存在時用 dummyHash），回應時間才猜不出帳號存不存在
func TestLogin_VerifiesPasswordEvenWhenAccountMissing(t *testing.T) {
	var hashes []string
	record := func(hash, _ string) error {
		hashes = append(hashes, hash)
		return errors.New("mismatch")
	}

	repo := &fakeRepo{account: nil}
	svc, _ := newTestService(repo)
	svc.verify = record
	if _, apiE := svc.Login(adminAuthBo.AdminLogin{Account: "ghost", Password: "x"}); apiE == nil {
		t.Fatal("want rejection")
	}
	if len(hashes) != 1 || hashes[0] != dummyHash {
		t.Errorf("verify calls = %v, want exactly one with dummyHash", hashes)
	}

	hashes = nil
	repo = &fakeRepo{account: accountWith(t, adminAuthEnum.AdminStatusDisabled)}
	svc, _ = newTestService(repo)
	svc.verify = record
	if _, apiE := svc.Login(adminAuthBo.AdminLogin{Account: "admin01", Password: "x"}); apiE == nil {
		t.Fatal("want rejection")
	}
	if len(hashes) != 1 || hashes[0] != repo.account.PasswordHash {
		t.Errorf("verify calls = %v, want exactly one with the stored hash", hashes)
	}
}

// 契約：dummyHash 是格式正確、cost 與正式雜湊相同的 bcrypt 雜湊，否則比對會立刻失敗，少了那段耗時
func TestDummyHashIsValidAtDefaultCost(t *testing.T) {
	cost, err := bcrypt.Cost([]byte(dummyHash))
	if err != nil {
		t.Fatalf("dummyHash is not a bcrypt hash: %v", err)
	}
	if cost != bcrypt.DefaultCost {
		t.Errorf("dummyHash cost = %d, want %d", cost, bcrypt.DefaultCost)
	}
}

// 契約：查帳號失敗 → 50002，寫入 session 失敗 → 50001 並回滾
func TestLogin_DatabaseFailures(t *testing.T) {
	t.Run("查詢失敗", func(t *testing.T) {
		repo := &fakeRepo{getErr: errors.New("boom")}
		svc, db := newTestService(repo)
		_, apiE := svc.Login(adminAuthBo.AdminLogin{Account: "admin01", Password: testPassword})
		if apiE == nil || apiE.Code != apiprotocol.Database50002 {
			t.Fatalf("err = %v, want code %d", apiE, apiprotocol.Database50002)
		}
		if db.txCalls != 0 {
			t.Errorf("tx opened after a failed lookup")
		}
	})
	t.Run("寫入 session 失敗", func(t *testing.T) {
		repo := &fakeRepo{account: accountWith(t, adminAuthEnum.AdminStatusEnabled), insertErr: errors.New("boom")}
		svc, db := newTestService(repo)
		session, apiE := svc.Login(adminAuthBo.AdminLogin{Account: "admin01", Password: testPassword})
		if apiE == nil || apiE.Code != apiprotocol.Database50001 || session != nil {
			t.Fatalf("session=%v err=%v, want code %d and no session", session, apiE, apiprotocol.Database50001)
		}
		if !db.rolledBack || db.committed {
			t.Errorf("rolledBack=%v committed=%v, want rollback only", db.rolledBack, db.committed)
		}
	})
}

// ---- Logout ----

// 契約：登出用 token 的 SHA-256（十六進位小寫）在主庫交易內刪除對應列，不拿明文去比。
// 期望值用已知向量 SHA-256("abc")，不呼叫 hashToken，演算法被換掉會紅
func TestLogout_DeletesByTokenHash(t *testing.T) {
	repo := &fakeRepo{}
	svc, db := newTestService(repo)

	const wantHash = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"

	if apiE := svc.Logout("abc"); apiE != nil {
		t.Fatalf("unexpected error: %v", apiE)
	}
	if len(repo.deletes) != 1 || repo.deletes[0] != wantHash {
		t.Errorf("deleted = %v, want [%s]", repo.deletes, wantHash)
	}
	if db.txCalls != 1 || !db.committed {
		t.Errorf("tx calls = %d committed=%v, want one commit", db.txCalls, db.committed)
	}
	if len(repo.deleteDBs) != 1 || repo.deleteDBs[0] != db.tx {
		t.Errorf("delete handles = %v, want [tx]", repo.deleteDBs)
	}
}

// 契約：刪除失敗 → 50001 並回滾。刪不存在的 token 不是錯誤，由 repository 的整合測試擔保（service 拿不到刪了幾列）
func TestLogout_DeleteFailureRollsBack(t *testing.T) {
	repo := &fakeRepo{deleteErr: errors.New("boom")}
	svc, db := newTestService(repo)

	apiE := svc.Logout("some-token")

	if apiE == nil || apiE.Code != apiprotocol.Database50001 {
		t.Fatalf("err = %v, want code %d", apiE, apiprotocol.Database50001)
	}
	if !db.rolledBack || db.committed {
		t.Errorf("rolledBack=%v committed=%v, want rollback only", db.rolledBack, db.committed)
	}
}
