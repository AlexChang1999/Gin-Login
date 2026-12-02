package router

import (
	"github.com/gin-gonic/gin"

	adminAuthHandler "github.com/AlexChang1999/admin-auth-go/src/handler/adminAuth"
	adminAuthRouter "github.com/AlexChang1999/admin-auth-go/src/router/adminAuth"
)

type Handlers struct {
	AdminAuth adminAuthHandler.IHandler
}

func Register(route gin.IRouter, h Handlers) {
	adminAuthRouter.Set(route, h.AdminAuth)
}
