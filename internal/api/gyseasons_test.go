package api

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const signalPage = `<select id="season" onchange="s_f(this,'tv')" style="width: 76px;"><option selected="" value="pel8">1. 信号</option><option value="P4W2">2. 第二个信号</option></select>`

func TestGySeasonOptions(t *testing.T) {
	current := gyTitle{D: "tv", ID: "pel8", Title: "信号"}
	page := signalPage
	linked := gySeasonOptions(page, current)
	if len(linked) != 2 || linked["pel8"] != "S01" || linked["P4W2"] != "S02" {
		t.Fatal(linked)
	}
	calls := 0
	load := func() ([]ResourceItem, error) {
		calls++
		return []ResourceItem{{URL: "second", gySeason: linked["P4W2"], Title: "Renamed.COMPLETE"}}, nil
	}
	q := resQuery{Type: "tv", TmdbID: 1, Title: "信号", Year: "2016"}
	out, _ := mergeSeasonEntries(q, "信号", nil, "", []seasonEntry{{"P4W2", "第二个信号", "2026", load}, {"P4W2", "", "", load}}, linked)
	if calls != 1 || len(out) != 1 || out[0].Tags.Season != "S02" {
		t.Fatal(out)
	}
	if gySeasonOptions("", current) != nil || gySeasonOptions(page, gyTitle{D: "tv", ID: "other"}) != nil {
		t.Fatal("不应匹配其他剧")
	}
}

const signalRawPage = `<script>_obj.d={"title":"信号","dir":"tv","xle":{"u":["pel8","P4W2"],"t":["1. 信号","2. 第二个信号"],"s":["1",""]},"id":"pel8"};_obj.cblist={"t":["第二个信号","秘密森林"],"u":["P4W2","Rapr"]};_BT.PC.HTML('content');</script>`

func TestGyRawSeasonOptions(t *testing.T) {
	current := gyTitle{ID: "pel8", D: "tv"}
	got := gySeasonOptions(signalRawPage, current)
	if len(got) != 2 || got["pel8"] != "S01" || got["P4W2"] != "S02" {
		t.Fatal(got)
	}
	for _, page := range []string{
		`_obj.d={"xle":{"u":["pel8","b"],"t":["1. A"]}};`,
		`_obj.d={"xle":{"u":["pel8","../b"],"t":["1. A","2. B"]}};`,
		`_obj.d={"id":"other","xle":{"u":["pel8","b"],"t":["1. A","2. B"]}};`,
	} {
		if got := gySeasonOptions(page, current); got != nil {
			t.Fatal(got)
		}
	}
}

func TestGyLinkedSearch(t *testing.T) {
	newTestDB(t, "linkedgy.db")
	var metadata, resources atomic.Int32
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/res/") {
			resources.Add(1)
		} else {
			metadata.Add(1)
		}
		time.Sleep(50 * time.Millisecond)
		switch r.URL.Path {
		case "/search":
			io.WriteString(w, `<script>_obj.search={"l":{"title":["信号"],"year":[2016],"d":["tv"],"i":["pel8"]}};</script>`)
		case "/tv/pel8":
			io.WriteString(w, signalRawPage)
		case "/res/downurl/tv/pel8":
			io.WriteString(w, `{"code":200,"panlist":{"name":["信号"],"url":["https://115cdn.com/s/first"]}}`)
		case "/res/downurl/tv/P4W2":
			io.WriteString(w, `{"code":200,"panlist":{"name":["Renamed.COMPLETE"],"url":["https://115cdn.com/s/second"]}}`)
		default:
			t.Errorf("unexpected %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer site.Close()
	gyCfgMu.Lock()
	old, at := gyCfgV, gyCfgAt
	gyCfgV, gyCfgAt = &gyCfg{BaseURL: site.URL}, time.Now()
	gyCfgMu.Unlock()
	defer func() { gyCfgMu.Lock(); gyCfgV, gyCfgAt = old, at; gyCfgMu.Unlock() }()
	q := resQuery{Type: "tv", TmdbID: 1, Title: "信号", Year: "2016", multiSeason: true}
	start := time.Now()
	r, err := gyResSearch(nil, q)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(r.Note, "站内关联 2 季") {
		t.Fatal(r.Note)
	}
	items := resNormalize(q, r.Items)
	if len(items) != 2 || items[0].Tags.Season != "S01" || items[1].Tags.Season != "S02" || !items[1].Relevant {
		t.Fatalf("%s %+v", r.Note, items)
	}
	t.Log("首次搜索", time.Since(start))
	start = time.Now()
	again, err := gyResSearch(nil, q)
	t.Log("重新搜索", time.Since(start))
	if err != nil || len(again.Items) != 2 || metadata.Load() != 2 || resources.Load() != 4 {
		t.Fatalf("重复搜索异常 metadata=%d resources=%d err=%v", metadata.Load(), resources.Load(), err)
	}
}
