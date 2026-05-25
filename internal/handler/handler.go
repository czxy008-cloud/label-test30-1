package handler

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/crawler-scheduler/crawler-scheduler/internal/model"
	"github.com/crawler-scheduler/crawler-scheduler/internal/scheduler"
	"github.com/crawler-scheduler/crawler-scheduler/internal/service"
)

// Handler HTTP处理器
type Handler struct {
	taskService   *service.TaskService
	queueService  *service.QueueService
	execService   *service.ExecutionService
	resultService *service.ResultService
	scheduler     *scheduler.Scheduler
}

// NewHandler 创建HTTP处理器
func NewHandler(
	taskService *service.TaskService,
	queueService *service.QueueService,
	execService *service.ExecutionService,
	resultService *service.ResultService,
	scheduler *scheduler.Scheduler,
) *Handler {
	return &Handler{
		taskService:   taskService,
		queueService:  queueService,
		execService:   execService,
		resultService: resultService,
		scheduler:     scheduler,
	}
}

// Response 统一响应结构
type Response struct {
	Code    int         `json:"code"`
	Message string      `json:"message"`
	Data    interface{} `json:"data,omitempty"`
}

// Pagination 分页信息
type Pagination struct {
	Page     int `json:"page"`
	PageSize int `json:"page_size"`
	Total    int `json:"total"`
	Pages    int `json:"pages"`
}

// success 成功响应
func success(c *gin.Context, data interface{}) {
	c.JSON(http.StatusOK, Response{
		Code:    0,
		Message: "success",
		Data:    data,
	})
}

// fail 失败响应
func fail(c *gin.Context, httpStatus int, msg string) {
	c.JSON(httpStatus, Response{
		Code:    httpStatus,
		Message: msg,
	})
}

// ==================== 任务管理接口 ====================

// CreateTask 创建任务
// POST /api/v1/tasks
func (h *Handler) CreateTask(c *gin.Context) {
	var req model.TaskCreateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, fmt.Sprintf("参数错误: %v", err))
		return
	}

	task, err := h.taskService.CreateTask(&req)
	if err != nil {
		fail(c, http.StatusInternalServerError, err.Error())
		return
	}

	success(c, task.ToResponse())
}

// GetTask 获取任务详情
// GET /api/v1/tasks/:id
func (h *Handler) GetTask(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		fail(c, http.StatusBadRequest, "无效的任务ID")
		return
	}

	task, err := h.taskService.GetTask(id)
	if err != nil {
		fail(c, http.StatusNotFound, err.Error())
		return
	}

	success(c, task.ToResponse())
}

// ListTasks 获取任务列表
// GET /api/v1/tasks
func (h *Handler) ListTasks(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))

	var status *model.TaskStatus
	if statusStr := c.Query("status"); statusStr != "" {
		statusInt, err := strconv.Atoi(statusStr)
		if err != nil {
			fail(c, http.StatusBadRequest, "无效的状态参数")
			return
		}
		s := model.TaskStatus(statusInt)
		status = &s
	}

	tasks, total, err := h.taskService.ListTasks(status, page, pageSize)
	if err != nil {
		fail(c, http.StatusInternalServerError, err.Error())
		return
	}

	var taskResponses []model.TaskResponse
	for _, task := range tasks {
		taskResponses = append(taskResponses, task.ToResponse())
	}

	success(c, gin.H{
		"list": taskResponses,
		"pagination": Pagination{
			Page:     page,
			PageSize: pageSize,
			Total:    total,
			Pages:    (total + pageSize - 1) / pageSize,
		},
	})
}

// UpdateTask 更新任务
// PUT /api/v1/tasks/:id
func (h *Handler) UpdateTask(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		fail(c, http.StatusBadRequest, "无效的任务ID")
		return
	}

	var req model.TaskUpdateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, fmt.Sprintf("参数错误: %v", err))
		return
	}

	if err := h.taskService.UpdateTask(id, &req); err != nil {
		fail(c, http.StatusInternalServerError, err.Error())
		return
	}

	success(c, nil)
}

// DeleteTask 删除任务
// DELETE /api/v1/tasks/:id
func (h *Handler) DeleteTask(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		fail(c, http.StatusBadRequest, "无效的任务ID")
		return
	}

	if h.scheduler.IsTaskRunning(id) {
		fail(c, http.StatusBadRequest, "任务正在执行中，无法删除")
		return
	}

	if err := h.taskService.DeleteTask(id); err != nil {
		fail(c, http.StatusInternalServerError, err.Error())
		return
	}

	success(c, nil)
}

