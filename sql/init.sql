-- =============================================================================
-- 分布式爬虫任务调度中心 - 数据库初始化脚本
-- 数据库: MySQL 5.7+ / 8.0+
-- 字符集: utf8mb4 (支持完整 Unicode，包括 emoji)
-- =============================================================================

-- -----------------------------------------------------------------------------
-- 创建数据库（如果不存在）
-- -----------------------------------------------------------------------------
CREATE DATABASE IF NOT EXISTS `crawler_scheduler`
    DEFAULT CHARACTER SET utf8mb4
    DEFAULT COLLATE utf8mb4_unicode_ci;

USE `crawler_scheduler`;

-- =============================================================================
-- 1. 任务定义表 (crawl_tasks)
-- =============================================================================
-- 说明：存储爬虫任务的核心配置信息，包括目标URL、抓取深度、请求头、解析规则等。
--       每个任务定义可以多次执行，执行记录存储在 crawl_executions 表中。
-- =============================================================================
CREATE TABLE IF NOT EXISTS `crawl_tasks` (
    `id`              BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '任务唯一ID，自增主键',
    `name`            VARCHAR(255)    NOT NULL                COMMENT '任务名称，便于识别和管理',
    `target_url`      VARCHAR(2048)   NOT NULL                COMMENT '目标抓取URL，支持长URL',
    `depth`           TINYINT UNSIGNED NOT NULL DEFAULT 1    COMMENT '抓取深度，1表示仅抓取目标页，2表示包含一层子链接，以此类推',
    `priority`        TINYINT UNSIGNED NOT NULL DEFAULT 5    COMMENT '任务优先级，1-10，数值越大优先级越高，默认5',
    `status`          TINYINT UNSIGNED NOT NULL DEFAULT 0    COMMENT '任务状态: 0=待执行, 1=执行中, 2=已暂停, 3=已完成, 4=已失败, 5=已取消',
    `headers`         JSON            NULL                   COMMENT '自定义HTTP请求头，JSON格式，如 {"User-Agent": "Mozilla/5.0", "Accept": "text/html"}',
    `parser_type`     VARCHAR(10)     NOT NULL DEFAULT 'xpath' COMMENT '解析规则类型: xpath, css',
    `parser_rule`     VARCHAR(1024)   NOT NULL                COMMENT '解析规则表达式，XPath或CSS Selector',
    `extract_fields`  JSON            NULL                   COMMENT '需要提取的字段配置，JSON格式，如 [{"name": "title", "selector": "//h1/text()"}, {"name": "content", "selector": "//div[@class=content]"}]',
    `max_pages`       INT UNSIGNED    NOT NULL DEFAULT 1000 COMMENT '最大抓取页面数量，防止无限爬取',
    `request_delay`   INT UNSIGNED    NOT NULL DEFAULT 1000 COMMENT '请求间隔时间(毫秒)，用于控制爬取速度，防止被封禁',
    `retry_count`     TINYINT UNSIGNED NOT NULL DEFAULT 3    COMMENT '单个请求的最大重试次数',
    `timeout`         INT UNSIGNED    NOT NULL DEFAULT 30   COMMENT '请求超时时间(秒)',
    `description`     VARCHAR(500)    NULL                   COMMENT '任务描述信息',
    `created_at`      DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '任务创建时间',
    `updated_at`      DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '任务最后更新时间',
    PRIMARY KEY (`id`),
    KEY `idx_status_priority` (`status`, `priority` DESC) COMMENT '按状态和优先级排序的复合索引，用于任务队列查询优化',
    KEY `idx_created_at` (`created_at`) COMMENT '按创建时间排序的索引',
    KEY `idx_target_url` (`target_url`(255)) COMMENT 'URL索引，用于快速查找相同URL的任务'
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='爬虫任务定义表，存储任务配置信息';

-- =============================================================================
-- 2. 任务队列表 (task_queue)
-- =============================================================================
-- 说明：存储待执行的任务队列项，支持优先级排序和去重机制。
--       调度器从该表中按优先级从高到低获取待执行任务。
-- =============================================================================
CREATE TABLE IF NOT EXISTS `task_queue` (
    `id`              BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '队列项唯一ID',
    `task_id`         BIGINT UNSIGNED NOT NULL                COMMENT '关联的任务ID，外键关联 crawl_tasks.id',
    `url`             VARCHAR(2048)   NOT NULL                COMMENT '待抓取的URL',
    `depth`           TINYINT UNSIGNED NOT NULL DEFAULT 0    COMMENT '当前URL的抓取深度',
    `priority`        TINYINT UNSIGNED NOT NULL DEFAULT 5    COMMENT '队列项优先级，从 crawl_tasks 继承',
    `status`          TINYINT UNSIGNED NOT NULL DEFAULT 0    COMMENT '队列项状态: 0=等待中, 1=处理中, 2=已完成, 3=失败',
    `url_hash`        CHAR(32)        NOT NULL                COMMENT 'URL的MD5哈希值，用于快速去重判断',
    `retry_attempts`  TINYINT UNSIGNED NOT NULL DEFAULT 0    COMMENT '已重试次数',
    `error_message`   VARCHAR(1024)   NULL                   COMMENT '最近一次错误信息',
    `queued_at`       DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '入队时间',
    `started_at`      DATETIME        NULL                   COMMENT '开始处理时间',
    `completed_at`    DATETIME        NULL                   COMMENT '处理完成时间',
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_url_hash_task` (`task_id`, `url_hash`) COMMENT '任务ID+URL哈希的唯一索引，实现任务内URL去重',
    KEY `idx_status_priority` (`status`, `priority` DESC, `queued_at`) COMMENT '按状态和优先级排序的复合索引，优化队列弹出查询',
    KEY `idx_task_id` (`task_id`) COMMENT '任务ID索引'
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='任务队列表，存储待抓取的URL队列';

-- =============================================================================
-- 3. 任务执行记录表 (crawl_executions)
-- =============================================================================
-- 说明：记录每次任务执行的详细信息，包括开始时间、结束时间、抓取页面数、状态等。
--       用于任务执行历史追溯和统计分析。
-- =============================================================================
CREATE TABLE IF NOT EXISTS `crawl_executions` (
    `id`              BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '执行记录唯一ID',
    `task_id`         BIGINT UNSIGNED NOT NULL                COMMENT '关联的任务ID',
    `status`          TINYINT UNSIGNED NOT NULL DEFAULT 0    COMMENT '执行状态: 0=进行中, 1=已完成, 2=已失败, 3=已取消',
    `pages_crawled`   INT UNSIGNED    NOT NULL DEFAULT 0    COMMENT '已抓取页面数量',
    `pages_failed`    INT UNSIGNED    NOT NULL DEFAULT 0    COMMENT '抓取失败页面数量',
    `items_extracted` INT UNSIGNED    NOT NULL DEFAULT 0    COMMENT '提取的数据条目数量',
    `started_at`      DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '执行开始时间',
    `ended_at`        DATETIME        NULL                   COMMENT '执行结束时间',
    `duration`        INT UNSIGNED    NULL                   COMMENT '执行耗时(秒)',
    `error_message`   VARCHAR(1024)   NULL                   COMMENT '错误信息',
    `created_at`      DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '记录创建时间',
    PRIMARY KEY (`id`),
    KEY `idx_task_id` (`task_id`) COMMENT '任务ID索引',
    KEY `idx_status` (`status`) COMMENT '执行状态索引',
    KEY `idx_started_at` (`started_at`) COMMENT '开始时间索引',
    CONSTRAINT `fk_executions_task` FOREIGN KEY (`task_id`) REFERENCES `crawl_tasks` (`id`) ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='任务执行记录表，存储每次任务执行的详细信息';

-- =============================================================================
-- 4. 抓取结果元数据表 (crawl_results)
-- =============================================================================
-- 说明：存储爬虫抓取结果的元数据，包括URL、HTTP状态码、页面标题、内容哈希等。
--       实际内容摘要存储在 content 字段，完整数据可根据需要扩展。
-- =============================================================================
CREATE TABLE IF NOT EXISTS `crawl_results` (
    `id`              BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '结果记录唯一ID',
    `task_id`         BIGINT UNSIGNED NOT NULL                COMMENT '关联的任务ID',
    `execution_id`    BIGINT UNSIGNED NOT NULL                COMMENT '关联的执行记录ID',
    `url`             VARCHAR(2048)   NOT NULL                COMMENT '抓取的URL',
    `url_hash`        CHAR(32)        NOT NULL                COMMENT 'URL的MD5哈希值，用于快速查找',
    `http_status`     SMALLINT UNSIGNED NOT NULL              COMMENT 'HTTP响应状态码，如 200, 404, 500 等',
    `content_type`    VARCHAR(255)    NULL                   COMMENT '响应Content-Type',
    `page_title`      VARCHAR(500)    NULL                   COMMENT '页面标题',
    `content_hash`    CHAR(32)        NULL                   COMMENT '页面内容的MD5哈希值，用于内容变化检测',
    `content_size`    INT UNSIGNED    NOT NULL DEFAULT 0    COMMENT '响应体大小(字节)',
    `extracted_data`  JSON            NULL                   COMMENT '提取的结构化数据，JSON格式',
    `response_time`   INT UNSIGNED    NULL                   COMMENT '响应时间(毫秒)',
    `crawled_at`      DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '抓取时间',
    `error_message`   VARCHAR(1024)   NULL                   COMMENT '抓取过程中的错误信息',
    PRIMARY KEY (`id`),
    KEY `idx_task_id` (`task_id`) COMMENT '任务ID索引',
    KEY `idx_execution_id` (`execution_id`) COMMENT '执行记录ID索引',
    KEY `idx_url_hash` (`url_hash`) COMMENT 'URL哈希索引，用于快速查找',
    KEY `idx_crawled_at` (`crawled_at`) COMMENT '抓取时间索引',
    CONSTRAINT `fk_results_task` FOREIGN KEY (`task_id`) REFERENCES `crawl_tasks` (`id`) ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT `fk_results_execution` FOREIGN KEY (`execution_id`) REFERENCES `crawl_executions` (`id`) ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='抓取结果元数据表，存储每次抓取的结果信息';

-- =============================================================================
-- 5. URL去重记录表 (url_dedup_log)
-- =============================================================================
-- 说明：全局URL去重记录表，用于防止在不同任务之间重复抓取相同URL。
--       通过URL哈希快速判断是否已抓取过。
-- =============================================================================
CREATE TABLE IF NOT EXISTS `url_dedup_log` (
    `id`              BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '记录唯一ID',
    `url_hash`        CHAR(32)        NOT NULL                COMMENT 'URL的MD5哈希值',
    `url`             VARCHAR(2048)   NOT NULL                COMMENT '原始URL',
    `task_id`         BIGINT UNSIGNED NOT NULL                COMMENT '首次抓取该URL的任务ID',
    `first_crawled_at` DATETIME       NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '首次抓取时间',
    `last_crawled_at` DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '最近抓取时间',
    `crawl_count`     INT UNSIGNED    NOT NULL DEFAULT 1    COMMENT '该URL被抓取的次数',
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_url_hash` (`url_hash`) COMMENT 'URL哈希唯一索引，实现全局去重',
    KEY `idx_task_id` (`task_id`) COMMENT '任务ID索引'
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='URL全局去重记录表';

-- =============================================================================
-- 初始化数据
-- =============================================================================

-- 插入示例任务配置（可选，用于测试和演示）
INSERT INTO `crawl_tasks` (`name`, `target_url`, `depth`, `priority`, `status`, `headers`, `parser_type`, `parser_rule`, `extract_fields`, `max_pages`, `request_delay`, `retry_count`, `timeout`, `description`) VALUES
(
    '示例新闻站点抓取',
    'https://example.com/news',
    2,
    8,
    0,
    '{"User-Agent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36", "Accept": "text/html,application/xhtml+xml", "Accept-Language": "zh-CN,zh;q=0.9,en;q=0.8"}',
    'xpath',
    '//div[@class="news-list"]/div[@class="news-item"]',
    '[{"name": "title", "selector": "//h2/a/text()"}, {"name": "summary", "selector": "//p[@class=summary]/text()"}, {"name": "link", "selector": "//h2/a/@href"}]',
    100,
    2000,
    3,
    30,
    '示例任务：抓取新闻站点的新闻标题、摘要和链接'
) ON DUPLICATE KEY UPDATE `name` = `name`;
