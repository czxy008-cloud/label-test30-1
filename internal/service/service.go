package service

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/crawler-scheduler/crawler-scheduler/internal/model"
	"github.com/crawler-scheduler/crawler-scheduler/internal/repository"
)

// TaskService 任务业务服务
type TaskService struct {
	taskRepo repository.TaskRepository
}

// NewTaskService 创建任务服务实例
func NewTaskService(taskRepo repository.TaskRepository) *TaskService {
	return &TaskService{taskRepo: taskRepo}
}

// CreateTask 创建爬虫任务
func (s *TaskService) CreateTask(req *model.TaskCreateRequest) (*model.CrawlTask, error) {
	if req.Priority == 0 {
		req.Priority = 5
	}
	if req.MaxPages == 0 {
		req.MaxPages = 1000
	}
	if req.RequestDelay == 0 {
		req.RequestDelay = 1000
	}
	if req.RetryCount == 0 {
		req.RetryCount = 3
	}
	if req.Timeout == 0 {
		req.Timeout = 30
	}

	task := &model.CrawlTask{
		Name:          req.Name,
		TargetURL:     req.TargetURL,
		Depth:         req.Depth,
		Priority:      req.Priority,
		Status:        model.TaskStatusPending,
		Headers:       req.Headers,
		ParserType:    req.ParserType,
		ParserRule:    req.ParserRule,
		ExtractFields: req.ExtractFields,
		MaxPages:      req.MaxPages,
		RequestDelay:  req.RequestDelay,
		RetryCount:    req.RetryCount,
		Timeout:       req.Timeout,
		Description:   req.Description,
	}

	if task.Headers == nil {
		defaultHeaders := map[string]string{
			"User-Agent": "Mozilla/5.0 (compatible; CrawlerScheduler/1.0)",
		}
		headersJSON, _ := json.Marshal(defaultHeaders)
		task.Headers = json.RawMessage(headersJSON)
	}

	if err := s.taskRepo.Create(task); err != nil {
		return nil, fmt.Errorf("创建任务失败: %w", err)
	}

	return task, nil
}

// GetTask 获取任务详情
func (s *TaskService) GetTask(id uint64) (*model.CrawlTask, error) {
	task, err := s.taskRepo.GetByID(id)
	if err != nil {
		return nil, fmt.Errorf("获取任务失败: %w", err)
	}
	return task, nil
}

// ListTasks 获取任务列表
func (s *TaskService) ListTasks(status *model.TaskStatus, page, pageSize int) ([]*model.CrawlTask, int, error) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}

	tasks, total, err := s.taskRepo.GetAll(status, page, pageSize)
	if err != nil {
		return nil, 0, fmt.Errorf("获取任务列表失败: %w", err)
	}
	return tasks, total, nil
}

// UpdateTask 更新任务
func (s *TaskService) UpdateTask(id uint64, req *model.TaskUpdateRequest) error {
	task, err := s.taskRepo.GetByID(id)
	if err != nil {
		return fmt.Errorf("任务不存在: %w", err)
	}

	if task.Status == model.TaskStatusRunning {
		return fmt.Errorf("任务正在执行中，无法修改")
	}

	if req.Name != nil {
		task.Name = *req.Name
	}
	if req.TargetURL != nil {
		task.TargetURL = *req.TargetURL
	}
	if req.Depth != nil {
		task.Depth = *req.Depth
	}
	if req.Priority != nil {
		task.Priority = *req.Priority
	}
	if req.Headers != nil {
		task.Headers = req.Headers
	}
	if req.ParserType != nil {
		task.ParserType = *req.ParserType
	}
	if req.ParserRule != nil {
		task.ParserRule = *req.ParserRule
	}
	if req.ExtractFields != nil {
		task.ExtractFields = req.ExtractFields
	}
	if req.MaxPages != nil {
		task.MaxPages = *req.MaxPages
	}
	if req.RequestDelay != nil {
		task.RequestDelay = *req.RequestDelay
	}
	if req.RetryCount != nil {
		task.RetryCount = *req.RetryCount
	}
	if req.Timeout != nil {
		task.Timeout = *req.Timeout
	}
	if req.Description != nil {
		task.Description = *req.Description
	}

	if err := s.taskRepo.Update(task); err != nil {
		return fmt.Errorf("更新任务失败: %w", err)
	}

	return nil
}

