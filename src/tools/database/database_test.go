package database

import (
	"strings"
	"testing"
)

// 契約：只有 loc 沒設或是 UTC 的 DSN 通過；其他時區與解析不了的 DSN 都回錯誤，
// 而且錯誤訊息不含 DSN 本身（裡面有密碼）
func TestRequireUTC(t *testing.T) {
	const password = "s3cret-pw"
	tests := []struct {
		name    string
		dsn     string
		wantErr bool
	}{
		{"沒設 loc", "u:" + password + "@tcp(127.0.0.1:3306)/activity?charset=utf8mb4", false},
		{"loc=UTC", "u:" + password + "@tcp(127.0.0.1:3306)/activity?loc=UTC", false},
		{"loc=Local", "u:" + password + "@tcp(127.0.0.1:3306)/activity?loc=Local", true},
		{"loc=Asia/Taipei", "u:" + password + "@tcp(127.0.0.1:3306)/activity?loc=Asia%2FTaipei", true},
		{"解析不了", "u:" + password + "@tcp(127.0.0.1:3306)activity", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := RequireUTC(tt.dsn)
			if (err != nil) != tt.wantErr {
				t.Fatalf("RequireUTC(%q) error = %v, wantErr %v", tt.dsn, err, tt.wantErr)
			}
			if err != nil && strings.Contains(err.Error(), password) {
				t.Errorf("error %q leaks the DSN password", err)
			}
		})
	}
}
