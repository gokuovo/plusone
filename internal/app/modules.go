package app

import (
	"log/slog"
	"net/http"

	"plusone/internal/config"
	"plusone/internal/handler"
	"plusone/internal/model"
	"plusone/internal/router"
	"plusone/internal/service"

	"gorm.io/gorm"
)

// buildHTTPHandler 按数据访问、业务服务和请求处理的依赖顺序装配 HTTP 模块。
func buildHTTPHandler(cfg *config.Config, db *gorm.DB, logger *slog.Logger) http.Handler {
	demoModel := model.NewDemoModel(db)
	demoService := service.NewDemoService(demoModel, logger)

	handlers := router.Handlers{
		Health: handler.NewHealthHandler(cfg),
		Demo:   handler.NewDemoHandler(demoService),
	}
	return router.New(cfg, logger, handlers)
}
