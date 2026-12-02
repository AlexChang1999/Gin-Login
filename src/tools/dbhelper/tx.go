package dbhelper

import (
	"database/sql"

	"github.com/AlexChang1999/gokit/resp"
	"gorm.io/gorm"

	"github.com/AlexChang1999/admin-auth-go/src/tools/apiErr"
	"github.com/AlexChang1999/admin-auth-go/src/tools/apiprotocol"
)

// Transactor 是 InTx 需要的最小介面，測試時換成 fake
type Transactor interface {
	Transaction(fc func(tx *gorm.DB) error, opts ...*sql.TxOptions) error
}

// InTx 在 db 的交易內執行 fn，fn 回錯誤即 rollback；開交易或提交失敗為 Database50001
func InTx(db Transactor, fn func(tx *gorm.DB) *resp.Error) *resp.Error {
	var apiE *resp.Error
	err := db.Transaction(func(tx *gorm.DB) error {
		if apiE = fn(tx); apiE != nil {
			return apiE
		}
		return nil
	})
	if apiE != nil {
		return apiE
	}
	if err != nil {
		return apiErr.DB(apiprotocol.Database50001, "開啟或提交交易失敗", err)
	}
	return nil
}
