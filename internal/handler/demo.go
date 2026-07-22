package handler

import (
	"strconv"

	"plusone/internal/common/apperror"
	"plusone/internal/common/response"
	"plusone/internal/service"

	"github.com/gin-gonic/gin"
)

// DemoHandler 将示例 HTTP 请求转换为业务服务调用。
type DemoHandler struct {
	demos *service.DemoService
}

// NewDemoHandler 创建示例 HTTP 处理器。
func NewDemoHandler(demos *service.DemoService) *DemoHandler {
	return &DemoHandler{demos: demos}
}

type createDemoBody struct {
	Name string `json:"name" binding:"required,max=64"`
}

// Create 校验请求并创建示例数据。
func (h *DemoHandler) Create(c *gin.Context) {
	var body createDemoBody
	if err := c.ShouldBindJSON(&body); err != nil {
		response.Error(c, apperror.Wrap(apperror.CodeInvalidArgument, "请求参数错误", err))
		return
	}

	result, err := h.demos.Create(c.Request.Context(), service.CreateDemoRequest{Name: body.Name})
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, result)
}

// Get 校验路径参数并查询示例数据。
func (h *DemoHandler) Get(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		response.Error(c, apperror.New(apperror.CodeInvalidArgument, "示例 ID 必须是正整数"))
		return
	}

	result, err := h.demos.Get(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, result)
}
