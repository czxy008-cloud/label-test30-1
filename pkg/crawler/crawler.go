package crawler

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/antchfx/htmlquery"
	"golang.org/x/net/html"

	"github.com/crawler-scheduler/crawler-scheduler/config"
	"github.com/crawler-scheduler/crawler-scheduler/internal/model"
	"github.com/crawler-scheduler/crawler-scheduler/internal/repository"
)

// Crawler 爬虫实例
type Crawler struct {
	cfg        *config.Config
	dedupRepo  repository.DedupRepository
	httpClient *http.Client
	userAgent  string
}

// NewCrawler 创建爬虫实例
func NewCrawler(cfg *config.Config, dedupRepo repository.DedupRepository) *Crawler {
	transport := &http.Transport{
		MaxIdleConns:        100,
		IdleConnTimeout:     90 * time.Second,
		TLSHandshakeTimeout: 10 * time.Second,
	}

	client := &http.Client{
		Timeout:   time.Duration(cfg.Crawler.RequestTimeout) * time.Second,
		Transport: transport,
	}

	return &Crawler{
		cfg:        cfg,
		dedupRepo:  dedupRepo,
		httpClient: client,
		userAgent:  cfg.Crawler.UserAgent,
	}
}

// CrawlResult 爬虫抓取结果
type CrawlResult struct {
	PageResult    *model.PageResult
	Links         []string
	Error         error
}

// CrawlPage 抓取单个页面
func (c *Crawler) CrawlPage(task *model.CrawlTask, queueItem *model.TaskQueue) *CrawlResult {
	result := &CrawlResult{
		PageResult: &model.PageResult{
			URL:     queueItem.URL,
			URLHash: repository.HashURL(queueItem.URL),
		},
	}

	startTime := time.Now()

	headers := c.buildHeaders(task)
	req, err := http.NewRequest("GET", queueItem.URL, nil)
	if err != nil {
		result.Error = fmt.Errorf("创建请求失败: %w", err)
		result.PageResult.ErrorMessage = err.Error()
		return result
	}

	for key, value := range headers {
		req.Header.Set(key, value)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		result.Error = fmt.Errorf("请求失败: %w", err)
		result.PageResult.ErrorMessage = err.Error()
		return result
	}
	defer resp.Body.Close()

	result.PageResult.HTTPStatus = resp.StatusCode
	result.PageResult.ResponseTime = time.Since(startTime).Milliseconds()
	result.PageResult.ContentType = resp.Header.Get("Content-Type")

	if resp.StatusCode != http.StatusOK {
		result.Error = fmt.Errorf("HTTP状态码异常: %d", resp.StatusCode)
		result.PageResult.ErrorMessage = result.Error.Error()
		return result
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		result.Error = fmt.Errorf("读取响应体失败: %w", err)
		result.PageResult.ErrorMessage = err.Error()
		return result
	}

	result.PageResult.ContentSize = len(body)
	result.PageResult.ContentHash = hashContent(body)

	contentType := resp.Header.Get("Content-Type")
	if !strings.HasPrefix(contentType, "text/html") {
		result.PageResult.ExtractedData = map[string]interface{}{
			"content_type": contentType,
			"size":         len(body),
		}
		return result
	}

	doc, err := html.Parse(strings.NewReader(string(body)))
	if err != nil {
		result.Error = fmt.Errorf("解析HTML失败: %w", err)
		result.PageResult.ErrorMessage = err.Error()
		return result
	}

	result.PageResult.PageTitle = extractTitle(doc)

	if len(task.ExtractFields) > 0 {
		extractedData, err := c.extractData(doc, task)
		if err != nil {
			result.PageResult.ErrorMessage = fmt.Sprintf("数据提取警告: %v", err)
		} else {
			result.PageResult.ExtractedData = extractedData
		}
	}

	if queueItem.Depth < task.Depth {
		result.Links = c.extractLinks(doc, queueItem.URL)
	}

	return result
}

// buildHeaders 构建请求头
func (c *Crawler) buildHeaders(task *model.CrawlTask) map[string]string {
	headers := map[string]string{
		"User-Agent": c.userAgent,
		"Accept":     "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8",
	}

	if len(task.Headers) > 0 {
		var customHeaders map[string]string
		if err := json.Unmarshal(task.Headers, &customHeaders); err == nil {
			for k, v := range customHeaders {
				headers[k] = v
			}
		}
	}

	return headers
}

// extractTitle 提取页面标题
func extractTitle(doc *html.Node) string {
	var title string
	var traverse func(*html.Node)
	traverse = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "title" {
			if n.FirstChild != nil {
				title = n.FirstChild.Data
			}
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			traverse(c)
		}
	}
	traverse(doc)
	return title
}

// extractData 根据解析规则提取数据
// 解析流程：先使用 ParserRule 选择容器节点，再在每个容器内使用 ExtractFields 提取字段
func (c *Crawler) extractData(doc *html.Node, task *model.CrawlTask) (map[string]interface{}, error) {
	var fields []model.ExtractField
	if err := json.Unmarshal(task.ExtractFields, &fields); err != nil {
		return nil, fmt.Errorf("解析提取字段配置失败: %w", err)
	}

	var containers []interface{}

	if task.ParserType == "xpath" {
		containerNodes := htmlquery.Find(doc, task.ParserRule)
		for _, node := range containerNodes {
			containers = append(containers, node)
		}
	} else if task.ParserType == "css" {
		docQuery := goquery.NewDocumentFromNode(doc)
		containerSelection := docQuery.Find(task.ParserRule)
		containerSelection.Each(func(i int, s *goquery.Selection) {
			containers = append(containers, s)
		})
	}

	if len(containers) == 0 {
		return map[string]interface{}{}, nil
	}

	if len(containers) == 1 {
		return c.extractFromContainer(containers[0], task.ParserType, fields), nil
	}

	result := make(map[string]interface{})
	for _, field := range fields {
		var values []string
		for _, container := range containers {
			val := c.extractFieldFromContainer(container, task.ParserType, field.Selector)
			if val != "" {
				values = append(values, val)
			}
		}
		if len(values) == 1 {
			result[field.Name] = values[0]
		} else if len(values) > 1 {
			result[field.Name] = values
		} else {
			result[field.Name] = ""
		}
	}

	return result, nil
}

