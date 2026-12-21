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
