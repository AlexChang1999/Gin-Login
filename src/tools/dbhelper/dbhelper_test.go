package dbhelper_test

import (
	"database/sql"
	"errors"
	"net/http"
	"testing"

	"github.com/AlexChang1999/gokit/resp"
	"gorm.io/gorm"

	"github.com/AlexChang1999/admin-auth-go/src/tools/apiprotocol"
	"github.com/AlexChang1999/admin-auth-go/src/tools/dbhelper"
)

// fakeTransactor 只實作 Transaction。
// beginErr：開交易失敗（fn 不會執行）；commitErr：fn 成功後提交失敗。fn 回錯誤時照真實行為直接把它回傳
type fakeTransactor struct {
	beginErr  error
	commitErr error

	tx *gorm.DB
}

func (f *fakeTransactor) Transaction(fc func(*gorm.DB) error, _ ...*sql.TxOptions) error {
	if f.beginErr != nil {
		return f.beginErr
	}
	if err := fc(f.tx); err != nil {
		return err
	}
	return f.commitErr
}

func TestInTx(t *testing.T) {
	boom := errors.New("boom")
	bizErr := resp.NewError(http.StatusBadRequest, apiprotocol.Request40001, errors.New("業務錯誤"))

	cases := []struct {
		name     string
		db       *fakeTransactor
		fn       func(*gorm.DB) *resp.Error
		wantErr  *resp.Error // 非 nil 時必須是同一個指標
		wantCode int         // wantErr 為 nil 但預期有錯時的 Code
		wantRan  bool
	}{
		{"fn 成功", &fakeTransactor{}, func(*gorm.DB) *resp.Error { return nil }, nil, 0, true},
		{"fn 回業務錯誤原樣回傳，不被包成資料庫錯誤", &fakeTransactor{}, func(*gorm.DB) *resp.Error { return bizErr }, bizErr, 0, true},
		{"開交易失敗", &fakeTransactor{beginErr: boom}, func(*gorm.DB) *resp.Error { return nil }, nil, apiprotocol.Database50001, false},
		{"提交失敗", &fakeTransactor{commitErr: boom}, func(*gorm.DB) *resp.Error { return nil }, nil, apiprotocol.Database50001, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ran := false
			c.db.tx = &gorm.DB{}
			var gotTx *gorm.DB
			got := dbhelper.InTx(c.db, func(tx *gorm.DB) *resp.Error {
				gotTx = tx
				ran = true
				return c.fn(tx)
			})

			if ran != c.wantRan {
				t.Errorf("fn 是否執行 = %v, want %v", ran, c.wantRan)
			}
			if ran && gotTx != c.db.tx {
				t.Errorf("fn 收到的交易 handle 不是 Transaction 給的那個")
			}
			switch {
			case c.wantErr != nil:
				if got != c.wantErr {
					t.Errorf("got %v, want 同一個業務錯誤", got)
				}
			case c.wantCode != 0:
				if got == nil || got.Code != c.wantCode || got.HTTPStatus != http.StatusInternalServerError {
					t.Fatalf("got %+v, want code %d / 500", got, c.wantCode)
				}
				if !errors.Is(got.Cause, boom) {
					t.Errorf("Cause 應包著原始錯誤，got %v", got.Cause)
				}
			default:
				if got != nil {
					t.Errorf("want nil, got %v", got)
				}
			}
		})
	}
}
