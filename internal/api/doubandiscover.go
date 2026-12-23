package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

// 豆瓣没有 TMDB 编号，返回独立的选片数据，不能把豆瓣编号送进订阅或入库查询。
type doubanSubject struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Rate  string `json:"rate"`
	Cover string `json:"cover"`
}

var doubanTags = map[string][]string{
	"movie": {"热门", "最新", "豆瓣高分", "华语", "经典", "冷门佳片", "欧美", "韩国", "日本", "动画"},
	"tv":    {"热门", "国产剧", "美剧", "韩剧", "日剧", "英剧", "港剧", "日本动画", "综艺", "纪录片"},
}

const doubanAgent = "115-Station/1.0 (+https://github.com/liuaplha/115-station)"
const doubanPageSize = 20

type doubanPage struct {
	sync.Mutex
	until time.Time
	items []doubanSubject
}

// 键只来自固定分类和前十页；同一页并发打开时只向豆瓣请求一次。
var doubanPages sync.Map

var doubanClient = &http.Client{
	Timeout: 10 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

func fetchDouban(ctx context.Context, key string) ([]doubanSubject, error) {
	entry, _ := doubanPages.LoadOrStore(key, &doubanPage{})
	page := entry.(*doubanPage)
	page.Lock()
	defer page.Unlock()
	if time.Now().Before(page.until) {
		return page.items, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://movie.douban.com/j/search_subjects?"+key, nil)
	if err != nil {
		return nil, err
	}
	// 默认 Go 客户端会收到 418，显式标识应用和项目地址。
	req.Header.Set("User-Agent", doubanAgent)
	resp, err := doubanClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var result struct {
		Subjects []doubanSubject `json:"subjects"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&result) != nil || result.Subjects == nil {
		return nil, errors.New("豆瓣榜单响应异常")
	}
	for i, item := range result.Subjects {
		result.Subjects[i].Cover = ""
		if m := doubanCover.FindStringSubmatch(item.Cover); m != nil {
			result.Subjects[i].Cover = "/api/douban/img?key=" + m[1] + "-" + m[2]
		}
	}
	page.items = result.Subjects
	page.until = time.Now().Add(30 * time.Minute)
	return page.items, nil
}

// 图片标签不带登录令牌。公开路由只接受数字分站和海报编号，禁止任意地址和重定向。
var doubanCover = regexp.MustCompile(`^https://img([0-9]{1,2})\.doubanio\.com/view/photo/s_ratio_poster/public/p([0-9]{1,15})\.jpg$`)
var doubanCoverKey = regexp.MustCompile(`^([0-9]{1,2})-([0-9]{1,15})$`)

func (h *Handler) DoubanImg(c *gin.Context) {
	key := c.Query("key")
	m := doubanCoverKey.FindStringSubmatch(key)
	if m == nil {
		c.Status(http.StatusBadRequest)
		return
	}
	data, err := cachedImage(h.Config.DataDir, "douban", key, 0, func() ([]byte, error) {
		imgFetchSem <- struct{}{}
		defer func() { <-imgFetchSem }()
		u := "https://img" + m[1] + ".doubanio.com/view/photo/s_ratio_poster/public/p" + m[2] + ".jpg"
		req, err := http.NewRequest(http.MethodGet, u, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Referer", "https://movie.douban.com/")
		req.Header.Set("User-Agent", doubanAgent)
		resp, err := doubanClient.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, errImgUpstream
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, imgMaxBytes+1))
		if err != nil || len(body) > imgMaxBytes || http.DetectContentType(body) != "image/jpeg" {
			return nil, errImgUpstream
		}
		return body, nil
	})
	if err != nil {
		imgMissing(c)
		return
	}
	serveImage(c, data, tmdbImgCacheControl)
}

func (h *Handler) DoubanDiscover(c *gin.Context) {
	kind, tag := c.Query("kind"), c.Query("tag")
	if kind == "" && tag == "" {
		c.JSON(http.StatusOK, gin.H{"tags": doubanTags})
		return
	}
	page, err := strconv.Atoi(c.DefaultQuery("page", "1"))
	if err != nil || page < 1 || page > 10 || !slices.Contains(doubanTags[kind], tag) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "豆瓣分类或页码无效"})
		return
	}
	params := url.Values{
		"type":       {kind},
		"tag":        {tag},
		"sort":       {"recommend"},
		"page_limit": {strconv.Itoa(doubanPageSize)},
		"page_start": {strconv.Itoa((page - 1) * doubanPageSize)},
	}
	items, err := fetchDouban(c.Request.Context(), params.Encode())
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "豆瓣榜单暂时不可用，请稍后重试或切换到 TMDB"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": items, "has_more": len(items) == doubanPageSize && page < 10})
}

var doubanSubjectID = regexp.MustCompile(`^[0-9]{1,12}$`)
var doubanYear = regexp.MustCompile(`^[12][0-9]{3}$`)
var doubanYearSlots = make(chan struct{}, 2)
var doubanYears = struct {
	sync.Mutex
	values map[string]string
}{values: make(map[string]string)}

// 分类榜单没有年份。按豆瓣编号查摘要，避免把同名电影的年份放到剧集上。
func (h *Handler) DoubanYear(c *gin.Context) {
	id := c.Query("id")
	if !doubanSubjectID.MatchString(id) {
		c.JSON(400, gin.H{"error": "无效的豆瓣编号"})
		return
	}
	c.JSON(200, gin.H{"year": fetchYear(c.Request.Context(), id)})
}

