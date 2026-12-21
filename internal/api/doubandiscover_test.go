package api

import (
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
