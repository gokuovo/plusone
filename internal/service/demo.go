package service

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"plusone/internal/common/apperror"
	"plusone/internal/model"

	"gorm.io/gorm"
)

// DemoService 承载示例数据的创建和查询规则。
type DemoService struct {
	demos  *model.DemoModel
	logger *slog.Logger
}

// NewDemoService 使用示例数据仓储创建业务服务。
func NewDemoService(demos *model.DemoModel, logger *slog.Logger) *DemoService {
	return &DemoService{demos: demos, logger: logger}
}

// CreateDemoRequest 是创建示例数据的服务层入参。
type CreateDemoRequest struct {
	Name string
}

// DemoResult 是返回给客户端的示例数据。
type DemoResult struct {
	ID        uint64    `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

// Create 规范化名称并创建示例记录。
func (s *DemoService) Create(ctx context.Context, req CreateDemoRequest) (*DemoResult, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, apperror.New(apperror.CodeInvalidArgument, "名称不能为空")
	}

	demo := &model.Demo{Name: name}
	if err := s.demos.Create(ctx, demo); err != nil {
		return nil, apperror.Wrap(apperror.CodeInternal, "创建示例数据失败", err)
	}

	s.logger.Info("示例数据创建成功", slog.Uint64("demo_id", demo.ID), slog.String("name", demo.Name))
	return toDemoResult(demo), nil
}

// Get 查询指定 ID 的示例记录。
func (s *DemoService) Get(ctx context.Context, id uint64) (*DemoResult, error) {
	demo, err := s.demos.FindByID(ctx, id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, apperror.New(apperror.CodeNotFound, "示例数据不存在")
	}
	if err != nil {
		return nil, apperror.Wrap(apperror.CodeInternal, "查询示例数据失败", err)
	}
	return toDemoResult(demo), nil
}

func toDemoResult(demo *model.Demo) *DemoResult {
	return &DemoResult{
		ID:        demo.ID,
		Name:      demo.Name,
		CreatedAt: demo.CreatedAt,
	}
}
