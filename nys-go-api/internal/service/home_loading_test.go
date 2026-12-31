package service

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"nys-go-api/internal/cache"
	"nys-go-api/internal/model"
)

func TestHomeCacheConcurrentMissAndInvalidation(t *testing.T) {
	s := &Service{Cache: cache.NewMemoryStore()}
	var reads atomic.Int32
	get := func() model.Result {
		return cachedHome[HomeCover](s, t.Context(), &s.home.cover, "cover", time.Minute, func() model.Result {
			reads.Add(1)
			return model.Success(HomeCover{Articles: []map[string]any{{"GUID": int64(9007199254740993)}}})
		})
	}
	var group sync.WaitGroup
	for range 24 {
		group.Go(func() {
			cover := get().Result.(HomeCover)
			if model.StringValue(cover.Articles[0], "GUID") != "9007199254740993" {
				t.Error("编号不应丢失精度")
			}
		})
	}
	group.Wait()
	if reads.Load() != 1 {
		t.Fatalf("并发冷启动查库 %d 次", reads.Load())
	}
	s.invalidateHome()
	get()
	if reads.Load() != 2 {
		t.Fatal("文章可见性变化后应重新读取")
	}
}

func TestHomeCacheLateWriteAndErrors(t *testing.T) {
	s := &Service{Cache: cache.NewMemoryStore()}
	get := func(load func() model.Result) model.Result {
		return cachedHome[map[string]any](s, t.Context(), &s.home.cards, "cards", time.Minute, load)
	}
	get(func() model.Result {
		s.invalidateHome()
		return model.Success(map[string]any{"title": "旧标题"})
	})
	if !get(func() model.Result { return model.Failure("暂不可用") }).IsError {
		t.Fatal("旧版本的迟到结果被复用")
	}
	if get(func() model.Result { return model.Success(map[string]any{"title": "新标题"}) }).IsError {
		t.Fatal("不应缓存错误")
	}
}

type failingHomeStore struct{ cache.Store }

func (failingHomeStore) Set(context.Context, string, string, time.Duration) error {
	return errors.New("offline")
}

func TestHomeCacheRecovery(t *testing.T) {
	store := cache.NewMemoryStore()
	s := &Service{Cache: store}
	get := func(title string) string {
		result := cachedHome[map[string]any](s, t.Context(), &s.home.cards, "cards", time.Minute, func() model.Result { return model.Success(map[string]any{"title": title}) })
		return result.Result.(map[string]any)["title"].(string)
	}
	get("旧标题")
	s.Cache = failingHomeStore{store}
	s.invalidateHome()
	if get("新标题") != "新标题" {
		t.Fatal("写入失败后应绕过旧缓存")
	}
	s.Cache = store
	if get("恢复后") != "恢复后" || get("不应查库") != "恢复后" {
		t.Fatal("恢复后必须先更新缓存版本")
	}
}

func TestPrecomputedAndLegacyCards(t *testing.T) {
	content := "<p>" + strings.Repeat("字", 350) + "关键词</p><img src='/cover.webp'>"
	card := map[string]any{"MAINTEXT": content}
	prepareBlogSummary(card)
	card["MAINTEXT"] = nil
	rows := []map[string]any{card, {"MAINTEXT": content, "LIST_EXCERPT": nil}, {"MAINTEXT": nil, "LIST_EXCERPT": "", "LIST_FIRST_IMAGE": ""}}
	stripSearchText(replaceTextWithKeywordSummary(rows, "MAINTEXT", ""))
	for _, row := range rows[:2] {
		if row["EXCERPT"] != strings.Repeat("字", 200) || row["FIRST_IMAGE"] != "/cover.webp" || len(row) != 2 {
			t.Fatalf("列表与原摘要不同: %v", row)
		}
	}
	if rows[2]["EXCERPT"] != "" || rows[2]["FIRST_IMAGE"] != "" {
		t.Fatal("空内容不应出现占位文本")
	}
	search := []map[string]any{{"MAINTEXT": content, "LIST_EXCERPT": "旧摘要"}}
	stripSearchText(replaceTextWithKeywordSummary(search, "MAINTEXT", "关键词"))
	if !strings.Contains(search[0]["EXCERPT"].(string), "关键词") {
		t.Fatal("搜索应优先展示命中内容")
	}
}

func TestCommentPageKeepsThreadsTogether(t *testing.T) {
	for _, note := range []bool{false, true} {
		column := "BLOGID"
		if note {
			column = "COMMUNITYID"
		}
		calls := 0
		run := func(_ context.Context, q string, args ...any) ([]map[string]any, error) {
			calls++
			if !strings.Contains(q, column) || args[0] != "42" {
				t.Fatal("查询未约束到目标文章或随记")
			}
			switch calls {
			case 1:
				if args[1] != 3 || args[2] != 0 {
					t.Fatal("应多取一层判断是否还有下一页")
				}
				return []map[string]any{{"GUID": "a", "USEREMAIL": "private"}, {"GUID": "b"}, {"GUID": "c"}}, nil
			case 2:
				return []map[string]any{{"total": 6}}, nil
			default:
				if len(args) != 3 || args[1] != "a" || args[2] != "b" {
					t.Fatal("回复应只查询本页")
				}
				return []map[string]any{{"GUID": "reply", "SUPERGUID": "a", "IP": "private"}}, nil
			}
		}
		page := readCommentPage(t.Context(), run, note, "42", 0, 2, false).Result.(map[string]any)
		rows := page["data"].([]map[string]any)
		if len(rows) != 3 || page["hasMore"] != true || page["nextOffset"] != 2 || page["total"] != int64(6) || rows[2]["SUPERGUID"] != "a" {
			t.Fatal(page)
		}
		if rows[0]["USEREMAIL"] != nil || rows[2]["IP"] != nil {
			t.Fatal("评论不应返回邮箱和 IP")
		}
	}
}
