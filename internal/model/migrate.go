package model

import "gorm.io/gorm"

// AutoMigrate 迁移脚手架的示例模型。
func AutoMigrate(db *gorm.DB) error {
	return db.AutoMigrate(&Demo{})
}