// extractFromContainer 从单个容器中提取所有字段
func (c *Crawler) extractFromContainer(container interface{}, parserType string, fields []model.ExtractField) map[string]interface{} {
	result := make(map[string]interface{})
	for _, field := range fields {
		val := c.extractFieldFromContainer(container, parserType, field.Selector)
		result[field.Name] = val
	}
	return result
}

// extractFieldFromContainer 从容器中提取单个字段值
func (c *Crawler) extractFieldFromContainer(container interface{}, parserType string, selector string) string {
	if parserType == "xpath" {
		if node, ok := container.(*html.Node); ok {
			fieldNodes := htmlquery.Find(node, selector)
			if len(fieldNodes) > 0 {
				return strings.TrimSpace(htmlquery.InnerText(fieldNodes[0]))
			}
		}
	} else if parserType == "css" {
		if sel, ok := container.(*goquery.Selection); ok {
			fieldSelection := sel.Find(selector)
			if fieldSelection.Length() > 0 {
				return strings.TrimSpace(fieldSelection.First().Text())
			}
		}
	}
	return ""
}

// extractLinks 提取页面中的所有链接
func (c *Crawler) extractLinks(doc *html.Node, baseURL string) []string {
	var links []string
	seen := make(map[string]bool)

	base, err := url.Parse(baseURL)
	if err != nil {
		return links
	}

	var traverse func(*html.Node)
	traverse = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "a" {
			for _, attr := range n.Attr {
				if attr.Key == "href" {
					link := attr.Val
					absolute := resolveURL(base, link)
					if absolute != "" && !seen[absolute] {
						seen[absolute] = true
						links = append(links, absolute)
					}
					break
				}
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			traverse(child)
		}
	}
	traverse(doc)

	return links
}

// resolveURL 将相对URL解析为绝对URL
func resolveURL(base *url.URL, ref string) string {
	if ref == "" || strings.HasPrefix(ref, "#") || strings.HasPrefix(ref, "javascript:") {
		return ""
	}

	refURL, err := url.Parse(ref)
	if err != nil {
		return ""
	}

	if refURL.IsAbs() {
		if refURL.Scheme == "http" || refURL.Scheme == "https" {
			return refURL.String()
		}
		return ""
	}

	absolute := base.ResolveReference(refURL)
	return absolute.String()
}

// hashContent 计算内容哈希
func hashContent(content []byte) string {
	h := md5.Sum(content)
	return hex.EncodeToString(h[:])
}

// URLFilter URL过滤器，用于过滤不需要的URL
type URLFilter struct {
	allowPatterns    []*regexp.Regexp
	denyPatterns     []*regexp.Regexp
	allowedDomains   []string
	mu               sync.RWMutex
}

// NewURLFilter 创建URL过滤器
func NewURLFilter(allowPatterns, denyPatterns []string, allowedDomains []string) (*URLFilter, error) {
	f := &URLFilter{
		allowedDomains: allowedDomains,
	}

	for _, pattern := range allowPatterns {
		re, err := regexp.Compile(pattern)
		if err != nil {
			return nil, fmt.Errorf("编译允许模式失败: %w", err)
		}
		f.allowPatterns = append(f.allowPatterns, re)
	}

	for _, pattern := range denyPatterns {
		re, err := regexp.Compile(pattern)
		if err != nil {
			return nil, fmt.Errorf("编译拒绝模式失败: %w", err)
		}
		f.denyPatterns = append(f.denyPatterns, re)
	}

	return f, nil
}

// IsAllowed 判断URL是否允许抓取
func (f *URLFilter) IsAllowed(rawURL string) bool {
	f.mu.RLock()
	defer f.mu.RUnlock()

	parsed, err := url.Parse(rawURL)
	if err != nil {
		return false
	}

	if len(f.allowedDomains) > 0 {
		domainMatch := false
		for _, domain := range f.allowedDomains {
			if strings.HasSuffix(parsed.Hostname(), domain) {
				domainMatch = true
				break
			}
		}
		if !domainMatch {
			return false
		}
	}

	for _, pattern := range f.denyPatterns {
		if pattern.MatchString(rawURL) {
			return false
		}
	}

	if len(f.allowPatterns) > 0 {
		for _, pattern := range f.allowPatterns {
			if pattern.MatchString(rawURL) {
				return true
			}
		}
		return false
	}

	return true
}

// URLDeduplicator URL去重器
type URLDeduplicator struct {
	seen    map[string]bool
	mu      sync.RWMutex
}

// NewURLDeduplicator 创建URL去重器
func NewURLDeduplicator() *URLDeduplicator {
	return &URLDeduplicator{
		seen: make(map[string]bool),
	}
}

// IsDuplicate 检查URL是否重复
func (d *URLDeduplicator) IsDuplicate(urlHash string) bool {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.seen[urlHash]
}

// Add 添加URL到已见集合
func (d *URLDeduplicator) Add(urlHash string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.seen[urlHash] = true
}

// Clear 清空已见集合
func (d *URLDeduplicator) Clear() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.seen = make(map[string]bool)
}
