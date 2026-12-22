package api

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"115-station/internal/model"
)

// 假站只返回译名，确保并行查找不会跳过别名匹配。
func TestGyColdSearch(t *testing.T) {
	newTestDB(t, "gycold.db")
	var aliases atomic.Int32
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(50 * time.Millisecond)
		switch r.URL.Path {
		case "/3/movie/98765123", "/3/tv/98765123":
			aliases.Add(1)
			io.WriteString(w, `{"alternative_titles":{"titles":[{"title":"译名测试"}]}}`)
		case "/search":
			kind := "tv"
			if r.URL.Query().Get("q") == "电影测试" {
				kind = "mv"
			}
			fmt.Fprintf(w, `<script>_obj.search={"l":{"title":["译名测试"],"year":[2025],"d":["%s"],"i":["xyz"]}};</script>`, kind)
		case "/tv/xyz":
			io.WriteString(w, `<script>_obj.d={"id":"xyz"};</script>`)
		case "/res/downurl/tv/xyz", "/res/downurl/mv/xyz":
			io.WriteString(w, `{"code":200,"panlist":{"name":["译名测试"],"url":["https://115cdn.com/s/sample"]}}`)
		default:
			t.Errorf("unexpected %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer site.Close()
	if err := model.DB.Create(&model.TmdbConfig{ApiKey: "k", ApiUrl: site.URL}).Error; err != nil {
		t.Fatal(err)
	}
	gyCfgMu.Lock()
	old, at := gyCfgV, gyCfgAt
	gyCfgV, gyCfgAt = &gyCfg{BaseURL: site.URL}, time.Now()
	gyCfgMu.Unlock()
	defer func() { gyCfgMu.Lock(); gyCfgV, gyCfgAt = old, at; gyCfgMu.Unlock() }()
	for _, kind := range []string{"movie", "tv"} {
		key := kind + "/98765123"
		tmdbDetailMu.Lock()
		delete(tmdbDetailCache, key)
		tmdbDetailMu.Unlock()
		q := resQuery{Type: kind, TmdbID: 98765123, Title: "电影测试", Year: "2025"}
		if kind == "tv" {
			q.Title = "剧集测试"
			q.multiSeason = true
		}
		aliases.Store(0)
		start := time.Now()
		q = resQueryFor(q)
		other := resQueryFor(resQuery{TmdbID: q.TmdbID, Type: q.Type})
		r, err := gyResSearch(nil, q)
		if err != nil || len(r.Items) != 1 || !resRelevant(other, "译名测试") || aliases.Load() != 1 {
			t.Fatalf("%s: %v items=%d aliases=%d", kind, err, len(r.Items), aliases.Load())
		}
		t.Log(kind, time.Since(start))
		tmdbDetailMu.Lock()
		delete(tmdbDetailCache, key)
		tmdbDetailMu.Unlock()
	}
}
