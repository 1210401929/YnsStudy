package service

import (
	"context"
	"strings"

	"nys-go-api/internal/model"
)

// CommentPage 以一级评论为分页单位，保留该楼全部回复。旧客户端不传 pageSize 时仍走原接口。
func (s *Service) CommentPage(ctx context.Context, note bool, targetID string, offset, size int) model.Result {
	return readCommentPage(ctx, s.Repo.Query, note, targetID, offset, size)
}

type commentQuery func(context.Context, string, ...any) ([]map[string]any, error)

func readCommentPage(ctx context.Context, run commentQuery, note bool, targetID string, offset, size int) model.Result {
	table, column := "BLOGCOMMENT", "BLOGID"
	if note {
		table, column = "communityComment", "COMMUNITYID"
	}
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
		replies, err := run(ctx, `SELECT c.*, u.AVATAR FROM `+table+` c
 LEFT JOIN userInfo u ON c.USERCODE=u.CODE
 WHERE c.`+column+`=? AND c.SUPERGUID IN (`+marks+`)
 ORDER BY c.CREATE_TIME ASC,c.GUID ASC`, args...)
		if err != nil {
			return dbFailure("读取回复", err)
		}
		roots = append(roots, replies...)
	}
	page["data"] = stripPrivateCommentFields(model.Success(roots)).Result
	return model.Success(page)
}