// DeleteTask 删除任务
func (s *TaskService) DeleteTask(id uint64) error {
	if err := s.taskRepo.Delete(id); err != nil {
		return fmt.Errorf("删除任务失败: %w", err)
	}
	return nil
}

// PauseTask 暂停任务
func (s *TaskService) PauseTask(id uint64) error {
	if err := s.taskRepo.UpdateStatus(id, model.TaskStatusPaused); err != nil {
		return fmt.Errorf("暂停任务失败: %w", err)
	}
	return nil
}

// ResumeTask 恢复任务
func (s *TaskService) ResumeTask(id uint64) error {
	if err := s.taskRepo.UpdateStatus(id, model.TaskStatusPending); err != nil {
		return fmt.Errorf("恢复任务失败: %w", err)
	}
	return nil
}

// CancelTask 取消任务
func (s *TaskService) CancelTask(id uint64) error {
	if err := s.taskRepo.UpdateStatus(id, model.TaskStatusCancelled); err != nil {
		return fmt.Errorf("取消任务失败: %w", err)
	}
	return nil
}

// QueueService 队列业务服务
type QueueService struct {
	queueRepo repository.QueueRepository
}

// NewQueueService 创建队列服务实例
func NewQueueService(queueRepo repository.QueueRepository) *QueueService {
	return &QueueService{queueRepo: queueRepo}
}

// EnqueueTaskURL 将URL加入队列
func (s *QueueService) EnqueueTaskURL(taskID uint64, rawURL string, depth uint8, priority uint8) error {
	item := &model.TaskQueue{
		TaskID:   taskID,
		URL:      rawURL,
		Depth:    depth,
		Priority: priority,
		Status:   model.QueueStatusWaiting,
		URLHash:  repository.HashURL(rawURL),
	}

	if err := s.queueRepo.Enqueue(item); err != nil {
		return fmt.Errorf("入队失败: %w", err)
	}
	return nil
}

// Dequeue 从队列中获取待处理任务
func (s *QueueService) Dequeue(batchSize int) ([]*model.TaskQueue, error) {
	items, err := s.queueRepo.Dequeue(batchSize)
	if err != nil {
		return nil, fmt.Errorf("出队失败: %w", err)
	}
	return items, nil
}

// CompleteItem 标记队列项完成
func (s *QueueService) CompleteItem(id uint64, errMsg string) error {
	status := model.QueueStatusDone
	if errMsg != "" {
		status = model.QueueStatusFailed
	}
	if err := s.queueRepo.UpdateStatus(id, status, errMsg); err != nil {
		return fmt.Errorf("更新队列项状态失败: %w", err)
	}
	return nil
}

// GetQueueByTaskID 获取任务的队列项
func (s *QueueService) GetQueueByTaskID(taskID uint64, status *model.QueueStatus) ([]*model.TaskQueue, error) {
	items, err := s.queueRepo.GetByTaskID(taskID, status)
	if err != nil {
		return nil, fmt.Errorf("获取队列项失败: %w", err)
	}
	return items, nil
}

// ClearQueue 清空任务队列
func (s *QueueService) ClearQueue(taskID uint64) error {
	if err := s.queueRepo.DeleteByTaskID(taskID); err != nil {
		return fmt.Errorf("清空队列失败: %w", err)
	}
	return nil
}

// ExecutionService 执行记录业务服务
type ExecutionService struct {
	execRepo repository.ExecutionRepository
}

// NewExecutionService 创建执行记录服务实例
func NewExecutionService(execRepo repository.ExecutionRepository) *ExecutionService {
	return &ExecutionService{execRepo: execRepo}
}

// StartExecution 开始执行记录
func (s *ExecutionService) StartExecution(taskID uint64) (*model.CrawlExecution, error) {
	exec := &model.CrawlExecution{
		TaskID:    taskID,
		Status:    model.ExecutionStatusRunning,
		StartedAt: time.Now(),
	}

	if err := s.execRepo.Create(exec); err != nil {
		return nil, fmt.Errorf("创建执行记录失败: %w", err)
	}

	return exec, nil
}

// UpdateProgress 更新执行进度
func (s *ExecutionService) UpdateProgress(id uint64, pagesCrawled, pagesFailed, itemsExtracted uint32) error {
	if err := s.execRepo.UpdateProgress(id, pagesCrawled, pagesFailed, itemsExtracted); err != nil {
		return fmt.Errorf("更新执行进度失败: %w", err)
	}
	return nil
}

