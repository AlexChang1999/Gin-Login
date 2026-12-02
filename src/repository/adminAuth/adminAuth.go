package adminAuth

import (
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"

	adminAuthPo "github.com/AlexChang1999/admin-auth-go/src/model/po/adminAuth"
)

type (
	IRepo interface {
		// GetAccountByAccount 依登入帳號查帳號；查無資料回 found=false，不是錯誤
		GetAccountByAccount(_db *gorm.DB, account string) (*adminAuthPo.AdminAccount, bool, error)
		// InsertSession 新增 session；時間會轉成 UTC 並截到秒
		InsertSession(_db *gorm.DB, adminID int64, tokenHash string, createTime, expireTime time.Time) error
		// DeleteSessionByTokenHash 沒有符合的列不是錯誤
		DeleteSessionByTokenHash(_db *gorm.DB, tokenHash string) error
	}

	repository struct{}
)

func NewRepo() IRepo {
	return &repository{}
}

// GetAccountByAccount 只取登入驗證用的欄位，不讀 create_time、update_time（DSN 是 parseTime=false，讀不了 datetime）
func (r *repository) GetAccountByAccount(_db *gorm.DB, account string) (*adminAuthPo.AdminAccount, bool, error) {
	row := &adminAuthPo.AdminAccount{}
	err := _db.Select("id", "account", "password_hash", "status").
		Where("account = ?", account).
		Take(row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("select admin_account: %w", err)
	}
	return row, true, nil
}

func (r *repository) InsertSession(_db *gorm.DB, adminID int64, tokenHash string, createTime, expireTime time.Time) error {
	// 先截到秒：DATETIME(0) 對小數秒四捨五入，可能多 1 秒，與 cookie 的 Expires（秒精度）對不上
	session := &adminAuthPo.AdminSession{
		AdminID:    adminID,
		TokenHash:  tokenHash,
		CreateTime: createTime.UTC().Truncate(time.Second),
		ExpireTime: expireTime.UTC().Truncate(time.Second),
	}
	if err := _db.Create(session).Error; err != nil {
		return fmt.Errorf("insert admin_session: %w", err)
	}
	return nil
}

func (r *repository) DeleteSessionByTokenHash(_db *gorm.DB, tokenHash string) error {
	if err := _db.Where("token_hash = ?", tokenHash).Delete(&adminAuthPo.AdminSession{}).Error; err != nil {
		return fmt.Errorf("delete admin_session: %w", err)
	}
	return nil
}
