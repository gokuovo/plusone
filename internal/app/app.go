package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"plusone/internal/common/logger"
	"plusone/internal/config"
	"plusone/internal/cron"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

// App 持有服务运行期间需要的依赖容器和 HTTP 服务器。
type App struct {
	lifecycleMu sync.Mutex
	container   *Container
	server      *http.Server
	closed      bool
	drainErr    error
}

// Container 保存服务运行和关闭期间需要的依赖。
type Container struct {
	Config  *config.Config
	Logger  *slog.Logger
	Handler http.Handler
	Jobs    *cron.Manager

	logCloser io.Closer
	db        *gorm.DB
	redis     *redis.Client
}

// New 按依赖方向完成装配并创建应用运行实例。
func New(configPath string) (_ *App, returnErr error) {
	cfg, err := config.Load(configPath)
	if err != nil {
		return nil, err
	}

	log, logCloser, err := logger.New(cfg)
	if err != nil {
		return nil, err
	}
	dependencies := &Container{
		Config:    cfg,
		Logger:    log,
		logCloser: logCloser,
	}
	// 初始化完成前若中途返回，由延迟函数清理已创建的资源；成功后资源交由 App 管理。
	cleanupPending := true
	defer func() {
		if !cleanupPending {
			return
		}
		if err := dependencies.Close(); err != nil {
			returnErr = errors.Join(returnErr, fmt.Errorf("初始化失败后清理资源失败: %w", err))
		}
	}()

	gormDB, err := NewMySQL(cfg.MySQL, log)
	if err != nil {
		return nil, fmt.Errorf("初始化 MySQL 失败: %w", err)
	}
	dependencies.db = gormDB

	if cfg.Redis.Enabled {
		redisClient, err := NewRedis(cfg.Redis, log)
		if err != nil {
			return nil, fmt.Errorf("初始化 Redis 失败: %w", err)
		}
		dependencies.redis = redisClient
	}

	dependencies.Jobs = cron.NewManager(cfg.Cron, log)
	if err := cron.Register(dependencies.Jobs, log); err != nil {
		return nil, fmt.Errorf("注册定时任务失败: %w", err)
	}

	dependencies.Handler = buildHTTPHandler(cfg, gormDB, log)

	cleanupPending = false
	return &App{container: dependencies}, nil
}

// Close 按 Redis、MySQL、日志的顺序释放外部资源。
func (c *Container) Close() error {
	if c == nil {
		return nil
	}

	var closeErr error
	if c.redis != nil {
		if err := c.redis.Close(); err != nil {
			closeErr = errors.Join(closeErr, fmt.Errorf("关闭 Redis: %w", err))
		}
		c.redis = nil
	}
	if c.db != nil {
		if err := CloseMySQL(c.db); err != nil {
			closeErr = errors.Join(closeErr, fmt.Errorf("关闭 MySQL: %w", err))
		}
		c.db = nil
	}
	if closeErr != nil && c.Logger != nil {
		c.Logger.Error("服务关闭部分失败", slog.Any("error", closeErr))
	}
	if c.logCloser != nil {
		if err := c.logCloser.Close(); err != nil {
			closeErr = errors.Join(closeErr, fmt.Errorf("关闭日志: %w", err))
		}
		c.logCloser = nil
	}
	c.Logger = nil
	c.Handler = nil
	return closeErr
}

