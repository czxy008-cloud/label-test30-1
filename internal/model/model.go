package model

import (
	"database/sql"
	"encoding/json"
	"time"
)

// TaskStatus 任务状态枚举
type TaskStatus int

const (
	TaskStatusPending   TaskStatus = 0
	TaskStatusRunning   TaskStatus = 1
	TaskStatusPaused    TaskStatus = 2
	TaskStatusCompleted TaskStatus = 3
	TaskStatusFailed    TaskStatus = 4
	TaskStatusCancelled TaskStatus = 5
)

// String 返回任务状态的字符串表示
func (s TaskStatus) String() string {
	switch s {
	case TaskStatusPending:
		return "pending"
	case TaskStatusRunning:
		return "running"
	case TaskStatusPaused:
		return "paused"
	case TaskStatusCompleted:
		return "completed"
	case TaskStatusFailed:
		return "failed"
	case TaskStatusCancelled:
		return "cancelled"
	default:
		return "unknown"
	}
}

// QueueStatus 队列项状态枚举
type QueueStatus int

const (
	QueueStatusWaiting QueueStatus = 0
	QueueStatusRunning QueueStatus = 1
	QueueStatusDone    QueueStatus = 2
	QueueStatusFailed  QueueStatus = 3
)

// ExecutionStatus 执行状态枚举
type ExecutionStatus int

const (
	ExecutionStatusRunning   ExecutionStatus = 0
	ExecutionStatusCompleted ExecutionStatus = 1
	ExecutionStatusFailed    ExecutionStatus = 2
	ExecutionStatusCancelled ExecutionStatus = 3
)

// CrawlTask 爬虫任务定义模型
type CrawlTask struct {
	ID            uint64          `json:"id"`
	Name          string          `json:"name"`
	TargetURL     string          `json:"target_url"`
	Depth         uint8           `json:"depth"`
	Priority      uint8           `json:"priority"`
	Status        TaskStatus      `json:"status"`
	Headers       json.RawMessage `json:"headers"`
	ParserType    string          `json:"parser_type"`
	ParserRule    string          `json:"parser_rule"`
	ExtractFields json.RawMessage `json:"extract_fields"`
	MaxPages      uint32          `json:"max_pages"`
	RequestDelay  uint32          `json:"request_delay"`
	RetryCount    uint8           `json:"retry_count"`
	Timeout       uint32          `json:"timeout"`
	Description   string          `json:"description"`
	CreatedAt     time.Time       `json:"created_at"`
	UpdatedAt     time.Time       `json:"updated_at"`
}

// ExtractField 提取字段配置
type ExtractField struct {
	Name     string `json:"name"`
	Selector string `json:"selector"`
}

// TaskCreateRequest 创建任务请求
type TaskCreateRequest struct {
	Name          string          `json:"name" binding:"required"`
	TargetURL     string          `json:"target_url" binding:"required,url"`
	Depth         uint8           `json:"depth" binding:"required,min=1,max=10"`
	Priority      uint8           `json:"priority" binding:"min=1,max=10"`
	Headers       json.RawMessage `json:"headers"`
	ParserType    string          `json:"parser_type" binding:"required,oneof=xpath css"`
	ParserRule    string          `json:"parser_rule" binding:"required"`
	ExtractFields json.RawMessage `json:"extract_fields"`
	MaxPages      uint32          `json:"max_pages"`
	RequestDelay  uint32          `json:"request_delay"`
	RetryCount    uint8           `json:"retry_count"`
	Timeout       uint32          `json:"timeout"`
	Description   string          `json:"description"`
}

// TaskUpdateRequest 更新任务请求
type TaskUpdateRequest struct {
	Name          *string         `json:"name"`
	TargetURL     *string         `json:"target_url"`
	Depth         *uint8          `json:"depth"`
	Priority      *uint8          `json:"priority"`
	Headers       json.RawMessage `json:"headers"`
	ParserType    *string         `json:"parser_type"`
	ParserRule    *string         `json:"parser_rule"`
	ExtractFields json.RawMessage `json:"extract_fields"`
	MaxPages      *uint32         `json:"max_pages"`
	RequestDelay  *uint32         `json:"request_delay"`
	RetryCount    *uint8          `json:"retry_count"`
	Timeout       *uint32         `json:"timeout"`
	Description   *string         `json:"description"`
}

// TaskResponse 任务响应
type TaskResponse struct {
	ID            uint64          `json:"id"`
	Name          string          `json:"name"`
	TargetURL     string          `json:"target_url"`
	Depth         uint8           `json:"depth"`
	Priority      uint8           `json:"priority"`
	Status        TaskStatus      `json:"status"`
	StatusText    string          `json:"status_text"`
	Headers       json.RawMessage `json:"headers"`
	ParserType    string          `json:"parser_type"`
	ParserRule    string          `json:"parser_rule"`
	ExtractFields json.RawMessage `json:"extract_fields"`
	MaxPages      uint32          `json:"max_pages"`
	RequestDelay  uint32          `json:"request_delay"`
	RetryCount    uint8           `json:"retry_count"`
	Timeout       uint32          `json:"timeout"`
	Description   string          `json:"description"`
	CreatedAt     time.Time       `json:"created_at"`
	UpdatedAt     time.Time       `json:"updated_at"`
}

