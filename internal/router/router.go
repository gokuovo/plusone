package router

import (
	"log/slog"

	"plusone/internal/common/apperror"
	"plusone/internal/common/response"
	"plusone/internal/config"
	"plusone/internal/handler"
	"plusone/internal/middleware"

	"github.com/gin-gonic/gin"
)

// Handlers 列出路由绑定接口时需要的 HTTP 处理器。
type Handlers struct {
	Health *handler.HealthHandler
	Demo   *handler.DemoHandler
}

// New 创建 Gin 引擎，并注册共享中间件和 API 路由。
func New(cfg *config.Config, logger *slog.Logger, handlers Handlers) *gin.Engine {
	if cfg.App.Mode != "" {
		gin.SetMode(cfg.App.Mode)
	}

	engine := gin.New()
	engine.HandleMethodNotAllowed = true
	engine.Use(
		middleware.RequestID(),
		middleware.AccessLog(logger),
		middleware.Recovery(logger),
		middleware.CORS(cfg.CORS),
	)
	engine.NoRoute(func(c *gin.Context) {
		response.Error(c, apperror.New(apperror.CodeNotFound, "接口不存在"))
	})
	engine.NoMethod(func(c *gin.Context) {
		response.Error(c, apperror.New(apperror.CodeMethodNotAllowed, "请求方法不允许"))
	})

	api := engine.Group("/api")
	api.GET("/health", handlers.Health.Check)
	registerDemoRoutes(api, handlers.Demo)

	return engine
}
