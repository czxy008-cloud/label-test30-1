package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	_ "github.com/go-sql-driver/mysql"

	"github.com/crawler-scheduler/crawler-scheduler/config"
	"github.com/crawler-scheduler/crawler-scheduler/internal/handler"
	"github.com/crawler-scheduler/crawler-scheduler/internal/repository"
	"github.com/crawler-scheduler/crawler-scheduler/internal/scheduler"
	"github.com/crawler-scheduler/crawler-scheduler/internal/service"
	"github.com/crawler-scheduler/crawler-scheduler/pkg/crawler"
)

func main() {
	cfg := config.Load()

	gin.SetMode(cfg.Server.Mode)

	db, err := initDB(cfg)
	if err != nil {
		log.Fatalf("初始化数据库失败: %v", err)
	}
	defer db.Close()

	log.Println("数据库连接已建立")

	taskRepo := repository.NewTaskRepository(db)
	queueRepo := repository.NewQueueRepository(db)
	execRepo := repository.NewExecutionRepository(db)
	resultRepo := repository.NewResultRepository(db)
	dedupRepo := repository.NewDedupRepository(db)

	taskService := service.NewTaskService(taskRepo)
	queueService := service.NewQueueService(queueRepo)
	execService := service.NewExecutionService(execRepo)
	resultService := service.NewResultService(resultRepo, taskRepo)

	crawlerInstance := crawler.NewCrawler(cfg, dedupRepo)

	sched := scheduler.NewScheduler(cfg, taskService, queueService, execService, resultService, crawlerInstance, taskRepo, queueRepo, dedupRepo)

	h := handler.NewHandler(taskService, queueService, execService, resultService, sched)

	router := gin.New()
	router.Use(gin.Recovery())
	router.Use(gin.Logger())

	h.RegisterRoutes(router)

	srv := &http.Server{
		Addr:         cfg.Server.Addr(),
		Handler:      router,
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
	}

	go func() {
		log.Printf("HTTP服务启动，监听地址: %s", cfg.Server.Addr())
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("HTTP服务启动失败: %v", err)
		}
	}()

	if err := sched.Start(); err != nil {
		log.Fatalf("调度器启动失败: %v", err)
	}

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("正在关闭服务...")

	sched.Stop()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		log.Fatalf("服务强制关闭: %v", err)
	}

	log.Println("服务已优雅关闭")
}

func initDB(cfg *config.Config) (*sql.DB, error) {
	db, err := sql.Open("mysql", cfg.Database.DSN())
	if err != nil {
		return nil, err
	}

	db.SetMaxOpenConns(cfg.Database.MaxOpenConns)
	db.SetMaxIdleConns(cfg.Database.MaxIdleConns)
	db.SetConnMaxLifetime(time.Hour)
	db.SetConnMaxIdleTime(10 * time.Minute)

	if err := db.Ping(); err != nil {
		return nil, err
	}

	return db, nil
}
