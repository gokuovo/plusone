package config

// Config 汇总服务启动和运行所需的全部配置。
type Config struct {
	App        AppConfig    `mapstructure:"app"`
	Server     ServerConfig `mapstructure:"server"`
	Log        LogConfig    `mapstructure:"log"`
	MySQL      MySQLConfig  `mapstructure:"mysql"`
	Redis      RedisConfig  `mapstructure:"redis"`
	CORS       CORSConfig   `mapstructure:"cors"`
	Cron       CronConfig   `mapstructure:"cron"`
	ConfigPath string       `mapstructure:"-"`
	BaseDir    string       `mapstructure:"-"`
}

// AppConfig 描述应用标识、运行模式和监听端口。
type AppConfig struct {
	Name string `mapstructure:"name"`
	Mode string `mapstructure:"mode"`
	Port int    `mapstructure:"port"`
}

// ServerConfig 描述 HTTP 服务器的超时参数。
type ServerConfig struct {
	ReadTimeoutSeconds  int `mapstructure:"read_timeout_seconds"`
	WriteTimeoutSeconds int `mapstructure:"write_timeout_seconds"`
	IdleTimeoutSeconds  int `mapstructure:"idle_timeout_seconds"`
}

// LogConfig 描述日志目录、级别和输出方式。
type LogConfig struct {
	Dir           string `mapstructure:"dir"`
	Level         string `mapstructure:"level"`
	Console       bool   `mapstructure:"console"`
	AddSource     bool   `mapstructure:"add_source"`
	RetentionDays int    `mapstructure:"retention_days"`
}

// MySQLConfig 描述 MySQL 连接和连接池参数。
type MySQLConfig struct {
	Host                   string `mapstructure:"host"`
	Port                   int    `mapstructure:"port"`
	Database               string `mapstructure:"database"`
	Username               string `mapstructure:"username"`
	Password               string `mapstructure:"password"`
	Timeout                int    `mapstructure:"timeout"`
	Params                 string `mapstructure:"params"`
	MaxOpenConns           int    `mapstructure:"max_open_conns"`
	MaxIdleConns           int    `mapstructure:"max_idle_conns"`
	ConnMaxLifetimeSeconds int    `mapstructure:"conn_max_lifetime_seconds"`
	LogSQL                 bool   `mapstructure:"log_sql"`
}

// RedisConfig 描述可选 Redis 客户端及其连接池参数。
type RedisConfig struct {
	Enabled  bool   `mapstructure:"enabled"`
	Host     string `mapstructure:"host"`
	Port     int    `mapstructure:"port"`
	Password string `mapstructure:"password"`
	DB       int    `mapstructure:"db"`
	PoolSize int    `mapstructure:"pool_size"`
}

// CORSConfig 描述允许跨域访问的来源和凭证策略。
type CORSConfig struct {
	AllowedOrigins   []string `mapstructure:"allowed_origins"`
	AllowCredentials bool     `mapstructure:"allow_credentials"`
}

// CronTaskConfig 描述单个定时任务的启用状态和标准五段式 cron 表达式。
type CronTaskConfig struct {
	Enabled    bool   `mapstructure:"enabled"`
	Expression string `mapstructure:"expression"`
}

// CronConfig 以任务名称为键保存定时任务配置。
type CronConfig map[string]CronTaskConfig
