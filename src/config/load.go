package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/AlexChang1999/gokit/configx"
)

// Load 載入 JSON 檔與環境變數，同一欄位以環境變數為準。
// 檔案不存在不是錯誤（configx.WithJSONFile 會因此失敗，所以先確認）
func Load(path string) (*Config, error) {
	var opts []configx.Option
	if _, err := os.Stat(path); err == nil {
		opts = append(opts, configx.WithJSONFile(path))
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("config file %s: %w", path, err)
	}
	return configx.Load[Config](opts...)
}
