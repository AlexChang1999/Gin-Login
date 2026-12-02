package adminAuth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"time"

	"github.com/AlexChang1999/gokit/logx"
	"github.com/AlexChang1999/gokit/resp"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	adminAuthBo "github.com/AlexChang1999/admin-auth-go/src/model/bo/adminAuth"
	adminAuthEnum "github.com/AlexChang1999/admin-auth-go/src/model/enum/adminAuth"
	adminAuthRepo "github.com/AlexChang1999/admin-auth-go/src/repository/adminAuth"
	"github.com/AlexChang1999/admin-auth-go/src/tools/apiErr"
	"github.com/AlexChang1999/admin-auth-go/src/tools/apiprotocol"
	"github.com/AlexChang1999/admin-auth-go/src/tools/dbhelper"
)

const tokenBytes = 32

// dummyHash 在帳號不存在時代替真實雜湊做一次比對，讓「帳號不存在」與「密碼錯誤」花的時間一樣，cost 須與正式雜湊相同（bcrypt.DefaultCost）
const dummyHash = "$2a$10$E8s1bQoCMaoTncGWABzYvOXnP22bn.gY0ToGgWJ24VBEcNo2rZywG"

type (
	IService interface {
		Login(b adminAuthBo.AdminLogin) (*adminAuthBo.AdminSession, *resp.Error)
		// Logout 刪除 token 對應的 session；token 不存在或已刪除也算成功
		Logout(token string) *resp.Error
	}

	service struct {
		repo    adminAuthRepo.IRepo
		primary dbhelper.Transactor
		ro      *gorm.DB // 型別上擋不了寫入，所以寫入一律走 primary
		ttl     time.Duration
		now     func() time.Time                  // 測試時換成固定時間
		verify  func(hash, password string) error // 測試時換成記錄呼叫的版本
	}
)

// New 的 ttl 是 session 的有效時間，必須大於 0
func New(repo adminAuthRepo.IRepo, primary dbhelper.Transactor, ro *gorm.DB, ttl time.Duration) IService {
	return &service{repo: repo, primary: primary, ro: ro, ttl: ttl, now: time.Now, verify: verifyPassword}
}

func verifyPassword(hash, password string) error {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
}

// Login 帳號不存在、密碼錯誤、帳號停用一律回 AdminLoginCredential10003，細節只進 log；
// 三種情況都做一次 bcrypt 比對，回應時間才分辨不出
func (s *service) Login(b adminAuthBo.AdminLogin) (*adminAuthBo.AdminSession, *resp.Error) {
	account, found, err := s.repo.GetAccountByAccount(s.ro, b.Account)
	if err != nil {
		return nil, apiErr.DB(apiprotocol.Database50002, "查詢後台帳號失敗", err)
	}

	hash := dummyHash
	if found {
		hash = account.PasswordHash
	}
	passwordErr := s.verify(hash, b.Password)

	switch {
	case !found:
		return nil, loginRejected(b.Account, "account not found")
	case passwordErr != nil:
		return nil, loginRejected(b.Account, "wrong password")
	case account.Status != adminAuthEnum.AdminStatusEnabled:
		return nil, loginRejected(b.Account, "account disabled")
	}

	token := newToken()
	now := s.now().UTC()
	session := &adminAuthBo.AdminSession{Token: token, ExpiresAt: now.Add(s.ttl)}
	tokenHash := hashToken(token)
	if apiE := dbhelper.InTx(s.primary, func(tx *gorm.DB) *resp.Error {
		if err := s.repo.InsertSession(tx, account.ID, tokenHash, now, session.ExpiresAt); err != nil {
			return apiErr.DB(apiprotocol.Database50001, "建立後台 session 失敗", err)
		}
		return nil
	}); apiE != nil {
		return nil, apiE
	}
	return session, nil
}

func (s *service) Logout(token string) *resp.Error {
	tokenHash := hashToken(token)
	return dbhelper.InTx(s.primary, func(tx *gorm.DB) *resp.Error {
		if err := s.repo.DeleteSessionByTokenHash(tx, tokenHash); err != nil {
			return apiErr.DB(apiprotocol.Database50001, "刪除後台 session 失敗", err)
		}
		return nil
	})
}

func loginRejected(account, reason string) *resp.Error {
	logx.L().Warn("admin login rejected", "account", account, "reason", reason)
	return resp.NewError(http.StatusUnauthorized, apiprotocol.AdminLoginCredential10003, errors.New(reason))
}

// newToken 回傳 base64url 的隨機 token。crypto/rand.Read 不會回錯（失敗時由 runtime 終止行程）
func newToken() string {
	buf := make([]byte, tokenBytes)
	_, _ = rand.Read(buf)
	return base64.RawURLEncoding.EncodeToString(buf)
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
