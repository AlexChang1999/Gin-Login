package adminAuth

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/AlexChang1999/gokit/resp"
	"github.com/gin-gonic/gin"

	adminAuthBo "github.com/AlexChang1999/admin-auth-go/src/model/bo/adminAuth"
	adminAuthService "github.com/AlexChang1999/admin-auth-go/src/service/adminAuth"
	"github.com/AlexChang1999/admin-auth-go/src/tools/apiprotocol"
	"github.com/AlexChang1999/admin-auth-go/src/tools/ginx"
)

func TestMain(m *testing.M) {
	if err := resp.Register(apiprotocol.RetStatusCode); err != nil {
		panic(err)
	}
	gin.SetMode(gin.TestMode)
	if err := ginx.UseJSONFieldNames(); err != nil {
		panic(err)
	}
	m.Run()
}

const cookieName = "adminSession"

// fakeSvc 內嵌的 nil 介面讓沒覆寫的方法一被呼叫就 panic
type fakeSvc struct {
	adminAuthService.IService

	session    *adminAuthBo.AdminSession
	loginErr   *resp.Error
	logoutErr  *resp.Error
	loginCalls []adminAuthBo.AdminLogin
	logouts    []string
}

func (f *fakeSvc) Login(b adminAuthBo.AdminLogin) (*adminAuthBo.AdminSession, *resp.Error) {
	f.loginCalls = append(f.loginCalls, b)
	return f.session, f.loginErr
}

func (f *fakeSvc) Logout(token string) *resp.Error {
	f.logouts = append(f.logouts, token)
	return f.logoutErr
}

type apiResult struct {
	RetStatus struct {
		Code int `json:"code"`
	} `json:"retStatus"`
	Data json.RawMessage `json:"data"`
}

// call 對 handler 打一個 POST；HTTP 狀態一律 200，成敗看 retStatus.code
func call(t *testing.T, svc *fakeSvc, path, body, cookie string) (apiResult, *http.Response) {
	t.Helper()
	app := gin.New()
	h := New(svc, cookieName)
	app.POST("/admin/login", h.Login)
	app.POST("/admin/logout", h.Logout)
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if cookie != "" {
		req.AddCookie(&http.Cookie{Name: cookieName, Value: cookie})
	}
	rec := httptest.NewRecorder()
	app.ServeHTTP(rec, req)
	res := rec.Result()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("http status = %d, want 200", res.StatusCode)
	}
	raw, _ := io.ReadAll(res.Body)
	var out apiResult
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("response %q is not JSON: %v", raw, err)
	}
	return out, res
}

func sessionCookie(res *http.Response) *http.Cookie {
	for _, c := range res.Cookies() {
		if c.Name == cookieName {
			return c
		}
	}
	return nil
}

// ---- Login ----

// 契約：登入成功 → retStatus.code 0，cookie 帶 token（HttpOnly、SameSite=Lax、Path=/，到期時間同 session）；傳給 service 的 account 已去空白，password 原樣
func TestLogin_SuccessSetsCookie(t *testing.T) {
	expires := time.Now().Add(time.Hour).UTC().Truncate(time.Second)
	svc := &fakeSvc{session: &adminAuthBo.AdminSession{Token: "tok123", ExpiresAt: expires}}

	out, res := call(t, svc, "/admin/login", `{"account":"  admin01 ","password":" pw "}`, "")

	if out.RetStatus.Code != apiprotocol.Success {
		t.Fatalf("code = %d, want success", out.RetStatus.Code)
	}
	if len(svc.loginCalls) != 1 || svc.loginCalls[0] != (adminAuthBo.AdminLogin{Account: "admin01", Password: " pw "}) {
		t.Errorf("service got %+v, want trimmed account and untouched password", svc.loginCalls)
	}
	c := sessionCookie(res)
	if c == nil {
		t.Fatal("no session cookie in response")
	}
	if c.Value != "tok123" || !c.HttpOnly || c.SameSite != http.SameSiteLaxMode || c.Path != "/" {
		t.Errorf("cookie = %+v", c)
	}
	if !c.Expires.Equal(expires) {
		t.Errorf("cookie expires = %v, want %v", c.Expires, expires)
	}
}

