package config

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/viper"
)

// Load 读取显式配置文件；路径为空时从当前目录逐级向上查找 conf/config.yaml。
func Load(path string) (*Config, error) {
	if path == "" {
		var err error
		path, err = findDefaultConfig()
		if err != nil {
			return nil, err
		}
	}

	v := viper.New()
	v.SetConfigFile(path)

	if err := v.ReadInConfig(); err != nil {
		return nil, fmt.Errorf("读取配置文件失败: %w", err)
	}

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("解析配置文件失败: %w", err)
	}

	used := v.ConfigFileUsed()
	absConfig, err := filepath.Abs(used)
	if err != nil {
		return nil, fmt.Errorf("解析配置文件绝对路径失败: %w", err)
	}
	cfg.ConfigPath = absConfig
	cfg.BaseDir = inferBaseDir(absConfig)

	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// Validate 校验所有会影响启动和运行语义的配置，并规范化枚举与来源列表。
func (c *Config) Validate() error {
	c.App.Name = strings.TrimSpace(c.App.Name)
	if c.App.Name == "" {
		return fmt.Errorf("配置缺失: app.name")
	}
	c.App.Mode = strings.ToLower(strings.TrimSpace(c.App.Mode))
	switch c.App.Mode {
	case "debug", "release", "test":
	default:
		return fmt.Errorf("配置错误: app.mode 仅支持 debug、release、test")
	}
	if c.App.Port <= 0 || c.App.Port > 65535 {
		return fmt.Errorf("配置错误: app.port 必须在 1-65535 之间")
	}
	if c.Server.ReadTimeoutSeconds <= 0 {
		return fmt.Errorf("配置错误: server.read_timeout_seconds 必须大于 0")
	}
	if c.Server.WriteTimeoutSeconds <= 0 {
		return fmt.Errorf("配置错误: server.write_timeout_seconds 必须大于 0")
	}
	if c.Server.IdleTimeoutSeconds <= 0 {
		return fmt.Errorf("配置错误: server.idle_timeout_seconds 必须大于 0")
	}

	switch c.Log.Level {
	case "debug", "info", "warn", "error":
	default:
		return fmt.Errorf("配置错误: log.level 仅支持 debug、info、warn、error")
	}
	if c.Log.RetentionDays < 0 {
		return fmt.Errorf("配置错误: log.retention_days 不能小于 0")
	}

	c.MySQL.Host = strings.TrimSpace(c.MySQL.Host)
	if c.MySQL.Host == "" {
		return fmt.Errorf("配置缺失: mysql.host")
	}
	if c.MySQL.Port <= 0 || c.MySQL.Port > 65535 {
		return fmt.Errorf("配置错误: mysql.port 必须在 1-65535 之间")
	}
	c.MySQL.Database = strings.TrimSpace(c.MySQL.Database)
	if c.MySQL.Database == "" {
		return fmt.Errorf("配置缺失: mysql.database")
	}
	c.MySQL.Username = strings.TrimSpace(c.MySQL.Username)
	if c.MySQL.Username == "" {
		return fmt.Errorf("配置缺失: mysql.username")
	}
	if c.MySQL.Timeout <= 0 {
		return fmt.Errorf("配置错误: mysql.timeout 必须大于 0")
	}
	if c.MySQL.MaxOpenConns < 0 {
		return fmt.Errorf("配置错误: mysql.max_open_conns 不能小于 0")
	}
	if c.MySQL.MaxIdleConns < 0 {
		return fmt.Errorf("配置错误: mysql.max_idle_conns 不能小于 0")
	}
	if c.MySQL.MaxOpenConns > 0 && c.MySQL.MaxIdleConns > c.MySQL.MaxOpenConns {
		return fmt.Errorf("配置错误: mysql.max_idle_conns 不能大于 mysql.max_open_conns")
	}
	if c.MySQL.ConnMaxLifetimeSeconds < 0 {
		return fmt.Errorf("配置错误: mysql.conn_max_lifetime_seconds 不能小于 0")
	}
	if c.Redis.Enabled {
		c.Redis.Host = strings.TrimSpace(c.Redis.Host)
		if c.Redis.Host == "" {
			return fmt.Errorf("配置缺失: redis.host")
		}
		if c.Redis.Port <= 0 || c.Redis.Port > 65535 {
			return fmt.Errorf("配置错误: redis.port 必须在 1-65535 之间")
		}
		if c.Redis.DB < 0 {
			return fmt.Errorf("配置错误: redis.db 不能小于 0")
		}
		if c.Redis.PoolSize <= 0 {
			return fmt.Errorf("配置错误: redis.pool_size 必须大于 0")
		}
	}
	origins, err := normalizeCORSOrigins(c.CORS.AllowedOrigins)
	if err != nil {
		return err
	}
	c.CORS.AllowedOrigins = origins
	return nil
}

// normalizeCORSOrigins 校验并整理允许跨域访问的来源列表。
// 每个来源必须是仅包含协议、主机和可选端口的 http/https origin；
// 空值、通配符、用户信息、路径、查询参数和片段均不被允许。
// 返回结果会移除首尾空白和重复项，并保持来源首次出现的顺序。
func normalizeCORSOrigins(values []string) ([]string, error) {
	origins := make([]string, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		origin := strings.TrimSpace(value)
		if origin == "" {
			return nil, fmt.Errorf("配置错误: cors.allowed_origins 不能包含空值")
		}
		if strings.Contains(origin, "*") {
			return nil, fmt.Errorf("配置错误: cors.allowed_origins 不允许通配符: %s", origin)
		}

		// CORS origin 的合法形式为 scheme://host[:port]，不能包含 URL 的其他组成部分。
		parsed, err := url.Parse(origin)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" ||
			parsed.User != nil || parsed.Path != "" || parsed.RawQuery != "" || parsed.Fragment != "" {
			return nil, fmt.Errorf("配置错误: cors.allowed_origins 必须是 http/https origin，不能包含路径、查询参数或片段: %s", origin)
		}
		// 忽略已经出现的来源，避免生成重复的 CORS 配置。
		if _, exists := seen[origin]; exists {
			continue
		}
		seen[origin] = struct{}{}
		origins = append(origins, origin)
	}
	return origins, nil
}

// ResolvePath 将相对配置目录的路径转换为运行时绝对路径。
func ResolvePath(baseDir, path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(baseDir, path)
}

// findDefaultConfig 从当前工作目录逐级向上查找 conf/config.yaml，
// 找到第一个存在的文件即返回其绝对路径；抵达根目录仍未找到则报错。
func findDefaultConfig() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("获取当前工作目录失败: %w", err)
	}

	for {
		candidate := filepath.Join(dir, "conf", "config.yaml")
		info, statErr := os.Stat(candidate)

		if statErr == nil {
			if info.IsDir() {
				return "", fmt.Errorf("默认配置路径不是文件: %s", candidate)
			}
			return candidate, nil
		}

		if !os.IsNotExist(statErr) {
			return "", fmt.Errorf("检查默认配置文件 %s 失败: %w", candidate, statErr)
		}

		parent := filepath.Dir(dir)

		if parent == dir {
			return "", fmt.Errorf("未找到默认配置文件 conf/config.yaml")
		}

		dir = parent
	}
}

// inferBaseDir 兼容配置文件位于项目根目录或常规 conf/ 目录的部署方式。
func inferBaseDir(configPath string) string {
	dir := filepath.Dir(configPath)
	if filepath.Base(dir) == "conf" {
		return filepath.Dir(dir)
	}
	return dir
}