// Run 启动后台任务和 HTTP 服务，并阻塞等待关闭信号。
func (a *App) Run(ctx context.Context) error {
	if a == nil {
		return errors.New("应用未初始化")
	}

	// 启动阶段与 shutdown 串行执行，确保依赖捕获和 server 发布具有一致状态。
	a.lifecycleMu.Lock()
	if a.closed || a.container == nil {
		a.lifecycleMu.Unlock()
		return errors.New("应用已关闭")
	}
	if a.server != nil {
		a.lifecycleMu.Unlock()
		return errors.New("应用已在运行")
	}
	container := a.container
	cfg := container.Config
	log := container.Logger

	server := &http.Server{
		Addr:         fmt.Sprintf(":%d", cfg.App.Port),
		Handler:      container.Handler,
		ReadTimeout:  time.Duration(cfg.Server.ReadTimeoutSeconds) * time.Second,
		WriteTimeout: time.Duration(cfg.Server.WriteTimeoutSeconds) * time.Second,
		IdleTimeout:  time.Duration(cfg.Server.IdleTimeoutSeconds) * time.Second,
	}
	listener, err := net.Listen("tcp", server.Addr)
	if err != nil {
		a.lifecycleMu.Unlock()
		return fmt.Errorf("监听 HTTP 服务失败: %w", err)
	}
	a.server = server

	container.Jobs.Start()
	errCh := make(chan error, 1)
	log.Info("HTTP 服务启动成功",
		slog.String("addr", server.Addr),
		slog.String("config", cfg.ConfigPath),
		slog.String("base_dir", cfg.BaseDir),
	)
	// Serve 会阻塞运行，因此放到 goroutine 中并把异常回传给生命周期 select。
	go func(server *http.Server) {
		if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
			return
		}
		errCh <- nil
	}(server)
	a.lifecycleMu.Unlock()

	select {
	case <-ctx.Done():
		return a.shutdown(context.Background())
	case err := <-errCh:
		if err != nil {
			return err
		}
		return nil
	case sig := <-waitSignal():
		a.lifecycleMu.Lock()
		if !a.closed && a.container != nil && a.container.Logger != nil {
			a.container.Logger.Info("收到退出信号", slog.String("signal", sig.String()))
		}
		a.lifecycleMu.Unlock()
		return a.shutdown(context.Background())
	}
}

// Close 在 App 构建成功但 Run 退出时释放资源。
func (a *App) Close(ctx context.Context) {
	_ = a.shutdown(ctx)
}

// shutdown 先停止入口流量，再释放外部资源。
func (a *App) shutdown(ctx context.Context) error {
	if a == nil {
		return nil
	}
	a.lifecycleMu.Lock()
	defer a.lifecycleMu.Unlock()
	if a.container == nil {
		return nil
	}
	a.closed = true

	if ctx == nil {
		ctx = context.Background()
	}
	shutdownCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	shutdownErr := a.drainErr

	// 先停止调度并取消运行中的任务；等待任务结束与 HTTP 排水并行进行。
	var jobCtx context.Context
	if a.container.Jobs != nil {
		jobCtx = a.container.Jobs.Stop()
	}

	// Shutdown 会在共享超时时间内等待处理中的 HTTP 请求结束。
	httpStopped := a.drainErr == nil
	server := a.server
	a.server = nil
	if server != nil {
		if err := server.Shutdown(shutdownCtx); err != nil {
			drainErr := fmt.Errorf("关闭 HTTP 服务: %w", err)
			a.drainErr = drainErr
			httpStopped = false
			shutdownErr = errors.Join(shutdownErr, drainErr)
			if closeErr := server.Close(); closeErr != nil && !errors.Is(closeErr, http.ErrServerClosed) {
				shutdownErr = errors.Join(shutdownErr, fmt.Errorf("强制关闭 HTTP 服务: %w", closeErr))
			}
		}
	}

	jobsStopped := true
	if jobCtx != nil {
		select {
		case <-jobCtx.Done():
		default:
			select {
			case <-jobCtx.Done():
			case <-shutdownCtx.Done():
				jobsStopped = false
				shutdownErr = errors.Join(shutdownErr, fmt.Errorf("等待定时任务停止: %w", shutdownCtx.Err()))
			}
		}
	}

	// 无法强制终止 Handler 或 Job goroutine；未完全退出时保留其可能仍在使用的外部资源。
	if !httpStopped || !jobsStopped {
		if a.container.Logger != nil {
			a.container.Logger.Error("服务关闭部分失败", slog.Any("error", shutdownErr))
		}
		return shutdownErr
	}

	if shutdownErr != nil && a.container.Logger != nil {
		a.container.Logger.Error("服务关闭部分失败", slog.Any("error", shutdownErr))
	}
	if err := a.container.Close(); err != nil {
		shutdownErr = errors.Join(shutdownErr, err)
	}

	return shutdownErr
}

func waitSignal() <-chan os.Signal {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGINT, syscall.SIGTERM)
	return ch
}
