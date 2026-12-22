package api

import (
	"cmp"
	"log"
	"net/url"
	"strings"
)

// 只输出固定分类，不把站点返回的链接、提取码或原始哈希写入日志。
func gyHashStatus(v any) string {
	if v == nil {
		return "空值"
	}
	_, ok := v.(string)
	hash := strings.TrimSpace(gyAnyStr(v))
	switch {
	case reGyHash.MatchString(hash):
		return "有效"
	case !ok:
		return "非字符串"
	case hash == "":
		return "空值"
	case strings.HasPrefix(strings.ToLower(hash), "magnet:"):
		return "完整磁力链接"
	case len(hash) != 32 && len(hash) != 40:
		return "长度异常"
	default:
		return "字符格式异常"
	}
}

func gyResourceType(it ResourceItem) string {
	switch it.Kind {
	case "magnet":
		return "磁力"
	case "ed2k":
		return "ed2k"
	case "share115":
		return "115"
	}
	switch it.Pan {
	case "baidu", "xunlei", "uc", "tianyi", "mobile", "weiyun", "lanzou":
		return it.Pan
	}
	if u, err := url.Parse(it.URL); err == nil {
		host := strings.ToLower(u.Hostname())
		for _, domain := range []string{"quark.cn", "alipan.com", "aliyundrive.com", "123pan.com", "123pan.cn", "123684.com", "123684.cn", "123865.com", "123865.cn", "123912.com", "123912.cn", "115.com", "115cdn.com"} {
			if host == domain || strings.HasSuffix(host, "."+domain) {
				switch domain {
				case "quark.cn":
					return "夸克"
				case "alipan.com", "aliyundrive.com":
					return "阿里"
				case "115.com", "115cdn.com":
					return "115域名未识别为分享"
				default:
					return "123云盘"
				}
			}
		}
	}
	return "其他或未识别"
}

func gyLogSeasonDetail(t gyTitle, season string, d *gyDetail, items []ResourceItem) {
	hashes := map[string]int{}
	for _, v := range d.Downlist.List.M {
		hashes[gyHashStatus(v)]++
	}
	pans := map[string]int{}
	empty := 0
	for _, v := range d.Panlist.URL {
		link := strings.TrimSpace(gyAnyStr(v))
		if link == "" {
			empty++
			continue
		}
		kind, _, pan := resKindOf(link, "")
		pans[gyResourceType(ResourceItem{Kind: kind, Pan: pan, URL: link})]++
	}
	log.Printf("[观影分季] %s/%s %s 接口码=%d 原始磁力=%d 有效磁力=%d 磁力校验=%v 网盘=%d 空链接=%d 网盘分类=%v 解析=%d", t.D, t.ID, firstNonEmptyStr(season, "未标季"), d.Code, len(d.Downlist.List.M), hashes["有效"], hashes, len(d.Panlist.URL), empty, pans, len(items))
}

type gyFilterStats struct {
	total, removed int
	drop, keep     map[string]int
}

func gyCountFilter(stats map[string]*gyFilterStats, it ResourceItem, removed bool) {
	season := cmp.Or(it.gySeason, it.Tags.Season, resSeasonOf(it.Title), "未标季")
	st := stats[season]
	if st == nil {
		st = &gyFilterStats{drop: map[string]int{}, keep: map[string]int{}}
		stats[season] = st
	}
	st.total++
	if removed {
		st.removed++
		st.drop[gyResourceType(it)]++
	} else {
		st.keep[gyResourceType(it)]++
	}
}