// PauseTask 暂停任务
// POST /api/v1/tasks/:id/pause
func (h *Handler) PauseTask(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		fail(c, http.StatusBadRequest, "无效的任务ID")
		return
	}

	if err := h.taskService.PauseTask(id); err != nil {
		fail(c, http.StatusInternalServerError, err.Error())
		return
	}

	success(c, nil)
}

// ResumeTask 恢复任务
// POST /api/v1/tasks/:id/resume
func (h *Handler) ResumeTask(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		fail(c, http.StatusBadRequest, "无效的任务ID")
		return
	}

	if err := h.taskService.ResumeTask(id); err != nil {
		fail(c, http.StatusInternalServerError, err.Error())
		return
	}

	success(c, nil)
}

// CancelTask 取消任务
// POST /api/v1/tasks/:id/cancel
func (h *Handler) CancelTask(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		fail(c, http.StatusBadRequest, "无效的任务ID")
		return
	}

	if err := h.taskService.CancelTask(id); err != nil {
		fail(c, http.StatusInternalServerError, err.Error())
		return
	}

	success(c, nil)
}

// ==================== 队列管理接口 ====================

// GetQueue 获取任务队列
// GET /api/v1/tasks/:id/queue
func (h *Handler) GetQueue(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		fail(c, http.StatusBadRequest, "无效的任务ID")
		return
	}

	var status *model.QueueStatus
	if statusStr := c.Query("status"); statusStr != "" {
		statusInt, err := strconv.Atoi(statusStr)
		if err != nil {
			fail(c, http.StatusBadRequest, "无效的状态参数")
			return
		}
		s := model.QueueStatus(statusInt)
		status = &s
	}

	items, err := h.queueService.GetQueueByTaskID(id, status)
	if err != nil {
		fail(c, http.StatusInternalServerError, err.Error())
		return
	}

	success(c, items)
}

// ClearQueue 清空任务队列
// DELETE /api/v1/tasks/:id/queue
func (h *Handler) ClearQueue(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		fail(c, http.StatusBadRequest, "无效的任务ID")
		return
	}

	if err := h.queueService.ClearQueue(id); err != nil {
		fail(c, http.StatusInternalServerError, err.Error())
		return
	}

	success(c, nil)
}

// ==================== 执行记录接口 ====================

// GetExecutions 获取任务执行记录
// GET /api/v1/tasks/:id/executions
func (h *Handler) GetExecutions(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		fail(c, http.StatusBadRequest, "无效的任务ID")
		return
	}

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))

	execs, total, err := h.execService.GetExecutionsByTaskID(id, page, pageSize)
	if err != nil {
		fail(c, http.StatusInternalServerError, err.Error())
		return
	}

	success(c, gin.H{
		"list": execs,
		"pagination": Pagination{
			Page:     page,
			PageSize: pageSize,
			Total:    total,
			Pages:    (total + pageSize - 1) / pageSize,
		},
	})
}

// GetExecution 获取执行记录详情
// GET /api/v1/executions/:id
func (h *Handler) GetExecution(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		fail(c, http.StatusBadRequest, "无效的执行记录ID")
		return
	}

	exec, err := h.execService.GetExecution(id)
	if err != nil {
		fail(c, http.StatusNotFound, err.Error())
		return
	}

	success(c, exec)
}

// ==================== 结果数据接口 ====================

// GetResults 获取抓取结果
// GET /api/v1/tasks/:id/results
func (h *Handler) GetResults(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		fail(c, http.StatusBadRequest, "无效的任务ID")
		return
	}

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))

	results, total, err := h.resultService.GetResultsByTaskID(id, page, pageSize)
	if err != nil {
		fail(c, http.StatusInternalServerError, err.Error())
		return
	}

	success(c, gin.H{
		"list": results,
		"pagination": Pagination{
			Page:     page,
			PageSize: pageSize,
			Total:    total,
			Pages:    (total + pageSize - 1) / pageSize,
		},
	})
}

// GetExecutionResults 获取执行记录的抓取结果
// GET /api/v1/executions/:id/results
func (h *Handler) GetExecutionResults(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		fail(c, http.StatusBadRequest, "无效的执行记录ID")
		return
	}

	results, err := h.resultService.GetResultsByExecutionID(id)
	if err != nil {
		fail(c, http.StatusInternalServerError, err.Error())
		return
	}

	success(c, results)
}

