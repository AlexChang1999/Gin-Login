package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/AlexChang1999/gokit/configx"
)

// setRequiredEnv 填滿其他必填欄位，讓測試只關心 CORS_ORIGINS
func setRequiredEnv(t *testing.T) {
	t.Helper()
	t.Setenv("PORT", "8080")
	t.Setenv("ACTIVITY_DSN", "dsn")
	t.Setenv("ACTIVITY_RO_DSN", "dsn")
}

// 契約：CORS_ORIGINS 含 "*" 的設定直接載入失敗，否則 CORS 會退化成全開
func TestLoad_CORSOriginsRejectsWildcard(t *testing.T) {
	tests := []struct {
		name string
		env  string
	}{
		{"只有 * 不接受", "*"},
		{"混在清單裡的 * 也不接受", "https://a.example.com,*"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setRequiredEnv(t)
			t.Setenv("CORS_ORIGINS", tt.env)

			if _, err := configx.Load[Config](); err == nil {
				t.Errorf("CORS_ORIGINS=%q 載入成功, want error", tt.env)
			}
		})
	}
}

// ---- Load ----

// 契約：JSON 檔不存在不是錯誤（純環境變數即可啟動）；檔案存在就必須被採用，
// 與環境變數衝突時環境變數優先；存在但壞掉要回錯誤，不能默默略過
func TestLoad(t *testing.T) {
	writeJSON := func(t *testing.T, body string) string {
		t.Helper()
		path := filepath.Join(t.TempDir(), "config.json")
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatalf("write config file: %v", err)
		}
		return path
	}

	t.Run("檔案不存在時只靠環境變數也能載入", func(t *testing.T) {
		setRequiredEnv(t)

		cfg, err := Load(filepath.Join(t.TempDir(), "missing.json"))
		if err != nil {
			t.Fatalf("Load = %v, want nil", err)
		}
		if cfg.Port != "8080" {
			t.Errorf("Port = %q, want 8080", cfg.Port)
		}
	})

	t.Run("環境變數優先於 JSON，其餘欄位取自 JSON", func(t *testing.T) {
		t.Setenv("PORT", "9090")
		// 先 Setenv 再 Unsetenv：結束時由 testing 還原，避免開發機上既有的 DSN 環境變數蓋掉 JSON
		for _, k := range []string{"ACTIVITY_DSN", "ACTIVITY_RO_DSN"} {
			t.Setenv(k, "")
			os.Unsetenv(k)
		}
		path := writeJSON(t, `{"port":"1111","activityDsn":"json-dsn","activityRoDsn":"json-ro-dsn"}`)

		cfg, err := Load(path)
		if err != nil {
			t.Fatalf("Load = %v, want nil", err)
		}
		if cfg.Port != "9090" {
			t.Errorf("Port = %q, want 9090 (env wins over json)", cfg.Port)
		}
		if cfg.ActivityDSN != "json-dsn" || cfg.ActivityRODSN != "json-ro-dsn" {
			t.Errorf("DSN = (%q, %q), want values from the json file", cfg.ActivityDSN, cfg.ActivityRODSN)
		}
	})

	t.Run("檔案存在但內容壞掉要回錯誤", func(t *testing.T) {
		setRequiredEnv(t)
		path := writeJSON(t, `{not json`)

		if _, err := Load(path); err == nil {
			t.Error("Load = nil, want error for a malformed existing file")
		}
	})
}
