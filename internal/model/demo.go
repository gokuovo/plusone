package model

import (
	"context"
	"time"

	"gorm.io/gorm"
)

// Demo 是用于展示 Handler、Service、Model 分层调用的示例数据。
type Demo struct {
	ID        uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	Name      string    `gorm:"type:varchar(64);not null" json:"name"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// TableName 返回示例模型对应的数据库表名。
func (Demo) TableName() string {
	return "demos"
}

// DemoModel 封装示例表的数据访问操作。
type DemoModel struct {
	db *gorm.DB
}

// NewDemoModel 使用指定数据库连接创建示例数据仓储。
func NewDemoModel(db *gorm.DB) *DemoModel {
	return &DemoModel{db: db}
}

// Create 新增一条示例记录。
func (m *DemoModel) Create(ctx context.Context, demo *Demo) error {
	return m.db.WithContext(ctx).Create(demo).Error
}

// FindByID 按主键查询示例记录。
func (m *DemoModel) FindByID(ctx context.Context, id uint64) (*Demo, error) {
	var demo Demo
	if err := m.db.WithContext(ctx).First(&demo, id).Error; err != nil {
		return nil, err
	}
	return &demo, nil
}
