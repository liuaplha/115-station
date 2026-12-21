package api

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"golang.org/x/net/html"
)

var gySeasonLabel = regexp.MustCompile(`^\s*([1-9][0-9]?)\s*[.．、]\s*(.+)$`)
var gySeasonID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,80}$`)

// 只接受包含当前影片的同一组季选项。页面给出的地址只取本站影片 ID，不跟随外链。
func gySeasonOptions(page string, current gyTitle) map[string]string {
	if page == "" {
		return nil
	}
	// 观影用 xle 的两组并行数据渲染季数下拉框。cblist 是相关推荐，不能混入。
	if raw, ok := gyObjJSON(page, "d"); ok {
		var detail struct {
			ID  string `json:"id"`
			Xle struct {
				IDs    []string `json:"u"`
				Titles []string `json:"t"`
			} `json:"xle"`
		}
		if json.Unmarshal([]byte(raw), &detail) == nil && (detail.ID == "" || detail.ID == current.ID) {
			x := detail.Xle
			if len(x.IDs) == len(x.Titles) && len(x.IDs) > 1 && len(x.IDs) <= 50 {
				result := map[string]string{}
				for i, id := range x.IDs {
					if m := gySeasonLabel.FindStringSubmatch(x.Titles[i]); m != nil && gySeasonID.MatchString(id) {
						result[id] = fmt.Sprintf("S%02s", m[1])
					}
				}
				if result[current.ID] != "" && len(result) > 1 {
					return result
				}
			}
		}
	}
	if !strings.Contains(page, "<select") {
		return nil
	}
	doc, err := html.Parse(strings.NewReader(page))
	if err != nil {
		return nil
	}
	for sel := range doc.Descendants() {
		if sel.Data != "select" || sel.Type != html.ElementNode {
			continue
		}
		seasonSelect := false
		for _, a := range sel.Attr {
			if a.Key == "id" && a.Val == "season" {
				seasonSelect = true
			}
		}
		if !seasonSelect {
			continue
		}
		result := map[string]string{}
		for opt := range sel.Descendants() {
			if opt.Type != html.ElementNode || opt.Data != "option" {
				continue
			}
			var label strings.Builder
			for n := range opt.Descendants() {
				if n.Type == html.TextNode {
					label.WriteString(n.Data)
				}
			}
			m := gySeasonLabel.FindStringSubmatch(label.String())
			if m == nil {
				continue
			}
			id := ""
			for _, a := range opt.Attr {
				if a.Key != "value" {
					continue
				}
				value := strings.TrimSpace(a.Val)
				if gySeasonID.MatchString(value) {
					id = value
					break
				}
			}
			if id != "" {
				result[id] = fmt.Sprintf("S%02s", m[1])
			}
		}
		if result[current.ID] != "" && len(result) > 1 && len(result) <= 50 {
			return result
		}
	}
	return nil
}