func fetchYear(ctx context.Context, id string) string {
	doubanYears.Lock()
	year, ok := doubanYears.values[id]
	doubanYears.Unlock()
	if ok {
		return year
	}
	select {
	case doubanYearSlots <- struct{}{}:
		defer func() { <-doubanYearSlots }()
	case <-ctx.Done():
		return ""
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://movie.douban.com/j/subject_abstract?subject_id="+id, nil)
	if err != nil {
		return ""
	}
	req.Header.Set("User-Agent", doubanAgent)
	resp, err := doubanClient.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	var result struct {
		Subject struct {
			ID   string `json:"id"`
			Year string `json:"release_year"`
		} `json:"subject"`
	}
	if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&result) != nil || result.Subject.ID != id {
		return ""
	}
	if doubanYear.MatchString(result.Subject.Year) {
		year = result.Subject.Year
		doubanYears.Lock()
		if len(doubanYears.values) >= 4096 {
			clear(doubanYears.values)
		}
		doubanYears.values[id] = year
		doubanYears.Unlock()
	}
	return year
}

type doubanQuery struct {
	ID    string `json:"id"`
	Kind  string `json:"media_type"`
	Title string `json:"title"`
}
type doubanDetail struct {
	Year  string      `json:"year"`
	Match *manualCand `json:"match,omitempty"`
	until time.Time
}

var detailCache = struct {
	sync.Mutex
	entries map[string]doubanDetail
}{entries: make(map[string]doubanDetail)}
var detailLocks [64]sync.Mutex
var detailSlots = make(chan struct{}, 4)

// 类型由搜索端点限定。年份和片名都一致且唯一时才允许快捷订阅。
func exactDoubanMatch(items []tmdbRawItem, q doubanQuery, year string) *manualCand {
	if year == "" {
		return nil
	}
	var found *manualCand
	for _, raw := range items {
		c := raw.cand(q.Kind)
		if c.ID <= 0 || c.Year != year || (c.Title != q.Title && c.Original != q.Title) {
			continue
		}
		if found != nil && found.ID != c.ID {
			return nil
		}
		found = &c
	}
	return found
}

// 快捷订阅直接使用匹配编号。仅在同年候选唯一时核实别名，不凭片名相似度绑定。
func matchDouban(items []tmdbRawItem, q doubanQuery, year string, detail func(string, int) (*tmdbDetail, error)) (*manualCand, error) {
	if exact := exactDoubanMatch(items, q, year); exact != nil || year == "" {
		return exact, nil
	}
	var found *manualCand
	for _, raw := range items {
		c := raw.cand(q.Kind)
		if c.ID <= 0 || c.Year != year {
			continue
		}
		if found != nil && found.ID != c.ID {
			return nil, nil
		}
		found = &c
	}
	if found == nil {
		return nil, nil
	}
	d, err := detail(q.Kind, found.ID)
	if err != nil || d == nil {
		return nil, err
	}
	for _, name := range d.Names {
		if strings.EqualFold(strings.TrimSpace(name), strings.TrimSpace(q.Title)) {
			return found, nil
		}
	}
	return nil, nil
}

func lookupDouban(ctx context.Context, tc *TmdbClient, q doubanQuery) doubanDetail {
	n, _ := strconv.ParseUint(q.ID, 10, 64)
	lock := &detailLocks[n%64]
	lock.Lock()
	defer lock.Unlock()
	key := q.Kind + ":" + q.ID + ":" + q.Title
	if tc != nil {
		key += ":" + tc.Language + ":" + tc.APIURL
	}
	detailCache.Lock()
	v, ok := detailCache.entries[key]
	detailCache.Unlock()
	if ok && time.Now().Before(v.until) {
		return v
	}
	select {
	case detailSlots <- struct{}{}:
		defer func() { <-detailSlots }()
	case <-ctx.Done():
		return doubanDetail{}
	}
	d := doubanDetail{Year: fetchYear(ctx, q.ID), until: time.Now().Add(30 * time.Minute)}
	if d.Year == "" || tc == nil || ctx.Err() != nil {
		return d
	}
	params := map[string]string{"query": q.Title, "include_adult": "false"}
	if q.Kind == "movie" {
		params["year"] = d.Year
	} else {
		params["first_air_date_year"] = d.Year
	}
	body, err := tc.get("/search/"+q.Kind, params)
	var results struct {
		Results []tmdbRawItem `json:"results"`
	}
	if err != nil || json.Unmarshal(body, &results) != nil {
		return d
	}
	d.Match, err = matchDouban(results.Results, q, d.Year, tc.detailOf)
	if err != nil {
		return d
	} // 临时请求失败时不缓存未匹配结果
	detailCache.Lock()
	if len(detailCache.entries) >= 2048 {
		clear(detailCache.entries)
	}
	detailCache.entries[key] = d
	detailCache.Unlock()
	return d
}

// 小批量合并可见卡片，限制并发和缓存容量。
func (h *Handler) DoubanDetails(c *gin.Context) {
	var queries []doubanQuery
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16384)
	if c.ShouldBindJSON(&queries) != nil || len(queries) == 0 || len(queries) > 12 {
		c.JSON(400, gin.H{"error": "请提供 1 到 12 个条目"})
		return
	}
	for _, q := range queries {
		if !doubanSubjectID.MatchString(q.ID) || (q.Kind != "movie" && q.Kind != "tv") || strings.TrimSpace(q.Title) == "" || len(q.Title) > 512 {
			c.JSON(400, gin.H{"error": "影片信息无效"})
			return
		}
	}
	tc, _ := loadTmdbClient()
	ctx := c.Request.Context()
	out := make([]doubanDetail, len(queries))
	var wg sync.WaitGroup
	for i, q := range queries {
		wg.Add(1)
		go func() { defer wg.Done(); out[i] = lookupDouban(ctx, tc, q) }()
	}
	wg.Wait()
	c.JSON(200, gin.H{"data": out})
}
