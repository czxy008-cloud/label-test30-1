package repository

import (
	"crypto/md5"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/crawler-scheduler/crawler-scheduler/internal/model"
)

// TaskRepository 任务数据访问接口
type TaskRepository interface {
	Create(task *model.CrawlTask) error
	GetByID(id uint64) (*model.CrawlTask, error)
	GetAll(status *model.TaskStatus, page, pageSize int) ([]*model.CrawlTask, int, error)
	Update(task *model.CrawlTask) error
	UpdateStatus(id uint64, status model.TaskStatus) error
	Delete(id uint64) error
}

// QueueRepository 队列数据访问接口
type QueueRepository interface {
	Enqueue(item *model.TaskQueue) error
	EnqueueBatch(items []*model.TaskQueue) error
	Dequeue(batchSize int) ([]*model.TaskQueue, error)
	UpdateStatus(id uint64, status model.QueueStatus, errorMsg string) error
	IsDuplicate(taskID uint64, urlHash string) (bool, error)
	DeleteByTaskID(taskID uint64) error
	GetByTaskID(taskID uint64, status *model.QueueStatus) ([]*model.TaskQueue, error)
}

// ExecutionRepository 执行记录数据访问接口
type ExecutionRepository interface {
	Create(exec *model.CrawlExecution) error
	GetByID(id uint64) (*model.CrawlExecution, error)
	GetByTaskID(taskID uint64, page, pageSize int) ([]*model.CrawlExecution, int, error)
	Update(exec *model.CrawlExecution) error
	UpdateProgress(id uint64, pagesCrawled, pagesFailed, itemsExtracted uint32) error
	Complete(id uint64, status model.ExecutionStatus, errorMsg string) error
}

// ResultRepository 结果数据访问接口
type ResultRepository interface {
	Create(result *model.CrawlResult) error
	CreateBatch(results []*model.CrawlResult) error
	GetByTaskID(taskID uint64, page, pageSize int) ([]*model.CrawlResult, int, error)
	GetByExecutionID(executionID uint64) ([]*model.CrawlResult, error)
	GetByTaskIDAndTimeRange(taskID uint64, startTime, endTime time.Time) ([]*model.CrawlResult, error)
	DeleteByTaskID(taskID uint64) error
}

// DedupRepository 去重数据访问接口
type DedupRepository interface {
	IsCrawled(urlHash string) (bool, error)
	RecordCrawl(urlHash, url string, taskID uint64) error
	UpdateCrawl(urlHash string) error
}

// taskRepositoryImpl TaskRepository 的 MySQL 实现
type taskRepositoryImpl struct {
	db *sql.DB
}

// NewTaskRepository 创建任务仓库实例
func NewTaskRepository(db *sql.DB) TaskRepository {
	return &taskRepositoryImpl{db: db}
}

