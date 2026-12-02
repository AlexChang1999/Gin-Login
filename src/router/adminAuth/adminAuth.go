package adminAuth

import (
	"github.com/gin-gonic/gin"

	handler "github.com/AlexChang1999/admin-auth-go/src/handler/adminAuth"
)

func Set(route gin.IRouter, h handler.IHandler) {
	admin := route.Group("/admin")
	admin.POST("/login", h.Login)
	admin.POST("/logout", h.Logout)
}
