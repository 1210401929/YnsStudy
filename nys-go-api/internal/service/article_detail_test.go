package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"nys-go-api/internal/cache"
	"nys-go-api/internal/model"
)

func TestArticleBodyReuse(t *testing.T) {
	for _, test := range []struct {
		kind, version string
		reuse         bool
	}{
		{"public", "same", true}, {"public", "old", false}, {"public", "", false}, {"private", "same", false},
	} {
		row := map[string]any{"BLOG_TYPE": test.kind, "BODY_VERSION": "same", "MAINTEXT": "正文"}
		applyBodyVersion(row, test.version)
		if _, exists := row["MAINTEXT"]; exists == test.reuse || (row["BODY_UNCHANGED"] == true) != test.reuse || row["BODY_VERSION"] != nil {
			t.Fatal(test, row)
		}
	}
}

func TestArticleCacheIsolation(t *testing.T) {
	s := &Service{Cache: cache.NewMemoryStore()}
	loads := 0
	read := func(id string) articleBody {
		result := cachedHome[articleBody](s, t.Context(), s.articleLock(id), "article:"+id, time.Minute, func() model.Result {
			loads++
			return model.Success(articleBody{Text: id, Tags: []string{"Go"}, Series: &SeriesNav{Title: "公开目录"}})
		})
		return result.Result.(articleBody)
	}
	a := read("1")
	a.Series.Title = "作者目录"
	a.Tags[0] = "临时"
	if b := read("1"); b.Series.Title != "公开目录" || b.Tags[0] != "Go" || loads != 1 {
		t.Fatal(b, loads)
	}
	if read("2").Text != "2" || loads != 2 {
		t.Fatal("文章缓存串用")
	}
	s.invalidateHome()
	if read("1").Text != "1" || loads != 3 {
		t.Fatal("文章缓存未失效")
	}
}

func TestArticleViewBatch(t *testing.T) {
	s := &Service{}
	s.views.pending = make(map[string]int64)
	for _, id := range []string{"1", "2", "1"} {
		s.recordArticleView(id)
	}
	if s.views.pending["1"] != 2 || s.views.pending["2"] != 1 {
		t.Fatal(s.views.pending)
	}
}

func TestArticleReplyPages(t *testing.T) {
	for _, note := range []bool{false, true} {
		table, col := commentTable(note)
		run := func(_ context.Context, sql string, args ...any) ([]map[string]any, error) {
			if args[0] != "article" || !strings.Contains(sql, table) || !strings.Contains(sql, col) {
				t.Fatal(sql, args)
			}
			if strings.Contains(sql, "GROUP BY") {
				return []map[string]any{{"SUPERGUID": "a", "total": 14}, {"SUPERGUID": "b", "total": 3}}, nil
			}
			if strings.Contains(sql, "UNION ALL") {
				if strings.Count(sql, "LIMIT 10") != 2 || len(args) != 4 || args[2] != "article" {
					t.Fatal(sql, args)
				}
				return []map[string]any{{"SUPERGUID": "a"}}, nil
			}
			if args[1] != "a" || args[2] != 3 || args[3] != 10 {
				t.Fatalf("回复查询参数错误: %v", args)
			}
			return []map[string]any{{"IP": "private", "USEREMAIL": "private"}, {"GUID": "12"}, {"GUID": "13"}}, nil
		}
		roots := []map[string]any{{"GUID": "a"}, {"GUID": "b"}}
		if _, err := firstReplies(t.Context(), run, table, col, roots, []any{"article", "a", "b"}, "?,?"); err != nil || roots[0]["replyTotal"] != 14 {
			t.Fatal(roots, err)
		}
		page := replyPage(t.Context(), run, table, col, "article", "a", 10, 2).Result.(map[string]any)
		data := page["data"].([]map[string]any)
		if len(data) != 2 || page["hasMore"] != true || len(data[0]) != 0 {
			t.Fatal(page)
		}
	}
}
