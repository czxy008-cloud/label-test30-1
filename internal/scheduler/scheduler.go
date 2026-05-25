package scheduler

import (
	"encoding/json"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/crawler-scheduler/crawler-scheduler/config"
	"github.com/crawler-scheduler/crawler-scheduler/internal/model"
	"github.com/crawler-scheduler/crawler-scheduler/internal/repository"
	"github.com/crawler-scheduler/crawler-scheduler/internal/service"
	"github.com/crawler-scheduler/crawler-scheduler/pkg/crawler"
)

// Scheduler 任务调度器
type Scheduler struct {
	cfg           *config.Config
	taskService   *service.TaskService
	queueService  *service.QueueService
	execService   *service.ExecutionService
	resultService *service.ResultService
	crawler       *crawler.Crawler
	taskRepo      repository.TaskRepository
	queueRepo     repository.QueueRepository
	dedupRepo     repository.DedupRepository
	dedup         *crawler.URLDeduplicator
	workers       []*Worker
	runningTasks  map[uint64]*RunningTask
	mu            sync.RWMutex
	stopCh        chan struct{}
	wg            sync.WaitGroup
}

// RunningTask 正在运行的任务
type RunningTask struct {
	Task       *model.CrawlTask
	Execution  *model.CrawlExecution
	StopCh     chan struct{}
}

// NewScheduler 创建调度器实例
func NewScheduler(
	cfg *config.Config,
	taskService *service.TaskService,
	queueService *service.QueueService,
	execService *service.ExecutionService,
	resultService *service.ResultService,
	crawler *crawler.Crawler,
	taskRepo repository.TaskRepository,
	queueRepo repository.QueueRepository,
	dedupRepo repository.DedupRepository,
) *Scheduler {
	return &Scheduler{
		cfg:           cfg,
		taskService:   taskService,
		queueService:  queueService,
		execService:   execService,
		resultService: resultService,
		crawler:       crawler,
		taskRepo:      taskRepo,
		queueRepo:     queueRepo,
		dedupRepo:     dedupRepo,
		dedup:         crawler.NewURLDeduplicator(),
		runningTasks:  make(map[uint64]*RunningTask),
		stopCh:        make(chan struct{}),
	}
}

// Start 启动调度器
func (s *Scheduler) Start() error {
	log.Println("[Scheduler] 启动任务调度器...")

	for i := 0; i < s.cfg.Scheduler.MaxWorkers; i++ {
		worker := NewWorker(i+1, s)
		s.workers = append(s.workers, worker)
		go worker.Run()
	}

	go s.pollLoop()

	log.Println("[Scheduler] 任务调度器已启动")
	return nil
}

// Stop 停止调度器
func (s *Scheduler) Stop() {
	log.Println("[Scheduler] 停止任务调度器...")

	close(s.stopCh)

	s.mu.Lock()
	for _, rt := range s.runningTasks {
		close(rt.StopCh)
	}
	s.runningTasks = make(map[uint64]*RunningTask)
	s.mu.Unlock()

	for _, worker := range s.workers {
		worker.Stop()
	}

	s.wg.Wait()
	log.Println("[Scheduler] 任务调度器已停止")
}

// pollLoop 轮询循环，定期获取待执行任务
func (s *Scheduler) pollLoop() {
	ticker := time.NewTicker(time.Duration(s.cfg.Scheduler.QueuePollInterval) * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-s.stopCh:
			return
		case <-ticker.C:
			s.checkPendingTasks()
		}
	}
}

// checkPendingTasks 检查待执行任务
func (s *Scheduler) checkPendingTasks() {
	s.mu.Lock()
	runningCount := len(s.runningTasks)
	s.mu.Unlock()

	if runningCount >= s.cfg.Scheduler.MaxWorkers {
		return
	}

	status := model.TaskStatusPending
	tasks, _, err := s.taskRepo.GetAll(&status, 1, s.cfg.Scheduler.BatchSize)
	if err != nil {
		log.Printf("[Scheduler] 获取待执行任务失败: %v", err)
		return
	}

	for _, task := range tasks {
		s.mu.Lock()
		_, isRunning := s.runningTasks[task.ID]
		s.mu.Unlock()

		if isRunning {
			continue
		}

		if err := s.executeTask(task); err != nil {
			log.Printf("[Scheduler] 执行任务 %d 失败: %v", task.ID, err)
		}
	}
}

