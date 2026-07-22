package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strconv"
	"time"

	"plusone/internal/config"

	mysqldriver "github.com/go-sql-driver/mysql"
	"github.com/redis/go-redis/v9"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

const mysqlStartupTimeout = 5 * time.Second

type mysqlStartupConnPool struct {
	*sql.DB
	ctx context.Context
}

// QueryRowContext 让 GORM 初始化时的版本探测使用启动超时，而不是驱动内置的 Background。
func (pool *mysqlStartupConnPool) QueryRowContext(_ context.Context, query string, args ...any) *sql.Row {
	return pool.DB.QueryRowContext(pool.ctx, query, args...)
}

func (pool *mysqlStartupConnPool) GetDBConn() (*sql.DB, error) {
	return pool.DB, nil
}

// NewMySQL 打开 GORM 连接、应用连接池配置，并在服务启动前校验数据库连通性。
func NewMySQL(cfg config.MySQLConfig, logger *slog.Logger) (*gorm.DB, error) {
	logLevel := gormlogger.Silent
	if cfg.LogSQL {
		logLevel = gormlogger.Info
	}

	dsn, err := buildMySQLDSN(cfg)
	if err != nil {
		return nil, fmt.Errorf("生成 MySQL DSN: %w", err)
	}

	sqlDB, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, fmt.Errorf("打开 MySQL 连接池: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), mysqlStartupTimeout)
	defer cancel()
	gormDB, err := openGORMMySQL(ctx, sqlDB, dsn, &gorm.Config{
		Logger:               gormlogger.Default.LogMode(logLevel),
		TranslateError:       true,
		DisableAutomaticPing: true,
	})
	if err != nil {
		err = fmt.Errorf("初始化 GORM MySQL: %w", err)
		if closeErr := sqlDB.Close(); closeErr != nil {
			return nil, errors.Join(err, fmt.Errorf("关闭 MySQL 连接: %w", closeErr))
		}
		return nil, err
	}

	if cfg.MaxOpenConns > 0 {
		sqlDB.SetMaxOpenConns(cfg.MaxOpenConns)
	}
	if cfg.MaxIdleConns > 0 {
		sqlDB.SetMaxIdleConns(cfg.MaxIdleConns)
	}
	if cfg.ConnMaxLifetimeSeconds > 0 {
		sqlDB.SetConnMaxLifetime(time.Duration(cfg.ConnMaxLifetimeSeconds) * time.Second)
	}

	// 启动阶段快速失败，避免到第一笔用户请求才发现连接问题。
	if err := sqlDB.PingContext(ctx); err != nil {
		err = fmt.Errorf("连接 MySQL: %w", err)
		if closeErr := CloseMySQL(gormDB); closeErr != nil {
			return nil, errors.Join(err, fmt.Errorf("关闭 MySQL 连接: %w", closeErr))
		}
		return nil, err
	}

	logger.Info("MySQL 数据库初始化连接成功",
		slog.String("host", cfg.Host),
		slog.Int("port", cfg.Port),
		slog.String("database", cfg.Database),
	)
	return gormDB, nil
}

// buildMySQLDSN 校验附加连接参数，并使用 MySQL 驱动配置生成标准 DSN。
func buildMySQLDSN(cfg config.MySQLConfig) (string, error) {
	// 先解析数据库路径和查询参数，交由驱动校验 cfg.Params 的格式。
	paramsDSN := "/"
	if cfg.Params != "" {
		paramsDSN += "?" + cfg.Params
	}
	dsnConfig, err := mysqldriver.ParseDSN(paramsDSN)
	if err != nil {
		return "", fmt.Errorf("解析 MySQL 连接参数: %w", err)
	}

	// 填充认证信息、TCP 地址和数据库名；JoinHostPort 同时兼容 IPv4 与 IPv6。
	dsnConfig.User = cfg.Username
	dsnConfig.Passwd = cfg.Password
	dsnConfig.Net = "tcp"
	dsnConfig.Addr = net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
	dsnConfig.DBName = cfg.Database
	// 配置中的连接超时以毫秒为单位，转换后交给驱动写入 DSN。
	dsnConfig.Timeout = time.Duration(cfg.Timeout) * time.Millisecond
	return dsnConfig.FormatDSN(), nil
}

// openGORMMySQL 使用带启动超时的连接池初始化 GORM，完成后恢复为原始 sql.DB。
func openGORMMySQL(ctx context.Context, sqlDB *sql.DB, dsn string, gormConfig *gorm.Config) (*gorm.DB, error) {
	// 包装连接池，使 GORM 初始化时的 MySQL 版本探测受启动上下文控制。
	startupPool := &mysqlStartupConnPool{DB: sqlDB, ctx: ctx}
	gormDB, err := gorm.Open(mysql.New(mysql.Config{DSN: dsn, Conn: startupPool}), gormConfig)

	// 启动上下文随后会被取消，因此初始化完成后切回长期使用的原始连接池。
	if gormDB != nil {
		gormDB.Config.ConnPool = sqlDB
		// Statement 可能已在初始化期间创建，需要同步替换其连接池引用。
		if gormDB.Statement != nil {
			gormDB.Statement.ConnPool = sqlDB
		}
	}
	return gormDB, err
}

// CloseMySQL 关闭 GORM 使用的底层 database/sql 连接池。
func CloseMySQL(db *gorm.DB) error {
	if db == nil {
		return nil
	}
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}

// NewRedis 创建 Redis 客户端，并在返回前校验服务连通性。
func NewRedis(cfg config.RedisConfig, logger *slog.Logger) (*redis.Client, error) {
	addr := net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
	client := redis.NewClient(&redis.Options{
		Addr:     addr,
		Password: cfg.Password,
		DB:       cfg.DB,
		PoolSize: cfg.PoolSize,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := client.Ping(ctx).Err(); err != nil {
		_ = client.Close()
		return nil, err
	}

	logger.Info("Redis 初始化连接成功", slog.String("addr", addr), slog.Int("db", cfg.DB))
	return client, nil
}
