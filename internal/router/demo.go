package router

import (
	"plusone/internal/handler"

	"github.com/gin-gonic/gin"
)

// registerDemoRoutes 注册示例模块的创建和查询接口。
func registerDemoRoutes(api *gin.RouterGroup, demoHandler *handler.DemoHandler) {
	demo := api.Group("/demo")
	demo.POST("", demoHandler.Create)
	demo.GET("/:id", demoHandler.Get)
}