// ExportResults 导出抓取结果
// GET /api/v1/tasks/:id/export
func (h *Handler) ExportResults(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		fail(c, http.StatusBadRequest, "无效的任务ID")
		return
	}

	format := c.DefaultQuery("format", "json")

	var startTime, endTime time.Time
	if startStr := c.Query("start_time"); startStr != "" {
		startTime, err = time.Parse(time.RFC3339, startStr)
		if err != nil {
			fail(c, http.StatusBadRequest, "无效的开始时间格式")
			return
		}
	}
	if endStr := c.Query("end_time"); endStr != "" {
		endTime, err = time.Parse(time.RFC3339, endStr)
		if err != nil {
			fail(c, http.StatusBadRequest, "无效的结束时间格式")
			return
		}
	}

	exportResult, err := h.resultService.ExportResults(id, startTime, endTime)
	if err != nil {
		fail(c, http.StatusInternalServerError, err.Error())
		return
	}

	switch format {
	case "csv":
		h.exportCSV(c, exportResult)
	case "json":
		h.exportJSON(c, exportResult)
	default:
		fail(c, http.StatusBadRequest, "不支持的导出格式，支持: json, csv")
	}
}

func (h *Handler) exportJSON(c *gin.Context, result *model.ExportResult) {
	c.Header("Content-Type", "application/json; charset=utf-8")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=crawl_results_%d_%s.json", result.TaskID, time.Now().Format("20060102_150405")))

	data, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		fail(c, http.StatusInternalServerError, "JSON序列化失败")
		return
	}

	c.Data(http.StatusOK, "application/json", data)
}

func (h *Handler) exportCSV(c *gin.Context, result *model.ExportResult) {
	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=crawl_results_%d_%s.csv", result.TaskID, time.Now().Format("20060102_150405")))

	c.Writer.Write([]byte("\uFEFF"))

	writer := csv.NewWriter(c.Writer)
	defer writer.Flush()

	writer.Write([]string{"ID", "URL", "HTTP状态码", "页面标题", "内容大小", "响应时间(ms)", "抓取时间", "提取数据"})

	for _, r := range result.Results {
		extractedData := ""
		if r.ExtractedData != nil {
			extractedData = string(r.ExtractedData)
		}

		writer.Write([]string{
			strconv.FormatUint(r.ID, 10),
			r.URL,
			strconv.Itoa(int(r.HTTPStatus)),
			r.PageTitle,
			strconv.Itoa(int(r.ContentSize)),
			strconv.Itoa(int(r.ResponseTime)),
			r.CrawledAt.Format(time.RFC3339),
			extractedData,
		})
	}
}

// DeleteResults 删除抓取结果
// DELETE /api/v1/tasks/:id/results
func (h *Handler) DeleteResults(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		fail(c, http.StatusBadRequest, "无效的任务ID")
		return
	}

	if err := h.resultService.DeleteResults(id); err != nil {
		fail(c, http.StatusInternalServerError, err.Error())
		return
	}

	success(c, nil)
}

// ==================== 系统状态接口 ====================

// GetSystemStatus 获取系统状态
// GET /api/v1/system/status
func (h *Handler) GetSystemStatus(c *gin.Context) {
	runningTasks := h.scheduler.GetRunningTasks()

	success(c, gin.H{
		"running_tasks_count": len(runningTasks),
		"running_tasks":       runningTasks,
		"timestamp":           time.Now(),
	})
}

// HealthCheck 健康检查
// GET /api/v1/health
func (h *Handler) HealthCheck(c *gin.Context) {
	success(c, gin.H{
		"status":    "ok",
		"timestamp": time.Now(),
	})
}

// ==================== 路由注册 ====================

// RegisterRoutes 注册所有路由
func (h *Handler) RegisterRoutes(router *gin.Engine) {
	api := router.Group("/api/v1")
	{
		api.GET("/health", h.HealthCheck)
		api.GET("/system/status", h.GetSystemStatus)

		tasks := api.Group("/tasks")
		{
			tasks.POST("", h.CreateTask)
			tasks.GET("", h.ListTasks)
			tasks.GET("/:id", h.GetTask)
			tasks.PUT("/:id", h.UpdateTask)
			tasks.DELETE("/:id", h.DeleteTask)
			tasks.POST("/:id/pause", h.PauseTask)
			tasks.POST("/:id/resume", h.ResumeTask)
			tasks.POST("/:id/cancel", h.CancelTask)
			tasks.GET("/:id/queue", h.GetQueue)
			tasks.DELETE("/:id/queue", h.ClearQueue)
			tasks.GET("/:id/executions", h.GetExecutions)
			tasks.GET("/:id/results", h.GetResults)
			tasks.GET("/:id/export", h.ExportResults)
			tasks.DELETE("/:id/results", h.DeleteResults)
		}

		executions := api.Group("/executions")
		{
			executions.GET("/:id", h.GetExecution)
			executions.GET("/:id/results", h.GetExecutionResults)
		}
	}
}