// executeTask 执行单个任务
func (s *Scheduler) executeTask(task *model.CrawlTask) error {
	log.Printf("[Scheduler] 开始执行任务: %d - %s", task.ID, task.Name)

	if err := s.taskRepo.UpdateStatus(task.ID, model.TaskStatusRunning); err != nil {
		return fmt.Errorf("更新任务状态失败: %w", err)
	}

	exec, err := s.execService.StartExecution(task.ID)
	if err != nil {
		s.taskRepo.UpdateStatus(task.ID, model.TaskStatusFailed)
		return fmt.Errorf("创建执行记录失败: %w", err)
	}

	if err := s.queueService.EnqueueTaskURL(task.ID, task.TargetURL, 0, task.Priority); err != nil {
		log.Printf("[Scheduler] 初始URL入队失败: %v", err)
	}

	stopCh := make(chan struct{})
	s.mu.Lock()
	s.runningTasks[task.ID] = &RunningTask{
		Task:      task,
		Execution: exec,
		StopCh:    stopCh,
	}
	s.mu.Unlock()

	go s.monitorTask(task, exec, stopCh)

	return nil
}

// monitorTask 监控任务执行
func (s *Scheduler) monitorTask(task *model.CrawlTask, exec *model.CrawlExecution, stopCh chan struct{}) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-s.stopCh:
			return
		case <-stopCh:
			return
		case <-ticker.C:
			queueItems, err := s.queueService.GetQueueByTaskID(task.ID, nil)
			if err != nil {
				continue
			}

			allDone := len(queueItems) > 0
			for _, item := range queueItems {
				if item.Status == model.QueueStatusWaiting || item.Status == model.QueueStatusRunning {
					allDone = false
					break
				}
			}

			if allDone {
				s.completeTask(task, exec, nil)
				return
			}
		}
	}
}

// completeTask 完成任务
func (s *Scheduler) completeTask(task *model.CrawlTask, exec *model.CrawlExecution, errMsg string) {
	success := errMsg == ""

	status := model.TaskStatusCompleted
	if !success {
		status = model.TaskStatusFailed
	}

	if err := s.taskRepo.UpdateStatus(task.ID, status); err != nil {
		log.Printf("[Scheduler] 更新任务状态失败: %v", err)
	}

	if err := s.execService.CompleteExecution(exec.ID, success, errMsg); err != nil {
		log.Printf("[Scheduler] 完成执行记录失败: %v", err)
	}

	s.mu.Lock()
	delete(s.runningTasks, task.ID)
	s.mu.Unlock()

	s.dedup.Clear()

	log.Printf("[Scheduler] 任务 %d 执行完成", task.ID)
}

