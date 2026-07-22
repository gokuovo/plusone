package app

import (
	"errors"
	"fmt"

	"plusone/internal/common/logger"
	"plusone/internal/config"
	"plusone/internal/model"
)

// Migrate 显式执行数据库结构迁移，不初始化 Redis、HTTP 服务或后台任务。
func Migrate(configPath string) (returnErr error) {
	var closeErr error
	defer func() {
		if closeErr != nil {
			returnErr = errors.Join(returnErr, fmt.Errorf("关闭迁移资源失败: %w", closeErr))
		}
	}()

	cfg, err := config.Load(configPath)
	if err != nil {
		return err
	}

	log, logCloser, err := logger.New(cfg)
	if err != nil {
		return err
	}
	defer func() {
		if err := logCloser.Close(); err != nil {
			closeErr = errors.Join(closeErr, fmt.Errorf("关闭日志: %w", err))
		}
	}()

	gormDB, err := NewMySQL(cfg.MySQL, log)
	if err != nil {
		return fmt.Errorf("初始化 MySQL 失败: %w", err)
	}
	defer func() {
		if err := CloseMySQL(gormDB); err != nil {
			closeErr = errors.Join(closeErr, fmt.Errorf("关闭 MySQL: %w", err))
		}
	}()

	if err := model.AutoMigrate(gormDB); err != nil {
		return fmt.Errorf("执行 GORM AutoMigrate 失败: %w", err)
	}
	log.Info("GORM AutoMigrate 执行成功")
	return nil
}
