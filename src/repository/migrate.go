package repository

import (
	"fmt"

	"gorm.io/gorm"

	adminAuthPo "github.com/AlexChang1999/admin-auth-go/src/model/po/adminAuth"
)

// tableOptions 需與既有環境的表一致；結尾的 COMMENT= 後面接各表的註解
const tableOptions = "ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT="

// AutoMigrate 依 po 的 gorm tag 建立資料表；表已存在時，補齊或修改欄位與索引的差異
func AutoMigrate(db *gorm.DB) error {
	tables := []struct {
		model   any
		comment string
	}{
		{&adminAuthPo.AdminAccount{}, "後台帳號"},
		{&adminAuthPo.AdminSession{}, "後台登入 session，登出就刪除該列"},
	}
	for _, t := range tables {
		withOptions := db.Set("gorm:table_options", tableOptions+"'"+t.comment+"'")
		if err := withOptions.AutoMigrate(t.model); err != nil {
			return fmt.Errorf("auto migrate %T: %w", t.model, err)
		}
	}
	return nil
}