// 契約：登入被拒 → 10003，不設 cookie，data 不洩漏原因
func TestLogin_RejectedSetsNoCookie(t *testing.T) {
	svc := &fakeSvc{loginErr: resp.NewError(http.StatusUnauthorized, apiprotocol.AdminLoginCredential10003, errors.New("wrong password"))}

	out, res := call(t, svc, "/admin/login", `{"account":"admin01","password":"x"}`, "")

	if out.RetStatus.Code != apiprotocol.AdminLoginCredential10003 {
		t.Errorf("code = %d, want %d", out.RetStatus.Code, apiprotocol.AdminLoginCredential10003)
	}
	if len(out.Data) != 0 {
		t.Errorf("data = %s, want none", out.Data)
	}
	if sessionCookie(res) != nil {
		t.Error("cookie set on a rejected login")
	}
}

// 契約：哪個欄位有問題就回哪個欄位的碼（account → 10001、password → 10002），指不出欄位的（壞 JSON、空 body）回 40001；一律不呼叫 service、不設 cookie
func TestLogin_InvalidBodyRejected(t *testing.T) {
	tests := []struct {
		name     string
		body     string
		wantCode int
	}{
		{"缺 account", `{"password":"pw"}`, apiprotocol.AdminLoginAccount10001},
		{"缺 password", `{"account":"admin01"}`, apiprotocol.AdminLoginPassword10002},
		{"password 空字串", `{"account":"admin01","password":""}`, apiprotocol.AdminLoginPassword10002},
		{"account 全空白", `{"account":"   ","password":"pw"}`, apiprotocol.AdminLoginAccount10001},
		{"body 不是 JSON", `{`, apiprotocol.Request40001},
		{"body 為空", ``, apiprotocol.Request40001},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &fakeSvc{}
			out, res := call(t, svc, "/admin/login", tt.body, "")
			if out.RetStatus.Code != tt.wantCode {
				t.Errorf("code = %d, want %d", out.RetStatus.Code, tt.wantCode)
			}
			if len(svc.loginCalls) != 0 || sessionCookie(res) != nil {
				t.Errorf("service called %d times or cookie set", len(svc.loginCalls))
			}
		})
	}
}

// ---- Logout ----

// 契約：登出 → 把 cookie 內的 token 交給 service，並回一顆立刻過期、Path=/ 的同名 cookie 讓瀏覽器刪掉
func TestLogout_PassesTokenAndClearsCookie(t *testing.T) {
	svc := &fakeSvc{}

	out, res := call(t, svc, "/admin/logout", ``, "tok123")

	if out.RetStatus.Code != apiprotocol.Success {
		t.Fatalf("code = %d, want success", out.RetStatus.Code)
	}
	if len(svc.logouts) != 1 || svc.logouts[0] != "tok123" {
		t.Errorf("service got %v, want [tok123]", svc.logouts)
	}
	c := sessionCookie(res)
	if c == nil {
		t.Fatal("no clearing cookie in response")
	}
	if c.Value != "" || c.Path != "/" || c.MaxAge >= 0 || !c.Expires.Before(time.Now()) {
		t.Errorf("clearing cookie = %+v", c)
	}
}

// 契約：沒帶 cookie 也回成功並清 cookie，不呼叫 service
func TestLogout_WithoutCookieIsSuccess(t *testing.T) {
	svc := &fakeSvc{}

	out, res := call(t, svc, "/admin/logout", ``, "")

	if out.RetStatus.Code != apiprotocol.Success {
		t.Fatalf("code = %d, want success", out.RetStatus.Code)
	}
	if len(svc.logouts) != 0 {
		t.Errorf("service called with %v", svc.logouts)
	}
	if sessionCookie(res) == nil {
		t.Error("no clearing cookie in response")
	}
}

// 契約：service 刪除失敗 → 回該錯誤碼，cookie 不清（session 還在，使用者要能重試）
func TestLogout_ServiceFailureKeepsCookie(t *testing.T) {
	svc := &fakeSvc{logoutErr: resp.NewError(http.StatusInternalServerError, apiprotocol.Database50001, errors.New("boom"))}

	out, res := call(t, svc, "/admin/logout", ``, "tok123")

	if out.RetStatus.Code != apiprotocol.Database50001 {
		t.Errorf("code = %d, want %d", out.RetStatus.Code, apiprotocol.Database50001)
	}
	if sessionCookie(res) != nil {
		t.Error("cookie cleared although the session was not deleted")
	}
}
