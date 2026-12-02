package container

import (
	"time"

	"gorm.io/gorm"

	"github.com/AlexChang1999/admin-auth-go/src/router"
)

type Deps struct {
	Primary *gorm.DB
	RO      *gorm.DB

	AdminSessionTTL    time.Duration // 必須大於 0
	AdminSessionCookie string        // 不可為空
}

func New(d Deps) router.Handlers {
	return router.Handlers{
		AdminAuth: NewAdminAuth(d.Primary, d.RO, d.AdminSessionTTL, d.AdminSessionCookie),
	}
}
