package api

import (
	"115-station/internal/config"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

type doubanTransport func(*http.Request) (*http.Response, error)

func (f doubanTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestDoubanImg(t *testing.T) {
	old := doubanClient
	t.Cleanup(func() { doubanClient = old })
	calls := 0
	doubanClient = &http.Client{Transport: doubanTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Header.Get("Referer") != "https://movie.douban.com/" || r.URL.String() != "https://img9.doubanio.com/view/photo/s_ratio_poster/public/p123.jpg" {
			t.Fatalf("海报请求异常 %v", r)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("\xff\xd8\xff" + strings.Repeat("x", 128)))}, nil
	})}
	h := &Handler{Config: &config.Config{DataDir: t.TempDir()}}
	for _, key := range []string{"https://example.org", "1-1/../2", "9-123", "9-123"} {
		w := httptest.NewRecorder()
		r := gin.New()
		r.GET("/", h.DoubanImg)
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/?key="+key, nil))
		if key == "9-123" {
			if w.Code != 200 || w.Header().Get("Content-Type") != "image/jpeg" {
				t.Fatalf("海报响应异常 %d %v", w.Code, w.Header())
			}
		} else if w.Code != 400 {
			t.Fatal("未拒绝非法海报地址")
		}
	}
	if calls != 1 {
		t.Fatalf("重复获取海报 %d 次", calls)
	}
}

func TestDoubanDiscover(t *testing.T) {
	old := doubanClient
	doubanPages.Clear()
	t.Cleanup(func() {
		doubanClient = old
		doubanPages.Clear()
	})
	calls := 0
	doubanClient = &http.Client{Transport: doubanTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		q := r.URL.Query()
		if r.URL.Host != "movie.douban.com" || q.Get("type") != "tv" || q.Get("tag") != "国产剧" || q.Get("page_start") != "20" {
			t.Fatalf("请求参数异常 %v", r.URL)
		}
		body := `{"subjects":[{"id":"123","title":"测试剧","rate":"8.0","cover":"https://example.org/a.jpg"}]}`
		if calls == 1 {
			body = "<html>访问受限</html>"
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	get := func(query string, status int) string {
		t.Helper()
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/?"+query, nil)
		(&Handler{}).DoubanDiscover(c)
		if w.Code != status {
			t.Fatalf("%s 返回 %d，预期 %d", query, w.Code, status)
		}
		return w.Body.String()
	}
	get("", 200)
	get("kind=movie&tag=国产剧", 400)
	get("kind=tv&tag=热门&page=11", 400)
	query := "kind=tv&tag=国产剧&page=2"
	get(query, 502)
	get(query, 200)
	got := get(query, 200)
	if calls != 2 || !strings.Contains(got, "测试剧") || strings.Contains(got, "example.org") {
		t.Fatalf("缓存或海报过滤异常：%d %s", calls, got)
	}
}

func TestDoubanYearAndMatch(t *testing.T) {
	old := doubanClient
	id := "987654321012"
	t.Cleanup(func() { doubanClient = old; doubanYears.Lock(); delete(doubanYears.values, id); doubanYears.Unlock() })
	calls := 0
	doubanClient = &http.Client{Transport: doubanTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Query().Get("subject_id") != id {
			t.Fatal("摘要编号错误")
		}
		value := "未知"
		if calls > 1 {
			value = "2026"
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"subject":{"id":"` + id + `","release_year":"` + value + `"}}`))}, nil
	})}
	r := gin.New()
	h := &Handler{}
	r.GET("/year", h.DoubanYear)
	r.POST("/details", h.DoubanDetails)
	for _, q := range []struct {
		id   string
		code int
		year string
	}{{"bad", 400, ""}, {id, 200, ""}, {id, 200, "2026"}, {id, 200, "2026"}} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", "/year?id="+q.id, nil))
		if w.Code != q.code || (w.Code == 200 && w.Body.String() != `{"year":"`+q.year+`"}`) {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	if calls != 2 {
		t.Fatal("未复用年份缓存")
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("POST", "/details", strings.NewReader(`[{"id":"bad"}]`)))
	if w.Code != 400 {
		t.Fatal("无效编号未拦截")
	}
	q := doubanQuery{Title: "测试", Kind: "movie"}
	items := []tmdbRawItem{{ID: 1, Title: "测试", ReleaseDate: "2020-01-01"}, {ID: 2, Title: "测试", ReleaseDate: "2026-01-01"}, {ID: 3, Name: "测试", FirstAirDate: "2026-01-01"}}
	if c := exactDoubanMatch(items, q, "2026"); c == nil || c.ID != 2 {
		t.Fatal("电影年份不匹配")
	}
	if c := exactDoubanMatch(append(items, items[1]), q, "2026"); c == nil || c.ID != 2 {
		t.Fatal("相同编号的重复结果应去重")
	}
	other := items[1]
	other.ID = 4
	if exactDoubanMatch(append(items, other), q, "2026") != nil || exactDoubanMatch(items, q, "") != nil {
		t.Fatal("未拒绝歧义匹配")
	}
	q.Kind = "tv"
	if c := exactDoubanMatch(items, q, "2026"); c == nil || c.ID != 3 {
		t.Fatal("剧集匹配错误")
	}
}

func TestDoubanAliasMatch(t *testing.T) {
	movie := tmdbRawItem{ID: 1, Title: "译名", ReleaseDate: "2026-01-01"}
	other := tmdbRawItem{ID: 2, Title: "另一部", ReleaseDate: "2026-03-01"}
	tv := tmdbRawItem{ID: 3, Name: "剧名", FirstAirDate: "2026-02-01"}
	for _, tc := range []struct {
		name, kind, title, year string
		items                   []tmdbRawItem
		want, calls             int
	}{
		{"精确优先", "movie", "译名", "2026", []tmdbRawItem{movie, other}, 1, 0},
		{"电影别名", "movie", "别名", "2026", []tmdbRawItem{movie, movie}, 1, 1},
		{"剧集别名", "tv", "别名", "2026", []tmdbRawItem{tv}, 3, 1},
		{"歧义", "movie", "别名", "2026", []tmdbRawItem{movie, other}, 0, 0},
		{"年份不符", "movie", "别名", "2025", []tmdbRawItem{movie}, 0, 0},
		{"无年份", "movie", "别名", "", []tmdbRawItem{movie}, 0, 0},
		{"仅相似", "movie", "译名2", "2026", []tmdbRawItem{movie}, 0, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			c, err := matchDouban(tc.items, doubanQuery{Kind: tc.kind, Title: tc.title}, tc.year, func(kind string, id int) (*tmdbDetail, error) {
				calls++
				if kind != tc.kind || id != tc.items[0].ID {
					t.Fatal("候选不符")
				}
				return &tmdbDetail{Names: []string{"", "别名"}}, nil
			})
			got := 0
			if c != nil {
				got = c.ID
			}
			if err != nil || got != tc.want || calls != tc.calls {
				t.Fatalf("匹配=%d 请求=%d err=%v", got, calls, err)
			}
		})
	}
}
