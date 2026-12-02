package adminAuth

import (
	"net/http"
	"strings"
	"time"

	"github.com/AlexChang1999/gokit/resp"
	"github.com/gin-gonic/gin"

	"github.com/AlexChang1999/admin-auth-go/src/handler/common"
	adminAuthBo "github.com/AlexChang1999/admin-auth-go/src/model/bo/adminAuth"
	adminAuthInput "github.com/AlexChang1999/admin-auth-go/src/model/dto/input/adminAuth"
	adminAuthService "github.com/AlexChang1999/admin-auth-go/src/service/adminAuth"
	"github.com/AlexChang1999/admin-auth-go/src/tools/apiprotocol"
)

type (
	IHandler interface {
		Login(c *gin.Context)
		Logout(c *gin.Context)
	}

	handler struct {
		svc        adminAuthService.IService
		cookieName string
	}
)

func New(svc adminAuthService.IService, cookieName string) IHandler {
	return &handler{svc: svc, cookieName: cookieName}
}

// Login 後台登入
// @Summary 後台登入
// @Description 帳號密碼正確就在 cookie 設定 session token（HttpOnly、SameSite=Lax），cookie 到期時間同 session 到期時間，回應沒有 data。
// @Description 失敗碼（HTTP 仍為 200）：
// @Description - 40001: 請求內容無法解析（不是合法 JSON、body 為空或欄位型別不符）
// @Description - 10001: account 缺漏或去掉前後空白後是空的
// @Description - 10002: password 缺漏或是空字串
// @Description - 10003: 帳號不存在、密碼錯誤、帳號停用都回這個碼，呼叫端無法分辨
// @Description - 50001: 資料庫連線或寫入失敗
// @Description - 50002: 資料庫查詢失敗
// @Description account 與 password 同時缺漏時，狀態碼只回 account 的 10001，data 列出兩個欄位。
// @Tags 後台登入
// @Accept json
// @Produce json
// @Param request body adminAuthInput.AdminLoginReq true "請求內容"
// @Success 200 {object} apiprotocol.APIResponse "成功，retStatus.code 為 0"
// @Router /admin/login [post]
func (h *handler) Login(c *gin.Context) {
	req := &adminAuthInput.AdminLoginReq{}
	if err := c.ShouldBindJSON(req); err != nil {
		c.JSON(http.StatusOK, common.BadRequest(c, err, loginFieldCodes))
		return
	}
	login := adminAuthBo.AdminLogin{Account: strings.TrimSpace(req.Account), Password: req.Password}
	if err := checkLogin(login); err != nil {
		c.JSON(http.StatusOK, common.BadRequest(c, err, loginFieldCodes))
		return
	}

	session, apiE := h.svc.Login(login)
	if apiE != nil {
		c.JSON(http.StatusOK, common.Fail(apiE))
		return
	}
	// 不用 c.SetCookie：它只能設 MaxAge，設不了 Expires
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     h.cookieName,
		Value:    session.Token,
		Path:     "/",
		Expires:  session.ExpiresAt,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	c.JSON(http.StatusOK, apiprotocol.APIResponse{RetStatus: resp.Create(apiprotocol.Success)})
}

// Logout 後台登出
// @Summary 後台登出
// @Description 刪除 cookie 內 token 對應的 session 並清掉 cookie。沒有 cookie 或 session 已不存在也回成功。
// @Description 失敗碼（HTTP 仍為 200）：
// @Description - 50001: 資料庫連線或寫入失敗
// @Tags 後台登入
// @Produce json
// @Success 200 {object} apiprotocol.APIResponse "成功，retStatus.code 為 0"
// @Router /admin/logout [post]
func (h *handler) Logout(c *gin.Context) {
	if token, err := c.Cookie(h.cookieName); err == nil && token != "" {
		if apiE := h.svc.Logout(token); apiE != nil {
			c.JSON(http.StatusOK, common.Fail(apiE))
			return
		}
	}
	// Path 與設定時相同，瀏覽器才會把那顆 cookie 刪掉
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     h.cookieName,
		Path:     "/",
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	c.JSON(http.StatusOK, apiprotocol.APIResponse{RetStatus: resp.Create(apiprotocol.Success)})
}

var loginFieldCodes = map[string]int{
	"account":  apiprotocol.AdminLoginAccount10001,
	"password": apiprotocol.AdminLoginPassword10002,
}

// checkLogin 擋 validator 擋不掉的規則：account 已先 trim，全空白要在這裡擋，失敗回 *common.FieldError
func checkLogin(login adminAuthBo.AdminLogin) error {
	if login.Account == "" {
		return &common.FieldError{Field: "account", Code: apiprotocol.AdminLoginAccount10001, Reason: "blank"}
	}
	return nil
}
