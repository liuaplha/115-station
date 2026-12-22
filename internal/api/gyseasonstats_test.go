package api

import (
	"bytes"
	"log"
	"strings"
	"testing"
)

func TestGySeasonDiagnostics(t *testing.T) {
	const hash = "0123456789ABCDEF0123456789ABCDEF01234567"
	for _, tc := range []struct {
		v    any
		want string
	}{
		{nil, "空值"}, {" ", "空值"}, {false, "非字符串"}, {"bad", "长度异常"}, {strings.Repeat("!", 40), "字符格式异常"}, {"magnet:?xt=urn:btih:" + hash, "完整磁力链接"}, {hash, "有效"}, {strings.Repeat("A", 32), "有效"},
	} {
		if got := gyHashStatus(tc.v); got != tc.want {
			t.Fatalf("%v: %s", tc.v, got)
		}
	}
	newTestDB(t, "gyseasonstats.db")
	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(prev)
	d := &gyDetail{Code: 200}
	d.Downlist.List.M = []any{hash, hash, nil}
	d.Panlist.URL = []any{"https://pan.quark.cn/s/private", "https://pan.baidu.com/s/private", "https://115cdn.com/s/private", ""}
	items := gyDetailItems(d)
	gyLogSeasonDetail(gyTitle{D: "tv", ID: "P4W2"}, "S02", d, items)
	for i := range items {
		items[i].gySeason = "S02"
	}
	q := resQuery{Type: "tv", Title: "信号", multiSeason: true}
	merged, _ := mergeSeasonEntries(q, q.Title, items, "", nil, nil)
	got := resNormalize(q, merged)
	if len(got) != 2 || got[0].Kind != "magnet" || got[1].Kind != "share115" {
		t.Fatal("资源筛选结果异常")
	}
	logs := buf.String()
	for _, want := range []string{"有效磁力=2", "空值:1", "空链接=1", "夸克:1", "baidu:1", "115:1", "去重移除=1", "重复类型=map[磁力:1]", "过滤移除=2", "保留=2"} {
		if !strings.Contains(logs, want) {
			t.Errorf("缺少 %s: %s", want, logs)
		}
	}
	if strings.Contains(strings.ToLower(logs), strings.ToLower(hash)) || strings.Contains(logs, "private") {
		t.Error("诊断日志不应输出链接或哈希")
	}
}
