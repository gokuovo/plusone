package handler

import (
	"time"

	"plusone/internal/common/response"
	"plusone/internal/config"

	"github.com/gin-gonic/gin"
)

// HealthHandler 提供应用基础存活信息。
type HealthHandler struct {
	cfg       *config.Config
	startedAt time.Time
}

// NewHealthHandler 创建健康检查处理器并记录服务启动时间。
func NewHealthHandler(cfg *config.Config) *HealthHandler {
	return &HealthHandler{
		cfg:       cfg,
		startedAt: time.Now(),
	}
}

// Check 返回应用名称、状态和启动时间。
func (h *HealthHandler) Check(c *gin.Context) {
	response.Success(c, gin.H{
		"name":       h.cfg.App.Name,
		"status":     "ok",
		"started_at": h.startedAt.Format(time.RFC3339),
	})
}