func (r *taskRepositoryImpl) Create(task *model.CrawlTask) error {
	query := `INSERT INTO crawl_tasks (name, target_url, depth, priority, status, headers, parser_type, parser_rule, extract_fields, max_pages, request_delay, retry_count, timeout, description) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
	result, err := r.db.Exec(query,
		task.Name, task.TargetURL, task.Depth, task.Priority, task.Status,
		string(task.Headers), task.ParserType, task.ParserRule,
		string(task.ExtractFields), task.MaxPages, task.RequestDelay,
		task.RetryCount, task.Timeout, task.Description)
	if err != nil {
		return err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return err
	}
	task.ID = uint64(id)
	return nil
}

func (r *taskRepositoryImpl) GetByID(id uint64) (*model.CrawlTask, error) {
	query := `SELECT id, name, target_url, depth, priority, status, headers, parser_type, parser_rule, extract_fields, max_pages, request_delay, retry_count, timeout, description, created_at, updated_at FROM crawl_tasks WHERE id = ?`
	row := r.db.QueryRow(query, id)
	task := &model.CrawlTask{}
	var headers, extractFields sql.NullString
	err := row.Scan(&task.ID, &task.Name, &task.TargetURL, &task.Depth, &task.Priority,
		&task.Status, &headers, &task.ParserType, &task.ParserRule, &extractFields,
		&task.MaxPages, &task.RequestDelay, &task.RetryCount, &task.Timeout,
		&task.Description, &task.CreatedAt, &task.UpdatedAt)
	if err != nil {
		return nil, err
	}
	if headers.Valid {
		task.Headers = json.RawMessage(headers.String)
	}
	if extractFields.Valid {
		task.ExtractFields = json.RawMessage(extractFields.String)
	}
	return task, nil
}

func (r *taskRepositoryImpl) GetAll(status *model.TaskStatus, page, pageSize int) ([]*model.CrawlTask, int, error) {
	var countQuery, dataQuery strings.Builder
	var args []interface{}

	countQuery.WriteString(`SELECT COUNT(*) FROM crawl_tasks WHERE 1=1`)
	dataQuery.WriteString(`SELECT id, name, target_url, depth, priority, status, headers, parser_type, parser_rule, extract_fields, max_pages, request_delay, retry_count, timeout, description, created_at, updated_at FROM crawl_tasks WHERE 1=1`)

	if status != nil {
		countQuery.WriteString(` AND status = ?`)
		dataQuery.WriteString(` AND status = ?`)
		args = append(args, *status)
	}

	dataQuery.WriteString(` ORDER BY priority DESC, created_at DESC LIMIT ? OFFSET ?`)
	args = append(args, pageSize, (page-1)*pageSize)

	var total int
	if err := r.db.QueryRow(countQuery.String(), args[:len(args)-2]...).Scan(&total); err != nil {
		return nil, 0, err
	}

	rows, err := r.db.Query(dataQuery.String(), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var tasks []*model.CrawlTask
	for rows.Next() {
		t := &model.CrawlTask{}
		var headers, extractFields sql.NullString
		err := rows.Scan(&t.ID, &t.Name, &t.TargetURL, &t.Depth, &t.Priority,
			&t.Status, &headers, &t.ParserType, &t.ParserRule, &extractFields,
			&t.MaxPages, &t.RequestDelay, &t.RetryCount, &t.Timeout,
			&t.Description, &t.CreatedAt, &t.UpdatedAt)
		if err != nil {
			return nil, 0, err
		}
		if headers.Valid {
			t.Headers = json.RawMessage(headers.String)
		}
		if extractFields.Valid {
			t.ExtractFields = json.RawMessage(extractFields.String)
		}
		tasks = append(tasks, t)
	}
	return tasks, total, nil
}

func (r *taskRepositoryImpl) Update(task *model.CrawlTask) error {
	query := `UPDATE crawl_tasks SET name=?, target_url=?, depth=?, priority=?, headers=?, parser_type=?, parser_rule=?, extract_fields=?, max_pages=?, request_delay=?, retry_count=?, timeout=?, description=? WHERE id=?`
	_, err := r.db.Exec(query,
		task.Name, task.TargetURL, task.Depth, task.Priority,
		string(task.Headers), task.ParserType, task.ParserRule,
		string(task.ExtractFields), task.MaxPages, task.RequestDelay,
		task.RetryCount, task.Timeout, task.Description, task.ID)
	return err
}

func (r *taskRepositoryImpl) UpdateStatus(id uint64, status model.TaskStatus) error {
	query := `UPDATE crawl_tasks SET status = ? WHERE id = ?`
	_, err := r.db.Exec(query, status, id)
	return err
}

func (r *taskRepositoryImpl) Delete(id uint64) error {
	query := `DELETE FROM crawl_tasks WHERE id = ?`
	_, err := r.db.Exec(query, id)
	return err
}

// queueRepositoryImpl QueueRepository 的 MySQL 实现
type queueRepositoryImpl struct {
	db *sql.DB
}

// NewQueueRepository 创建队列仓库实例
func NewQueueRepository(db *sql.DB) QueueRepository {
	return &queueRepositoryImpl{db: db}
}

func (r *queueRepositoryImpl) Enqueue(item *model.TaskQueue) error {
	if item.URLHash == "" {
		item.URLHash = HashURL(item.URL)
	}
	query := `INSERT IGNORE INTO task_queue (task_id, url, depth, priority, status, url_hash) VALUES (?, ?, ?, ?, ?, ?)`
	_, err := r.db.Exec(query, item.TaskID, item.URL, item.Depth, item.Priority, item.Status, item.URLHash)
	return err
}

func (r *queueRepositoryImpl) EnqueueBatch(items []*model.TaskQueue) error {
	if len(items) == 0 {
		return nil
	}
	query := `INSERT IGNORE INTO task_queue (task_id, url, depth, priority, status, url_hash) VALUES (?, ?, ?, ?, ?, ?)`
	tx, err := r.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	stmt, err := tx.Prepare(query)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, item := range items {
		if item.URLHash == "" {
			item.URLHash = HashURL(item.URL)
		}
		if _, err := stmt.Exec(item.TaskID, item.URL, item.Depth, item.Priority, item.Status, item.URLHash); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (r *queueRepositoryImpl) Dequeue(batchSize int) ([]*model.TaskQueue, error) {
	tx, err := r.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	query := `SELECT id, task_id, url, depth, priority, status, url_hash, retry_attempts, error_message, queued_at, started_at, completed_at FROM task_queue WHERE status = 0 ORDER BY priority DESC, queued_at ASC LIMIT ? FOR UPDATE`
	rows, err := tx.Query(query, batchSize)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []*model.TaskQueue
	for rows.Next() {
		item := &model.TaskQueue{}
		var errorMsg sql.NullString
		err := rows.Scan(&item.ID, &item.TaskID, &item.URL, &item.Depth, &item.Priority,
			&item.Status, &item.URLHash, &item.RetryAttempts, &errorMsg,
			&item.QueuedAt, &item.StartedAt, &item.CompletedAt)
		if err != nil {
			return nil, err
		}
		if errorMsg.Valid {
			item.ErrorMessage = errorMsg.String
		}
		items = append(items, item)
	}

	if len(items) == 0 {
		tx.Rollback()
		return nil, nil
	}

	ids := make([]interface{}, len(items))
	for i, item := range items {
		ids[i] = item.ID
	}

	placeholders := strings.Repeat("?,", len(items))
	placeholders = placeholders[:len(placeholders)-1]
	updateQuery := fmt.Sprintf(`UPDATE task_queue SET status = 1, started_at = NOW() WHERE id IN (%s)`, placeholders)
	if _, err := tx.Exec(updateQuery, ids...); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	now := time.Now()
	for _, item := range items {
		item.Status = model.QueueStatusRunning
		item.StartedAt = &now
	}

	return items, nil
}

func (r *queueRepositoryImpl) UpdateStatus(id uint64, status model.QueueStatus, errorMsg string) error {
	query := `UPDATE task_queue SET status = ?, error_message = ?, completed_at = CASE WHEN ? IN (2, 3) THEN NOW() ELSE completed_at END WHERE id = ?`
	_, err := r.db.Exec(query, status, errorMsg, status, id)
	return err
}

func (r *queueRepositoryImpl) IsDuplicate(taskID uint64, urlHash string) (bool, error) {
	query := `SELECT COUNT(*) FROM task_queue WHERE task_id = ? AND url_hash = ?`
	var count int
	err := r.db.QueryRow(query, taskID, urlHash).Scan(&count)
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

func (r *queueRepositoryImpl) DeleteByTaskID(taskID uint64) error {
	query := `DELETE FROM task_queue WHERE task_id = ?`
	_, err := r.db.Exec(query, taskID)
	return err
}

func (r *queueRepositoryImpl) GetByTaskID(taskID uint64, status *model.QueueStatus) ([]*model.TaskQueue, error) {
	var query strings.Builder
	var args []interface{}

	query.WriteString(`SELECT id, task_id, url, depth, priority, status, url_hash, retry_attempts, error_message, queued_at, started_at, completed_at FROM task_queue WHERE task_id = ?`)
	args = append(args, taskID)

	if status != nil {
		query.WriteString(` AND status = ?`)
		args = append(args, *status)
	}

	query.WriteString(` ORDER BY priority DESC, queued_at ASC`)

	rows, err := r.db.Query(query.String(), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []*model.TaskQueue
	for rows.Next() {
		item := &model.TaskQueue{}
		var errorMsg sql.NullString
		err := rows.Scan(&item.ID, &item.TaskID, &item.URL, &item.Depth, &item.Priority,
			&item.Status, &item.URLHash, &item.RetryAttempts, &errorMsg,
			&item.QueuedAt, &item.StartedAt, &item.CompletedAt)
		if err != nil {
			return nil, err
		}
		if errorMsg.Valid {
			item.ErrorMessage = errorMsg.String
		}
		items = append(items, item)
	}
	return items, nil
}

// executionRepositoryImpl ExecutionRepository 的 MySQL 实现
type executionRepositoryImpl struct {
	db *sql.DB
}

// NewExecutionRepository 创建执行记录仓库实例
func NewExecutionRepository(db *sql.DB) ExecutionRepository {
	return &executionRepositoryImpl{db: db}
}

func (r *executionRepositoryImpl) Create(exec *model.CrawlExecution) error {
	query := `INSERT INTO crawl_executions (task_id, status, pages_crawled, pages_failed, items_extracted, started_at) VALUES (?, ?, ?, ?, ?, ?)`
	result, err := r.db.Exec(query, exec.TaskID, exec.Status, exec.PagesCrawled, exec.PagesFailed, exec.ItemsExtracted, exec.StartedAt)
	if err != nil {
		return err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return err
	}
	exec.ID = uint64(id)
	return nil
}

func (r *executionRepositoryImpl) GetByID(id uint64) (*model.CrawlExecution, error) {
	query := `SELECT id, task_id, status, pages_crawled, pages_failed, items_extracted, started_at, ended_at, duration, error_message, created_at FROM crawl_executions WHERE id = ?`
	row := r.db.QueryRow(query, id)
	exec := &model.CrawlExecution{}
	var endedAt sql.NullTime
	var duration sql.NullInt32
	var errorMsg sql.NullString
	err := row.Scan(&exec.ID, &exec.TaskID, &exec.Status, &exec.PagesCrawled, &exec.PagesFailed,
		&exec.ItemsExtracted, &exec.StartedAt, &endedAt, &duration, &errorMsg, &exec.CreatedAt)
	if err != nil {
		return nil, err
	}
	if endedAt.Valid {
		exec.EndedAt = &endedAt.Time
	}
	if duration.Valid {
		d := uint32(duration.Int32)
		exec.Duration = &d
	}
	if errorMsg.Valid {
		exec.ErrorMessage = errorMsg.String
	}
	return exec, nil
}

func (r *executionRepositoryImpl) GetByTaskID(taskID uint64, page, pageSize int) ([]*model.CrawlExecution, int, error) {
	countQuery := `SELECT COUNT(*) FROM crawl_executions WHERE task_id = ?`
	dataQuery := `SELECT id, task_id, status, pages_crawled, pages_failed, items_extracted, started_at, ended_at, duration, error_message, created_at FROM crawl_executions WHERE task_id = ? ORDER BY started_at DESC LIMIT ? OFFSET ?`

	var total int
	if err := r.db.QueryRow(countQuery, taskID).Scan(&total); err != nil {
		return nil, 0, err
	}

	rows, err := r.db.Query(dataQuery, taskID, pageSize, (page-1)*pageSize)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var execs []*model.CrawlExecution
	for rows.Next() {
		exec := &model.CrawlExecution{}
		var endedAt sql.NullTime
		var duration sql.NullInt32
		var errorMsg sql.NullString
		err := rows.Scan(&exec.ID, &exec.TaskID, &exec.Status, &exec.PagesCrawled, &exec.PagesFailed,
			&exec.ItemsExtracted, &exec.StartedAt, &endedAt, &duration, &errorMsg, &exec.CreatedAt)
		if err != nil {
			return nil, 0, err
		}
		if endedAt.Valid {
			exec.EndedAt = &endedAt.Time
		}
		if duration.Valid {
			d := uint32(duration.Int32)
			exec.Duration = &d
		}
		if errorMsg.Valid {
			exec.ErrorMessage = errorMsg.String
		}
		execs = append(execs, exec)
	}
	return execs, total, nil
}

func (r *executionRepositoryImpl) Update(exec *model.CrawlExecution) error {
	query := `UPDATE crawl_executions SET status=?, pages_crawled=?, pages_failed=?, items_extracted=?, ended_at=?, duration=?, error_message=? WHERE id=?`
	_, err := r.db.Exec(query, exec.Status, exec.PagesCrawled, exec.PagesFailed, exec.ItemsExtracted,
		exec.EndedAt, exec.Duration, exec.ErrorMessage, exec.ID)
	return err
}

func (r *executionRepositoryImpl) UpdateProgress(id uint64, pagesCrawled, pagesFailed, itemsExtracted uint32) error {
	query := `UPDATE crawl_executions SET pages_crawled = pages_crawled + ?, pages_failed = pages_failed + ?, items_extracted = items_extracted + ? WHERE id = ?`
	_, err := r.db.Exec(query, pagesCrawled, pagesFailed, itemsExtracted, id)
	return err
}

func (r *executionRepositoryImpl) Complete(id uint64, status model.ExecutionStatus, errorMsg string) error {
	query := `UPDATE crawl_executions SET status = ?, ended_at = NOW(), duration = TIMESTAMPDIFF(SECOND, started_at, NOW()), error_message = ? WHERE id = ?`
	_, err := r.db.Exec(query, status, errorMsg, id)
	return err
}

// resultRepositoryImpl ResultRepository 的 MySQL 实现
type resultRepositoryImpl struct {
	db *sql.DB
}

// NewResultRepository 创建结果仓库实例
func NewResultRepository(db *sql.DB) ResultRepository {
	return &resultRepositoryImpl{db: db}
}

func (r *resultRepositoryImpl) Create(result *model.CrawlResult) error {
	if result.URLHash == "" {
		result.URLHash = HashURL(result.URL)
	}
	query := `INSERT INTO crawl_results (task_id, execution_id, url, url_hash, http_status, content_type, page_title, content_hash, content_size, extracted_data, response_time, error_message) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
	_, err := r.db.Exec(query, result.TaskID, result.ExecutionID, result.URL, result.URLHash,
		result.HTTPStatus, result.ContentType, result.PageTitle, result.ContentHash,
		result.ContentSize, string(result.ExtractedData), result.ResponseTime, result.ErrorMessage)
	return err
}