// CompleteExecution 完成执行记录
func (s *ExecutionService) CompleteExecution(id uint64, success bool, errMsg string) error {
	status := model.ExecutionStatusCompleted
	if !success {
		status = model.ExecutionStatusFailed
	}
	if err := s.execRepo.Complete(id, status, errMsg); err != nil {
		return fmt.Errorf("完成执行记录失败: %w", err)
	}
	return nil
}

// GetExecution 获取执行记录详情
func (s *ExecutionService) GetExecution(id uint64) (*model.CrawlExecution, error) {
	exec, err := s.execRepo.GetByID(id)
	if err != nil {
		return nil, fmt.Errorf("获取执行记录失败: %w", err)
	}
	return exec, nil
}

// GetExecutionsByTaskID 获取任务的执行记录列表
func (s *ExecutionService) GetExecutionsByTaskID(taskID uint64, page, pageSize int) ([]*model.CrawlExecution, int, error) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}

	execs, total, err := s.execRepo.GetByTaskID(taskID, page, pageSize)
	if err != nil {
		return nil, 0, fmt.Errorf("获取执行记录列表失败: %w", err)
	}
	return execs, total, nil
}

// ResultService 结果数据业务服务
type ResultService struct {
	resultRepo repository.ResultRepository
	taskRepo   repository.TaskRepository
}

// NewResultService 创建结果服务实例
func NewResultService(resultRepo repository.ResultRepository, taskRepo repository.TaskRepository) *ResultService {
	return &ResultService{
		resultRepo: resultRepo,
		taskRepo:   taskRepo,
	}
}

// SaveResult 保存抓取结果
func (s *ResultService) SaveResult(result *model.CrawlResult) error {
	if err := s.resultRepo.Create(result); err != nil {
		return fmt.Errorf("保存结果失败: %w", err)
	}
	return nil
}

// SaveResults 批量保存抓取结果
func (s *ResultService) SaveResults(results []*model.CrawlResult) error {
	if err := s.resultRepo.CreateBatch(results); err != nil {
		return fmt.Errorf("批量保存结果失败: %w", err)
	}
	return nil
}

// GetResultsByTaskID 获取任务的抓取结果
func (s *ResultService) GetResultsByTaskID(taskID uint64, page, pageSize int) ([]*model.CrawlResult, int, error) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 500 {
		pageSize = 500
	}

	results, total, err := s.resultRepo.GetByTaskID(taskID, page, pageSize)
	if err != nil {
		return nil, 0, fmt.Errorf("获取结果失败: %w", err)
	}
	return results, total, nil
}

// GetResultsByExecutionID 获取执行记录的抓取结果
func (s *ResultService) GetResultsByExecutionID(executionID uint64) ([]*model.CrawlResult, error) {
	results, err := s.resultRepo.GetByExecutionID(executionID)
	if err != nil {
		return nil, fmt.Errorf("获取执行结果失败: %w", err)
	}
	return results, nil
}

// ExportResults 导出任务的抓取结果
func (s *ResultService) ExportResults(taskID uint64, startTime, endTime time.Time) (*model.ExportResult, error) {
	task, err := s.taskRepo.GetByID(taskID)
	if err != nil {
		return nil, fmt.Errorf("任务不存在: %w", err)
	}

	var results []*model.CrawlResult
	if startTime.IsZero() && endTime.IsZero() {
		results, _, err = s.resultRepo.GetByTaskID(taskID, 1, 10000)
	} else {
		results, err = s.resultRepo.GetByTaskIDAndTimeRange(taskID, startTime, endTime)
	}
	if err != nil {
		return nil, fmt.Errorf("获取导出数据失败: %w", err)
	}

	exportResult := &model.ExportResult{
		TaskID:     taskID,
		TaskName:   task.Name,
		Results:    results,
		TotalCount: len(results),
		ExportedAt: time.Now(),
	}

	return exportResult, nil
}

// DeleteResults 删除任务的抓取结果
func (s *ResultService) DeleteResults(taskID uint64) error {
	if err := s.resultRepo.DeleteByTaskID(taskID); err != nil {
		return fmt.Errorf("删除结果失败: %w", err)
	}
	return nil
}
