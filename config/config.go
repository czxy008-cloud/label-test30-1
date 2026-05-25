package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

// Config 全局配置结构体
type Config struct {
	Server   ServerConfig   `yaml:"server"`
	Database DatabaseConfig `yaml:"database"`
	Crawler  CrawlerConfig  `yaml:"crawler"`
	Scheduler SchedulerConfig `yaml:"scheduler"`
}

// ServerConfig HTTP服务配置
type ServerConfig struct {
	Host         string        `yaml:"host"`
	Port         int           `yaml:"port"`
	ReadTimeout  time.Duration `yaml:"read_timeout"`
	WriteTimeout time.Duration `yaml:"write_timeout"`
	Mode         string        `yaml:"mode"`
}

// Addr 返回监听地址
func (s ServerConfig) Addr() string {
	return fmt.Sprintf("%s:%d", s.Host, s.Port)
}

// DatabaseConfig MySQL数据库配置
type DatabaseConfig struct {
	Host         string `yaml:"host"`
	Port         int    `yaml:"port"`
	User         string `yaml:"user"`
	Password     string `yaml:"password"`
	DBName       string `yaml:"dbname"`
	MaxOpenConns int    `yaml:"max_open_conns"`
	MaxIdleConns int    `yaml:"max_idle_conns"`
	Charset      string `yaml:"charset"`
}

// DSN 返回数据库连接字符串
func (d DatabaseConfig) DSN() string {
	return fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?charset=%s&parseTime=True&loc=Local",
		d.User, d.Password, d.Host, d.Port, d.DBName, d.Charset)
}

// CrawlerConfig 爬虫默认配置
type CrawlerConfig struct {
	UserAgent       string `yaml:"user_agent"`
	MaxConcurrency  int    `yaml:"max_concurrency"`
	RequestTimeout  int    `yaml:"request_timeout"`
	RequestDelay    int    `yaml:"request_delay"`
	RetryCount      int    `yaml:"retry_count"`
	MaxDepth        int    `yaml:"max_depth"`
}

// SchedulerConfig 调度器配置
type SchedulerConfig struct {
	QueuePollInterval int `yaml:"queue_poll_interval"`
	MaxWorkers        int `yaml:"max_workers"`
	BatchSize         int `yaml:"batch_size"`
}

// Load 从环境变量加载配置（支持环境变量覆盖）
func Load() *Config {
	return &Config{
		Server: ServerConfig{
			Host:         getEnv("SERVER_HOST", "0.0.0.0"),
			Port:         getEnvInt("SERVER_PORT", 8080),
			ReadTimeout:  time.Duration(getEnvInt("SERVER_READ_TIMEOUT", 10)) * time.Second,
			WriteTimeout: time.Duration(getEnvInt("SERVER_WRITE_TIMEOUT", 10)) * time.Second,
			Mode:         getEnv("GIN_MODE", "release"),
		},
		Database: DatabaseConfig{
			Host:         getEnv("DB_HOST", "localhost"),
			Port:         getEnvInt("DB_PORT", 3306),
			User:         getEnv("DB_USER", "root"),
			Password:     getEnv("DB_PASSWORD", ""),
			DBName:       getEnv("DB_NAME", "crawler_scheduler"),
			MaxOpenConns: getEnvInt("DB_MAX_OPEN_CONNS", 100),
			MaxIdleConns: getEnvInt("DB_MAX_IDLE_CONNS", 10),
			Charset:      getEnv("DB_CHARSET", "utf8mb4"),
		},
		Crawler: CrawlerConfig{
			UserAgent:      getEnv("CRAWLER_USER_AGENT", "Mozilla/5.0 (compatible; CrawlerScheduler/1.0)"),
			MaxConcurrency: getEnvInt("CRAWLER_MAX_CONCURRENCY", 5),
			RequestTimeout: getEnvInt("CRAWLER_REQUEST_TIMEOUT", 30),
			RequestDelay:   getEnvInt("CRAWLER_REQUEST_DELAY", 1000),
			RetryCount:     getEnvInt("CRAWLER_RETRY_COUNT", 3),
			MaxDepth:       getEnvInt("CRAWLER_MAX_DEPTH", 3),
		},
		Scheduler: SchedulerConfig{
			QueuePollInterval: getEnvInt("SCHEDULER_POLL_INTERVAL", 5),
			MaxWorkers:        getEnvInt("SCHEDULER_MAX_WORKERS", 3),
			BatchSize:         getEnvInt("SCHEDULER_BATCH_SIZE", 10),
		},
	}
}

func getEnv(key, defaultValue string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return defaultValue
}

func getEnvInt(key string, defaultValue int) int {
	if value, exists := os.LookupEnv(key); exists {
		if intVal, err := strconv.Atoi(value); err == nil {
			return intVal
		}
	}
	return defaultValue
}