func (r *resultRepositoryImpl) CreateBatch(results []*model.CrawlResult) error {
	if len(results) == 0 {
		return nil
	}
	query := `INSERT INTO crawl_results (task_id, execution_id, url, url_hash, http_status, content_type, page_title, content_hash, content_size, extracted_data, response_time, error_message) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
	tx, err := r.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	stmt, err := tx.Prepare(query)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, result := range results {
		if result.URLHash == "" {
			result.URLHash = HashURL(result.URL)
		}
		if _, err := stmt.Exec(result.TaskID, result.ExecutionID, result.URL, result.URLHash,
			result.HTTPStatus, result.ContentType, result.PageTitle, result.ContentHash,
			result.ContentSize, string(result.ExtractedData), result.ResponseTime, result.ErrorMessage); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (r *resultRepositoryImpl) GetByTaskID(taskID uint64, page, pageSize int) ([]*model.CrawlResult, int, error) {
	countQuery := `SELECT COUNT(*) FROM crawl_results WHERE task_id = ?`
	dataQuery := `SELECT id, task_id, execution_id, url, url_hash, http_status, content_type, page_title, content_hash, content_size, extracted_data, response_time, crawled_at, error_message FROM crawl_results WHERE task_id = ? ORDER BY crawled_at DESC LIMIT ? OFFSET ?`

	var total int
	if err := r.db.QueryRow(countQuery, taskID).Scan(&total); err != nil {
		return nil, 0, err
	}

	rows, err := r.db.Query(dataQuery, taskID, pageSize, (page-1)*pageSize)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	return scanResults(rows)
}

func (r *resultRepositoryImpl) GetByExecutionID(executionID uint64) ([]*model.CrawlResult, error) {
	query := `SELECT id, task_id, execution_id, url, url_hash, http_status, content_type, page_title, content_hash, content_size, extracted_data, response_time, crawled_at, error_message FROM crawl_results WHERE execution_id = ? ORDER BY crawled_at ASC`
	rows, err := r.db.Query(query, executionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	results, _, err := scanResults(rows)
	return results, err
}

func (r *resultRepositoryImpl) GetByTaskIDAndTimeRange(taskID uint64, startTime, endTime time.Time) ([]*model.CrawlResult, error) {
	query := `SELECT id, task_id, execution_id, url, url_hash, http_status, content_type, page_title, content_hash, content_size, extracted_data, response_time, crawled_at, error_message FROM crawl_results WHERE task_id = ? AND crawled_at BETWEEN ? AND ? ORDER BY crawled_at ASC`
	rows, err := r.db.Query(query, taskID, startTime, endTime)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	results, _, err := scanResults(rows)
	return results, err
}

func (r *resultRepositoryImpl) DeleteByTaskID(taskID uint64) error {
	query := `DELETE FROM crawl_results WHERE task_id = ?`
	_, err := r.db.Exec(query, taskID)
	return err
}

func scanResults(rows *sql.Rows) ([]*model.CrawlResult, int, error) {
	var results []*model.CrawlResult
	for rows.Next() {
		r := &model.CrawlResult{}
		var extractedData sql.NullString
		var errorMsg sql.NullString
		err := rows.Scan(&r.ID, &r.TaskID, &r.ExecutionID, &r.URL, &r.URLHash,
			&r.HTTPStatus, &r.ContentType, &r.PageTitle, &r.ContentHash,
			&r.ContentSize, &extractedData, &r.ResponseTime, &r.CrawledAt, &errorMsg)
		if err != nil {
			return nil, 0, err
		}
		if extractedData.Valid {
			r.ExtractedData = json.RawMessage(extractedData.String)
		}
		if errorMsg.Valid {
			r.ErrorMessage = errorMsg.String
		}
		results = append(results, r)
	}
	return results, len(results), nil
}

// dedupRepositoryImpl DedupRepository 的 MySQL 实现
type dedupRepositoryImpl struct {
	db *sql.DB
}

// NewDedupRepository 创建去重仓库实例
func NewDedupRepository(db *sql.DB) DedupRepository {
	return &dedupRepositoryImpl{db: db}
}

func (r *dedupRepositoryImpl) IsCrawled(urlHash string) (bool, error) {
	query := `SELECT COUNT(*) FROM url_dedup_log WHERE url_hash = ?`
	var count int
	err := r.db.QueryRow(query, urlHash).Scan(&count)
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

func (r *dedupRepositoryImpl) RecordCrawl(urlHash, url string, taskID uint64) error {
	query := `INSERT INTO url_dedup_log (url_hash, url, task_id) VALUES (?, ?, ?) ON DUPLICATE KEY UPDATE crawl_count = crawl_count + 1, last_crawled_at = NOW()`
	_, err := r.db.Exec(query, urlHash, url, taskID)
	return err
}

func (r *dedupRepositoryImpl) UpdateCrawl(urlHash string) error {
	query := `UPDATE url_dedup_log SET crawl_count = crawl_count + 1, last_crawled_at = NOW() WHERE url_hash = ?`
	_, err := r.db.Exec(query, urlHash)
	return err
}

// HashURL 生成URL的MD5哈希
func HashURL(url string) string {
	h := md5.Sum([]byte(url))
	return hex.EncodeToString(h[:])
}
