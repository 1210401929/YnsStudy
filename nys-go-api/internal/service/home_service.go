package service

import (
	"context"
	"strconv"
	"sync"
	"time"

	"nys-go-api/internal/model"
)

func (s *Service) GetHomeData(ctx context.Context) model.Result {
	return cachedHome[map[string]any](s, ctx, &s.home.sidebar, "sidebar", 3*time.Minute, func() model.Result {
		return s.queryHomeData(ctx)
	})
}

func (s *Service) queryHomeData(ctx context.Context) model.Result {
	// 两条独立查询链并行，单次请求最多使用两个数据库连接。
	var side sync.WaitGroup
	var hotBlogs, hotFiles model.Result
	side.Go(func() {
		hotBlogs = s.getHotBlogs(ctx)
		hotFiles = s.SelectList(ctx, "SELECT GUID, ORIGINALFILENAME, DOWNNUM FROM fileInfo ORDER BY DOWNNUM DESC LIMIT 5", nil)
	})
	authors := s.GetHighQualityAuthors(ctx, 4)
	blogTags, err := s.PopularBlogTags(ctx, 30)
	if err != nil {
		blogTags = []map[string]any{}
	}
	blogSeries, err := s.PublicSeriesList(ctx, "", "hot", 5)
	if err != nil {
		blogSeries = []map[string]any{}
	}
	side.Wait()
	for _, result := range []model.Result{hotBlogs, hotFiles, authors} {
		if result.IsError {
			return result
		}
	}
	return model.Success(map[string]any{
		"hotBlogData": hotBlogs.Result,
		"hotFileData": hotFiles.Result,
		"higAuthor":   authors.Result,
		"blogTags":    blogTags,
		"blogSeries":  blogSeries,
	})
}

// GetWebsiteStatistics 是网站统计接口（首页封面、关于页），数据见 SiteStatistics，缓存 5 分钟
func (s *Service) GetWebsiteStatistics(ctx context.Context) model.Result {
	stats, err := s.SiteStatistics(ctx)
	if err != nil || stats == nil {
		return model.Failure("获取网站统计失败")
	}
	return model.Success(stats)
}

func (s *Service) GetHighQualityAuthors(ctx context.Context, limit int) model.Result {
	if limit <= 0 {
		limit = 4
	}
	if limit > 100 {
		limit = 100
	}
	query := `SELECT
u.USERCODE,
COALESCE(info.NAME, '') AS USERNAME,
COALESCE(info.REMARK, '') AS REMARK,
COALESCE(b.article_count, 0) AS ARTICLE_COUNT,
COALESCE(f.followers, 0) AS FOLLOWER_COUNT,
COALESCE(info.AVATAR, '') AS AVATAR,
COALESCE(b.article_count, 0) + COALESCE(f.followers, 0) * 2 AS TOTAL_SCORE
FROM (
  SELECT USERCODE FROM blogInfo
  UNION
  SELECT FOLLOWUSERCODE AS USERCODE FROM userFollow
) u
LEFT JOIN (SELECT USERCODE, COUNT(*) article_count FROM blogInfo GROUP BY USERCODE) b ON u.USERCODE = b.USERCODE
LEFT JOIN (SELECT FOLLOWUSERCODE, COUNT(*) followers FROM userFollow GROUP BY FOLLOWUSERCODE) f ON u.USERCODE = f.FOLLOWUSERCODE
LEFT JOIN userInfo info ON u.USERCODE = info.CODE
ORDER BY TOTAL_SCORE DESC LIMIT ?`
	return s.SelectList(ctx, query, []any{limit})
}

func (s *Service) GetAllPublicBlogIDs(ctx context.Context) model.Result {
	lastModified := "CREATE_TIME"
	if s.blogInfoHasUpdateTime(ctx) {
		lastModified = "COALESCE(UPDATE_TIME, CREATE_TIME)"
	}
	query := "SELECT GUID, CREATE_TIME, " + lastModified + " AS LAST_MODIFIED FROM blogInfo WHERE BLOG_TYPE = 'public' ORDER BY CREATE_TIME DESC"
	return s.SelectList(ctx, query, nil)
}

// RSSItemLimit 是 RSS 输出的文章数。Bing 等搜索引擎会把 RSS 当作补充 sitemap 读取，条目太少时旧文章不会被提交。
const RSSItemLimit = 20

