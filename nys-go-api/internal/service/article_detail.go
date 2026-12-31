package service

import (
	"context"
	"crypto/sha256"
	"fmt"
	"hash/fnv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"nys-go-api/internal/model"
)

func (s *Service) articleLock(id string) *sync.Mutex {
	h := fnv.New32a()
	_, _ = h.Write([]byte(id))
	return &s.articleLocks[h.Sum32()%uint32(len(s.articleLocks))]
}

type articleBody struct {
	Text    string
	Version string
	Tags    []string
	Series  *SeriesNav
}

// 权限和元数据始终由数据库确认。只缓存公开正文、标签和公开系列，不缓存作者视角。
func (s *Service) articleDetail(ctx context.Context, id, userCode string) (map[string]any, error) {
	columns := "b.GUID,b.BLOG_TITLE,b.BLOG_TYPE,b.USERCODE,b.USERNAME,b.CREATE_TIME,b.VIEW_PAGE,b.CAT_ID,u.AVATAR,u.USERNUM"
	if s.tableHasColumn(ctx, "blogInfo", "UPDATE_TIME") {
		columns += ",b.UPDATE_TIME"
	}
	if s.seriesReady(ctx) {
		columns += ",b.SERIES_ID"
	}
	query := "SELECT " + columns + " FROM blogInfo b LEFT JOIN userInfo u ON b.USERCODE=u.CODE WHERE b.GUID=? AND (b.BLOG_TYPE='public'"
	args := []any{strings.TrimSpace(id)}
	if userCode != "" {
		query += " OR b.USERCODE=?"
		args = append(args, userCode)
	}
	rows, err := s.Repo.Query(ctx, query+") LIMIT 1", args...)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	row := rows[0]
	guid := model.StringValue(row, "GUID")
	public := model.StringValue(row, "BLOG_TYPE") == "public"
	author := userCode != "" && userCode == model.StringValue(row, "USERCODE")
	if !public && !author {
		return nil, nil
	}

	var loadErr error
	load := func() model.Result {
		// 在两次读取之间文章可能转为私密或被删除。
		sql := "SELECT MAINTEXT FROM blogInfo WHERE GUID=? AND BLOG_TYPE=? AND USERCODE=? LIMIT 1"
		body, e := s.Repo.Query(ctx, sql, guid, row["BLOG_TYPE"], row["USERCODE"])
		if e != nil || len(body) == 0 {
			loadErr = e
			return model.Success(nil)
		}
		s.attachTags(ctx, TagTargetBlog, rows)
		tags, _ := row["TAGS"].([]string)
		text := model.StringValue(body[0], "MAINTEXT")
		content := articleBody{Text: text, Tags: tags}
		if public {
			content.Version = fmt.Sprintf("%x", sha256.Sum256([]byte(text)))
			content.Series = s.ArticleSeriesNav(ctx, row, false)
		}
		return model.Success(content)
	}
	var result model.Result
	if public {
		result = cachedHome[articleBody](s, ctx, s.articleLock(guid), "article:"+guid, time.Minute, load)
	} else {
		result = load()
	}
	content, ok := result.Result.(articleBody)
	if !ok {
		return nil, loadErr
	}
	row["MAINTEXT"], row["TAGS"], row["SERIES"] = content.Text, content.Tags, content.Series
	if author {
		row["SERIES"] = s.ArticleSeriesNav(ctx, row, true)
	}
	if public {
		row["BODY_VERSION"] = content.Version
	}
	return row, nil
}

func (s *Service) GetBlogVersion(c *gin.Context, id, version string) model.Result {
	userCode := ""
	if user, err := s.CurrentUser(c); err == nil {
		userCode = user.Code
	}
	row, err := s.articleDetail(contextOf(c), id, userCode)
	if err != nil {
		return dbFailure("查询文章", err)
	}
	if row == nil {
		return model.Success([]map[string]any{})
	}
	if _, viewing := c.Get(adminViewContext); !viewing {
		s.recordArticleView(model.StringValue(row, "GUID"))
	}
	applyBodyVersion(row, version)
	return model.Success([]map[string]any{row})
}

func applyBodyVersion(row map[string]any, version string) {
	if version != "" && row["BLOG_TYPE"] == "public" && row["BODY_VERSION"] == version {
		delete(row, "MAINTEXT")
		row["BODY_UNCHANGED"] = true
	}
	delete(row, "BODY_VERSION")
}

func (s *Service) GetPublicBlogForSEO(ctx context.Context, id string) (map[string]any, bool, error) {
	row, err := s.articleDetail(ctx, id, "")
	return row, row != nil, err
}