// ToResponse 转换为响应模型
func (t *CrawlTask) ToResponse() TaskResponse {
	return TaskResponse{
		ID:            t.ID,
		Name:          t.Name,
		TargetURL:     t.TargetURL,
		Depth:         t.Depth,
		Priority:      t.Priority,
		Status:        t.Status,
		StatusText:    t.Status.String(),
		Headers:       t.Headers,
		ParserType:    t.ParserType,
		ParserRule:    t.ParserRule,
		ExtractFields: t.ExtractFields,
		MaxPages:      t.MaxPages,
		RequestDelay:  t.RequestDelay,
		RetryCount:    t.RetryCount,
		Timeout:       t.Timeout,
		Description:   t.Description,
		CreatedAt:     t.CreatedAt,
		UpdatedAt:     t.UpdatedAt,
	}
}

// TaskQueue 任务队列模型
type TaskQueue struct {
	ID            uint64      `json:"id"`
	TaskID        uint64      `json:"task_id"`
	URL           string      `json:"url"`
	Depth         uint8       `json:"depth"`
	Priority      uint8       `json:"priority"`
	Status        QueueStatus `json:"status"`
	URLHash       string      `json:"url_hash"`
	RetryAttempts uint8       `json:"retry_attempts"`
	ErrorMessage  string      `json:"error_message"`
	QueuedAt      time.Time   `json:"queued_at"`
	StartedAt     *time.Time  `json:"started_at"`
	CompletedAt   *time.Time  `json:"completed_at"`
}

// CrawlExecution 任务执行记录模型
type CrawlExecution struct {
	ID              uint64          `json:"id"`
	TaskID          uint64          `json:"task_id"`
	Status          ExecutionStatus `json:"status"`
	PagesCrawled    uint32          `json:"pages_crawled"`
	PagesFailed     uint32          `json:"pages_failed"`
	ItemsExtracted  uint32          `json:"items_extracted"`
	StartedAt       time.Time       `json:"started_at"`
	EndedAt         *time.Time      `json:"ended_at"`
	Duration        *uint32         `json:"duration"`
	ErrorMessage    string          `json:"error_message"`
	CreatedAt       time.Time       `json:"created_at"`
}

// CrawlResult 抓取结果模型
type CrawlResult struct {
	ID             uint64          `json:"id"`
	TaskID         uint64          `json:"task_id"`
	ExecutionID    uint64          `json:"execution_id"`
	URL            string          `json:"url"`
	URLHash        string          `json:"url_hash"`
	HTTPStatus     uint16          `json:"http_status"`
	ContentType    string          `json:"content_type"`
	PageTitle      string          `json:"page_title"`
	ContentHash    string          `json:"content_hash"`
	ContentSize    uint32          `json:"content_size"`
	ExtractedData  json.RawMessage `json:"extracted_data"`
	ResponseTime   uint32          `json:"response_time"`
	CrawledAt      time.Time       `json:"crawled_at"`
	ErrorMessage   string          `json:"error_message"`
}

// URLDedupLog URL去重记录模型
type URLDedupLog struct {
	ID              uint64    `json:"id"`
	URLHash         string    `json:"url_hash"`
	URL             string    `json:"url"`
	TaskID          uint64    `json:"task_id"`
	FirstCrawledAt  time.Time `json:"first_crawled_at"`
	LastCrawledAt   time.Time `json:"last_crawled_at"`
	CrawlCount      uint32    `json:"crawl_count"`
}

// ExportResult 导出结果结构
type ExportResult struct {
	TaskID        uint64          `json:"task_id"`
	TaskName      string          `json:"task_name"`
	Results       []CrawlResult   `json:"results"`
	TotalCount    int             `json:"total_count"`
	ExportedAt    time.Time       `json:"exported_at"`
}

// PageResult 单个页面抓取结果（爬虫内部使用）
type PageResult struct {
	URL            string
	URLHash        string
	HTTPStatus     int
	ContentType    string
	PageTitle      string
	ContentHash    string
	ContentSize    int
	ExtractedData  map[string]interface{}
	ResponseTime   int64
	ErrorMessage   string
	Links          []string
}

// NullString 辅助函数，将字符串转换为 sql.NullString
func NullString(s string) sql.NullString {
	if s == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: s, Valid: true}
}

// NullTime 辅助函数，将 time.Time 转换为 sql.NullTime
func NullTime(t time.Time) sql.NullTime {
	if t.IsZero() {
		return sql.NullTime{}
	}
	return sql.NullTime{Time: t, Valid: true}
}
