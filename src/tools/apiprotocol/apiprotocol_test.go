package apiprotocol

import "testing"

// 契約：每個對外會回的錯誤碼都要在 RetStatusCode 有訊息，否則回應會顯示 "unknown status code"；新增錯誤碼時要一併加進這份清單
func TestEveryErrorCodeHasMessage(t *testing.T) {
	codes := map[string]int{
		"Request40001":              Request40001,
		"AdminLoginAccount10001":    AdminLoginAccount10001,
		"AdminLoginPassword10002":   AdminLoginPassword10002,
		"AdminLoginCredential10003": AdminLoginCredential10003,
		"Database50001":             Database50001,
		"Database50002":             Database50002,
	}
	for name, code := range codes {
		if RetStatusCode[code] == "" {
			t.Errorf("%s (%d) has no message in RetStatusCode", name, code)
		}
	}
}
