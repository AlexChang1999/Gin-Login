package container

import (
	"time"

	"gorm.io/gorm"

	"github.com/AlexChang1999/admin-auth-go/src/handler/adminAuth"
	"github.com/AlexChang1999/admin-auth-go/src/repository"
	adminAuthService "github.com/AlexChang1999/admin-auth-go/src/service/adminAuth"
)

// NewAdminAuth 組裝後台登入的 handler，參數的限制見 Deps
func NewAdminAuth(primary, ro *gorm.DB, sessionTTL time.Duration, cookieName string) adminAuth.IHandler {
	repo := repository.New()
	svc := adminAuthService.New(repo.AdminAuth, primary, ro, sessionTTL)
	return adminAuth.New(svc, cookieName)
}
