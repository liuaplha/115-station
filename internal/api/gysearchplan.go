package api

import (
	"net/url"
	"sync"
	"time"
)

// 只短暂复用最近一次的站内编号。重新搜索仍实时获取每季的资源列表。
type gySearchPlan struct {
	title   gyTitle
	list    []gyTitle
	seasons map[string]string
	failed  bool
}
type gyPlanKey struct {
	base, user, title, original, year string
	id                                int
}

func gyKey(q resQuery) gyPlanKey {
	cfg := loadGyCfg()
	return gyPlanKey{cfg.BaseURL, cfg.Username, q.Title, q.OrigTitle, q.Year, q.TmdbID}
}

var gyLast struct {
	sync.Mutex
	key  gyPlanKey
	at   time.Time
	plan *gySearchPlan
}

func gyRecentPlan(q resQuery) *gySearchPlan {
	key := gyKey(q)
	gyLast.Lock()
	defer gyLast.Unlock()
	if gyLast.key == key && time.Since(gyLast.at) < time.Minute {
		return gyLast.plan
	}
	return nil
}

func gyRememberPlan(q resQuery, plan *gySearchPlan) {
	key := gyKey(q)
	gyLast.Lock()
	defer gyLast.Unlock()
	gyLast.key, gyLast.at, gyLast.plan = key, time.Now(), plan
}

func gyFindTitle(q resQuery) ([]gyTitle, *gyTitle, error) {
	list, err := gySearchTitles(q.Title)
	if err != nil {
		return nil, nil, err
	}
	t := gyPickTitle(q, list)
	if t == nil && q.OrigTitle != "" && titleKey(q.OrigTitle) != titleKey(q.Title) {
		more, err := gySearchTitles(q.OrigTitle)
		if err != nil {
			return nil, nil, err
		}
		list = append(list, more...)
		t = gyPickTitle(q, list)
	}

	return list, t, nil
}

type gySeasonResult struct {
	detail *gyDetail
	err    error
}

// 首次搜索时主条目与分季页互不依赖。分季页返回后用空闲的请求位读取续季，最多同时两次请求。
func gyFetchSeasons(q resQuery, plan *gySearchPlan) map[string]gySeasonResult {
	t := plan.title
	results := map[string]gySeasonResult{}
	if !q.multiSeason {
		d, err := gyFetchDetail(t)
		results[t.ID] = gySeasonResult{d, err}
		return results
	}
	ids := make(chan string)
	var mu sync.Mutex
	var wg sync.WaitGroup
	worker := func() {
		for id := range ids {
			detail, err := gyFetchDetail(gyTitle{D: t.D, ID: id})
			mu.Lock()
			results[id] = gySeasonResult{detail, err}
			mu.Unlock()
		}
	}
	wg.Go(worker)
	ids <- t.ID
	// 已缓存的计划只读。未识别到季数时不缓存，下一次刷新可以重试。
	if plan.seasons == nil {
		page, err := gyGet("/" + t.D + "/" + url.PathEscape(t.ID))
		plan.failed = err != nil
		plan.seasons = gySeasonOptions(page, t)
		if len(plan.seasons) > 0 {
			gyRememberPlan(q, plan)
		}
	}
	if len(plan.seasons) > 1 {
		wg.Go(worker)
		for id := range plan.seasons {
			if id != t.ID {
				ids <- id
			}
		}
	}
	close(ids)
	wg.Wait()
	return results
}
