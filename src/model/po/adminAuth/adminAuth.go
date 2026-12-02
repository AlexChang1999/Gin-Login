package adminAuth

import "time"

// gorm tag 要與既有環境的表一致（型別、NOT NULL、預設值、索引名、註解），否則 AutoMigrate 會對既有表發出 ALTER。
// gorm 以分號切 tag，所以 comment 內不可出現分號

type AdminAccount struct {
	ID           int64     `gorm:"column:id;type:bigint;primaryKey;autoIncrement;not null;comment:Id"`
	Account      string    `gorm:"column:account;type:varchar(64);not null;uniqueIndex:uk_account;comment:登入帳號"`
	PasswordHash string    `gorm:"column:password_hash;type:varchar(100);not null;comment:bcrypt 雜湊（含 salt 與 cost），不存明文"`
	Status       int       `gorm:"column:status;type:tinyint;not null;default:1;comment:1:啟用 0:停用，停用的帳號不能登入"`
	CreateTime   time.Time `gorm:"column:create_time;type:datetime;not null;default:CURRENT_TIMESTAMP;comment:建立時間"`
	// ON UPDATE 放在 type 而不是 default：MySQL 的 column_default 只回 CURRENT_TIMESTAMP，
	// 寫在 default 裡 gorm 會判定不一致，每次 migrate 都對既有表發出 ALTER
	UpdateTime time.Time `gorm:"column:update_time;type:datetime ON UPDATE CURRENT_TIMESTAMP;default:CURRENT_TIMESTAMP;comment:修改時間"`
}

func (AdminAccount) TableName() string { return "admin_account" }

type AdminSession struct {
	ID         int64     `gorm:"column:id;type:bigint;primaryKey;autoIncrement;not null;comment:Id"`
	AdminID    int64     `gorm:"column:admin_id;type:bigint;not null;index:idx_admin_id;comment:admin_account.id"`
	TokenHash  string    `gorm:"column:token_hash;type:char(64);not null;uniqueIndex:uk_token_hash;comment:cookie token 的 SHA-256（十六進位小寫），不存 token 明文"`
	CreateTime time.Time `gorm:"column:create_time;type:datetime;not null;comment:登入時間(UTC+0)"`
	ExpireTime time.Time `gorm:"column:expire_time;type:datetime;not null;index:idx_expire_time;comment:到期時間(UTC+0)，過了就視為失效"`
}

func (AdminSession) TableName() string { return "admin_session" }