func (s *Service) GetLatestBlogs(ctx context.Context) model.Result {
	return s.SelectList(ctx, "SELECT * FROM blogInfo WHERE BLOG_TYPE = 'public' ORDER BY CREATE_TIME DESC LIMIT ?", []any{RSSItemLimit})
}

type HomeTopics struct {
	Tags   []map[string]any
	Series []map[string]any
}

type HomeCover struct {
	Articles []map[string]any
	Owner    SiteOwner
	Topics   HomeTopics
}

// 只缓存封面需要的公开数据，HTML 每次使用当前部署的前端入口生成。
func (s *Service) GetHomeCover(ctx context.Context) model.Result {
	return cachedHome[HomeCover](s, ctx, &s.home.cover, "cover", time.Minute, func() model.Result {
		result := s.GetLatestBlogsForSEO(ctx, 10)
		if result.IsError {
			return result
		}
		articles, _ := result.Result.([]map[string]any)
		cover := HomeCover{Articles: articles, Owner: s.GetSiteOwner(ctx)}
		// 仅展示达到收录标准的专题。单个栏目读失败时仍展示其余部分。
		if tags, err := s.GetIndexableBlogTags(ctx); err == nil {
			cover.Topics.Tags = tags[:min(20, len(tags))]
		}
		if series, err := s.PublicSeriesList(ctx, "", "hot", 6); err == nil {
			for _, row := range series {
				if model.IntValue(row, "ARTICLE_COUNT") >= SeriesIndexableMin {
					cover.Topics.Series = append(cover.Topics.Series, row)
				}
			}
		}
		return model.Success(cover)
	})
}

// GetLatestBlogsForSEO 仅查询首页服务端 HTML 所需的轻量字段，避免读取大段文章正文。
func (s *Service) GetLatestBlogsForSEO(ctx context.Context, limit int) model.Result {
	if limit <= 0 {
		limit = 10
	}
	if limit > 20 {
		limit = 20
	}
	// USERNUM 用于把作者名链接到作者主页
	query := `SELECT b.GUID, b.BLOG_TITLE, b.USERNAME, b.CREATE_TIME, u.USERNUM
FROM blogInfo b
LEFT JOIN userInfo u ON b.USERCODE = u.CODE
WHERE b.BLOG_TYPE = 'public'
ORDER BY b.CREATE_TIME DESC
LIMIT ?`
	load := func() model.Result { return s.SelectList(ctx, query, []any{limit}) }
	if limit != 6 {
		return load()
	}
	return cachedHome[[]map[string]any](s, ctx, &s.home.latest, "latest:"+strconv.Itoa(limit), time.Minute, load)
}

func (s *Service) getHotBlogs(ctx context.Context) model.Result {
	query := `SELECT b.GUID, b.BLOG_TITLE, b.USERNAME, b.VIEW_PAGE,
COALESCE(c.COMMENT_COUNT, 0) AS COMMENT_COUNT,
COALESCE(gl.LIKE_COUNT, 0) AS LIKE_COUNT,
COALESCE(gl.COLLECT_COUNT, 0) AS COLLECT_COUNT,
(COALESCE(c.COMMENT_COUNT, 0) * 5 + COALESCE(b.VIEW_PAGE, 0)
 + COALESCE(gl.LIKE_COUNT, 0) * 3 + COALESCE(gl.COLLECT_COUNT, 0) * 4
 - (UNIX_TIMESTAMP(NOW()) - UNIX_TIMESTAMP(b.CREATE_TIME)) / 3600 * 0.2) AS HOT_SCORE
FROM blogInfo b
LEFT JOIN (SELECT BLOGID, COUNT(DISTINCT GUID) COMMENT_COUNT FROM blogComment GROUP BY BLOGID) c ON b.GUID = c.BLOGID
LEFT JOIN (
 SELECT BLOGID,
 SUM(CASE WHEN TYPE = 'like' THEN 1 ELSE 0 END) LIKE_COUNT,
 SUM(CASE WHEN TYPE = 'collect' THEN 1 ELSE 0 END) COLLECT_COUNT
 FROM blogGiveLike GROUP BY BLOGID
) gl ON b.GUID = gl.BLOGID
WHERE b.BLOG_TYPE = 'public'
ORDER BY HOT_SCORE DESC LIMIT 10`
	return s.SelectList(ctx, query, nil)
}

func parseLimit(value string, fallback int) int {
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}
