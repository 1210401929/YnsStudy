package service

import (
	"context"
	"log"
	"time"

	"nys-go-api/internal/model"
)

func (s *Service) hasBlogSummary(ctx context.Context) bool {
	return s.Repo != nil && s.tableHasColumn(ctx, "blogInfo", "LIST_EXCERPT") && s.tableHasColumn(ctx, "blogInfo", "LIST_FIRST_IMAGE")
}

// 在清洗 HTML 后生成，和列表按需计算使用同一套文字、图片提取规则。
func prepareBlogSummary(blog map[string]any) {
	blog["LIST_EXCERPT"], blog["LIST_FIRST_IMAGE"] = summarizeHTML(model.StringValue(blog, "MAINTEXT"), listExcerptRunes)
}

// 已生成摘要的行不再传输正文。搜索需要根据命中位置截取上下文，仍按原逻辑处理。
func blogCardTextColumns(ready bool) string {
	if !ready {
		return "b.MAINTEXT"
	}
	return `b.LIST_EXCERPT, b.LIST_FIRST_IMAGE,
 CASE WHEN b.LIST_EXCERPT IS NULL OR b.LIST_FIRST_IMAGE IS NULL THEN b.MAINTEXT END AS MAINTEXT`
}

// BackfillBlogSummaries 按主键分批处理历史文章。只更新仍缺摘要且正文未变的记录，避免覆盖并发编辑。
func (s *Service) BackfillBlogSummaries(ctx context.Context) {
	if !s.hasBlogSummary(ctx) {
		return
	}
	const missing = "(LIST_EXCERPT IS NULL OR LIST_FIRST_IMAGE IS NULL)"
	const batch = 25
	var cursor any
	for ctx.Err() == nil {
		query := "SELECT GUID, MAINTEXT FROM blogInfo WHERE " + missing
		var args []any
		if cursor != nil {
			query += " AND GUID > ?"
			args = append(args, cursor)
		}
		rows, err := s.Repo.Query(ctx, query+" ORDER BY GUID LIMIT ?", append(args, batch)...)
		if err != nil {
			log.Printf("读取待补齐摘要的文章失败: %v", err)
			return
		}
		for _, row := range rows {
			cursor = model.Lookup(row, "GUID")
			prepareBlogSummary(row)
			_, err = s.Repo.Exec(ctx, "UPDATE blogInfo SET LIST_EXCERPT=?, LIST_FIRST_IMAGE=? WHERE GUID=? AND "+missing+" AND BINARY MAINTEXT <=> BINARY ?", row["LIST_EXCERPT"], row["LIST_FIRST_IMAGE"], cursor, model.Lookup(row, "MAINTEXT"))
			if err != nil {
				log.Printf("补齐文章摘要失败: %v", err)
				return
			}
		}
		if len(rows) < batch {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(150 * time.Millisecond):
		}
	}
}