// ProcessQueueItem 处理队列项
func (s *Scheduler) ProcessQueueItem(item *model.TaskQueue) error {
	s.mu.RLock()
	rt, exists := s.runningTasks[item.TaskID]
	s.mu.RUnlock()

	if !exists {
		return fmt.Errorf("任务 %d 未运行", item.TaskID)
	}

	task := rt.Task
	result := s.crawler.CrawlPage(task, item)

	crawlResult := &model.CrawlResult{
		TaskID:        item.TaskID,
		ExecutionID:   rt.Execution.ID,
		URL:           result.PageResult.URL,
		URLHash:       result.PageResult.URLHash,
		HTTPStatus:    uint16(result.PageResult.HTTPStatus),
		ContentType:   result.PageResult.ContentType,
		PageTitle:     result.PageResult.PageTitle,
		ContentHash:   result.PageResult.ContentHash,
		ContentSize:   uint32(result.PageResult.ContentSize),
		ResponseTime:  uint32(result.PageResult.ResponseTime),
		ErrorMessage:  result.PageResult.ErrorMessage,
		CrawledAt:    time.Now(),
	}

	if result.PageResult.ExtractedData != nil {
		dataJSON, _ := json.Marshal(result.PageResult.ExtractedData)
		crawlResult.ExtractedData = json.RawMessage(dataJSON)
	}

	if err := s.resultService.SaveResult(crawlResult); err != nil {
		log.Printf("[Scheduler] 保存结果失败: %v", err)
	}

	if err := s.dedupRepo.RecordCrawl(result.PageResult.URLHash, result.PageResult.URL, item.TaskID); err != nil {
		log.Printf("[Scheduler] 记录URL去重失败: %v", err)
	}

	if result.Error != nil {
		if err := s.queueService.CompleteItem(item.ID, result.Error.Error()); err != nil {
			log.Printf("[Scheduler] 更新队列项失败: %v", err)
		}
	} else {
		if err := s.queueService.CompleteItem(item.ID, ""); err != nil {
			log.Printf("[Scheduler] 更新队列项失败: %v", err)
		}
	}

	if item.Depth < task.Depth && len(result.Links) > 0 {
		var queueItems []*model.TaskQueue
		for _, link := range result.Links {
			linkHash := repository.HashURL(link)

			if s.dedup.IsDuplicate(linkHash) {
				continue
			}
			s.dedup.Add(linkHash)

			isCrawled, err := s.dedupRepo.IsCrawled(linkHash)
			if err != nil {
				continue
			}
			if isCrawled {
				continue
			}

			queueItems = append(queueItems, &model.TaskQueue{
				TaskID:   item.TaskID,
				URL:      link,
				Depth:    item.Depth + 1,
				Priority: task.Priority,
				Status:   model.QueueStatusWaiting,
				URLHash:  linkHash,
			})

			if len(queueItems) >= 100 {
				break
			}
		}

		if len(queueItems) > 0 {
			if err := s.queueRepo.EnqueueBatch(queueItems); err != nil {
				log.Printf("[Scheduler] 批量入队失败: %v", err)
			}
		}
	}

	return nil
}

// GetRunningTasks 获取正在运行的任务
func (s *Scheduler) GetRunningTasks() []*model.CrawlTask {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var tasks []*model.CrawlTask
	for _, rt := range s.runningTasks {
		tasks = append(tasks, rt.Task)
	}
	return tasks
}

// IsTaskRunning 检查任务是否正在运行
func (s *Scheduler) IsTaskRunning(taskID uint64) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, exists := s.runningTasks[taskID]
	return exists
}

// Worker 工作协程
type Worker struct {
	id        int
	scheduler *Scheduler
	stopCh    chan struct{}
}

// NewWorker 创建工作协程
func NewWorker(id int, scheduler *Scheduler) *Worker {
	return &Worker{
		id:        id,
		scheduler: scheduler,
		stopCh:    make(chan struct{}),
	}
}

// Run 运行工作协程
func (w *Worker) Run() {
	log.Printf("[Worker-%d] 工作协程已启动", w.id)

	for {
		select {
		case <-w.stopCh:
			log.Printf("[Worker-%d] 工作协程已停止", w.id)
			return
		default:
		}

		items, err := w.scheduler.queueService.Dequeue(w.scheduler.cfg.Scheduler.BatchSize)
		if err != nil {
			log.Printf("[Worker-%d] 出队失败: %v", w.id, err)
			time.Sleep(time.Second)
			continue
		}

		if len(items) == 0 {
			time.Sleep(time.Duration(w.scheduler.cfg.Scheduler.QueuePollInterval) * time.Second)
			continue
		}

		for _, item := range items {
			select {
			case <-w.stopCh:
				return
			default:
			}

			if err := w.scheduler.ProcessQueueItem(item); err != nil {
				log.Printf("[Worker-%d] 处理队列项失败: %v", w.id, err)
			}

			delay := w.scheduler.cfg.Crawler.RequestDelay
			if delay > 0 {
				time.Sleep(time.Duration(delay) * time.Millisecond)
			}
		}
	}
}

// Stop 停止工作协程
func (w *Worker) Stop() {
	close(w.stopCh)
}
