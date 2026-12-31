package service

import (
	"context"
	"strings"

	"nys-go-api/internal/model"
)

// 一级评论分页。只有声明支持回复分页的客户端才截断长楼，旧客户端保留全部回复。
func (s *Service) CommentPage(ctx context.Context, note bool, targetID string, offset, size int, parent string, paged bool) model.Result {
	if parent != "" {
		table, column := commentTable(note)
		return replyPage(ctx, s.Repo.Query, table, column, targetID, parent, offset, size)
	}
	return readCommentPage(ctx, s.Repo.Query, note, targetID, offset, size, paged)
}

type commentQuery func(context.Context, string, ...any) ([]map[string]any, error)

func commentTable(note bool) (string, string) {
	table, column := "BLOGCOMMENT", "BLOGID"
	if note {
		table, column = "communityComment", "COMMUNITYID"
	}
	return table, column
}

func readCommentPage(ctx context.Context, run commentQuery, note bool, targetID string, offset, size int, paged bool) model.Result {
	table, column := commentTable(note)
	if size < 1 {
		size = 5
	}
	if size > 30 {
		size = 30
	}
	if offset < 0 {
		offset = 0
	}
	// 原有前端把找不到父评论的旧回复当作一级评论显示。父子必须属于同一篇内容。
	query := `SELECT c.*, u.AVATAR FROM ` + table + ` c
 LEFT JOIN ` + table + ` p ON p.GUID=c.SUPERGUID AND p.` + column + "=c." + column + `
 LEFT JOIN userInfo u ON c.USERCODE=u.CODE
 WHERE c.` + column + `=? AND p.GUID IS NULL
 ORDER BY c.CREATE_TIME DESC, c.GUID DESC LIMIT ? OFFSET ?`
	roots, err := run(ctx, query, targetID, size+1, offset)
	if err != nil {
		return dbFailure("读取评论", err)
	}
	more := len(roots) > size
	if more {
		roots = roots[:size]
	}
	page := map[string]any{"hasMore": more, "nextOffset": offset + len(roots)}
	if offset == 0 {
		counts, err := run(ctx, "SELECT COUNT(*) AS total FROM "+table+" WHERE "+column+"=?", targetID)
		if err != nil {
			return dbFailure("统计评论", err)
		}
		page["total"] = firstCount(counts)
	}
	if len(roots) > 0 && (offset != 0 || more || model.IntValue(page, "total") > len(roots)) {
		args := []any{targetID}
		for _, root := range roots {
			args = append(args, model.Lookup(root, "GUID"))
		}
		marks := strings.TrimSuffix(strings.Repeat("?,", len(roots)), ",")
		var replies []map[string]any
		if paged {
			replies, err = firstReplies(ctx, run, table, column, roots, args, marks)
		} else {
			replies, err = run(ctx, `SELECT c.*, u.AVATAR FROM `+table+` c
 LEFT JOIN userInfo u ON c.USERCODE=u.CODE
 WHERE c.`+column+`=? AND c.SUPERGUID IN (`+marks+`)
 ORDER BY c.CREATE_TIME ASC,c.GUID ASC`, args...)
		}
		if err != nil {
			return dbFailure("读取回复", err)
		}
		roots = append(roots, replies...)
	}
	page["data"] = stripPrivateCommentFields(model.Success(roots)).Result
	return model.Success(page)
}

// 仅新客户端按楼层分批读取。先统计每楼回复数，长楼在 SQL 中截断，避免拉回全部正文。
func firstReplies(ctx context.Context, run commentQuery, table, column string, roots []map[string]any, args []any, marks string) ([]map[string]any, error) {
	counts, err := run(ctx, "SELECT SUPERGUID,COUNT(*) AS total FROM "+table+" WHERE "+column+"=? AND SUPERGUID IN ("+marks+") GROUP BY SUPERGUID", args...)
	if err != nil || len(counts) == 0 {
		return nil, err
	}
	totals := map[string]int{}
	parts := []string{}
	bind := []any{}
	for _, c := range counts {
		id := model.StringValue(c, "SUPERGUID")
		totals[id] = model.IntValue(c, "total")
		parts = append(parts, "SELECT * FROM "+table+" WHERE "+column+"=? AND SUPERGUID=? ORDER BY CREATE_TIME,GUID LIMIT 10")
		bind = append(bind, args[0], id)
	}
	for _, root := range roots {
		root["replyTotal"] = totals[model.StringValue(root, "GUID")]
	}
	inner := parts[0]
	if len(parts) > 1 {
		inner = "(" + strings.Join(parts, ") UNION ALL (") + ")"
	}
	return run(ctx, "SELECT c.*,u.AVATAR FROM ("+inner+") c LEFT JOIN userInfo u ON c.USERCODE=u.CODE ORDER BY c.CREATE_TIME,c.GUID", bind...)
}

func replyPage(ctx context.Context, run commentQuery, table, column, target, parent string, offset, size int) model.Result {
	size = min(30, max(1, size))
	rows, err := run(ctx, "SELECT c.*,u.AVATAR FROM "+table+" c LEFT JOIN userInfo u ON c.USERCODE=u.CODE WHERE c."+column+"=? AND c.SUPERGUID=? ORDER BY c.CREATE_TIME,c.GUID LIMIT ? OFFSET ?", target, parent, size+1, max(0, offset))
	if err != nil {
		return dbFailure("读取回复", err)
	}
	more := len(rows) > size
	if more {
		rows = rows[:size]
	}
	return model.Success(map[string]any{"data": stripPrivateCommentFields(model.Success(rows)).Result, "hasMore": more})
}
