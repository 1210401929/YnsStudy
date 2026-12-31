package controller

import (
	"fmt"
	"strings"

	"github.com/gin-gonic/gin"

	"nys-go-api/internal/service"
)

func (h *Controller) registerBlogRoutes(router *gin.Engine) {
	h.registerAnnouncementRoutes(router.Group("/blog-api/sso"))
	h.registerArticleRoutes(router.Group("/blog-api/blog"))
	h.registerSeriesRoutes(router.Group("/blog-api/series"))
	h.registerCommunityRoutes(router.Group("/blog-api/community"))
	h.registerGuestbookRoutes(router.Group("/blog-api/guestbook"))
	h.registerFriendLinkRoutes(router.Group("/blog-api/friendLink"))
	h.registerResourceRoutes(router.Group("/blog-api/resource"))
	h.registerUserInformationRoutes(router.Group("/blog-api/userInformation"))
	h.registerHomeRoutes(router.Group("/blog-api/home"))
	h.registerLuluRoutes(router.Group("/blog-api/lulu"))
	h.registerAdminRoutes(router.Group("/blog-api/admin"))
	router.Any("/blog-api/file/consistencyFileCheck", h.consistencyFileCheck)
}

func (h *Controller) registerAnnouncementRoutes(group *gin.RouterGroup) {
	group.Any("/addAnnouncement", func(c *gin.Context) {
		body, ok := requireBody(c)
		if ok {
			writeResult(c, h.service.AddAnnouncement(c, nestedMap(body, "announcement")))
		}
	})
	group.Any("/editAnnouncement", func(c *gin.Context) {
		body, ok := requireBody(c)
		if ok {
			writeResult(c, h.service.EditAnnouncement(c, nestedMap(body, "announcement")))
		}
	})
	group.Any("/getAllAnnouncement", func(c *gin.Context) { writeResult(c, h.service.GetAllAnnouncements(c.Request.Context())) })
	group.Any("/getAnnouncementByType", func(c *gin.Context) {
		body, ok := requireBody(c)
		if ok {
			writeResult(c, h.service.GetAnnouncementsByType(c.Request.Context(), stringParam(body, "type")))
		}
	})
	group.Any("/deleteAnnouncement", func(c *gin.Context) {
		body, ok := requireBody(c)
		if ok {
			writeResult(c, h.service.DeleteAnnouncement(c, stringParam(body, "guid")))
		}
	})
}

func (h *Controller) registerArticleRoutes(group *gin.RouterGroup) {
	group.Any("/addBlog", h.addBlog)
	group.POST("/aiArticleTask", func(c *gin.Context) {
		writeResult(c, h.service.GetAIArticleTask(c))
	})
	group.POST("/saveAiArticleTask", func(c *gin.Context) {
		body, ok := requireBody(c)
		if ok {
			writeResult(c, h.service.SetAIArticleTask(c, service.AIArticleOptions{
				Topic:           stringParam(body, "topic"),
				TargetWords:     intParam(body, "targetWords", 0),
				Tone:            stringParam(body, "tone"),
				IntervalMinutes: intParam(body, "intervalMinutes", 0),
				Enabled:         asBoolValue(body["enabled"]),
			}))
		}
	})
	group.Any("/deleteBlog", func(c *gin.Context) {
		body, ok := requireBody(c)
		if ok {
			writeResult(c, h.service.DeleteBlog(c, stringParam(body, "guid")))
		}
	})
	group.Any("/updateBlog", h.updateBlog)
	group.Any("/getUserBlog", func(c *gin.Context) { writeResult(c, h.service.GetCurrentUserBlogs(c)) })
	group.Any("/getUserBlogByUserCode", func(c *gin.Context) {
		body, ok := requireBody(c)
		if ok {
			writeResult(c, h.service.GetBlogsByUser(c.Request.Context(), stringParam(body, "userCode"), true))
		}
	})
	group.Any("/updateBlogCatId", h.updateBlogCategory)
	group.Any("/getBlog", func(c *gin.Context) {
		body, ok := requireBody(c)
		if ok {
			writeResult(c, h.service.GetBlogVersion(c, stringParam(body, "blogId"), stringParam(body, "bodyVersion")))
		}
	})
	group.Any("/getAllBlog", h.getAllBlogs)
	// 文章标签：热门标签（只统计公开文章），以及某个标签下的公开文章（标签页使用）
	group.Any("/getBlogTags", func(c *gin.Context) {
		body, _ := readBody(c)
		writeResult(c, h.service.GetBlogTags(c.Request.Context(), intParam(body, "limit", 30)))
	})
	group.Any("/getTagArticles", func(c *gin.Context) {
		body, ok := requireBody(c)
		if ok {
			writeResult(c, h.service.GetBlogTagArticles(c.Request.Context(), stringParam(body, "tag"), intParam(body, "page", 1)))
		}
	})
	group.Any("/getArticleLinks", func(c *gin.Context) {
		body, ok := requireBody(c)
		if ok {
			writeResult(c, h.service.GetArticleLinks(c.Request.Context(), stringParam(body, "blogId")))
		}
	})
	group.Any("/addBlogCat", func(c *gin.Context) {
		body, ok := requireBody(c)
		if ok {
			writeResult(c, h.service.AddBlogCategory(c, nestedMap(body, "blogCat")))
		}
	})
	group.Any("/updateBlogCat", func(c *gin.Context) {
		body, ok := requireBody(c)
		if ok {
			writeResult(c, h.service.UpdateBlogCategoryInfo(c, nestedMap(body, "blogCat")))
		}
	})
	group.Any("/getUserBlogCat", func(c *gin.Context) {
		body, ok := requireBody(c)
		if ok {
			writeResult(c, h.service.GetUserBlogCategories(c.Request.Context(), stringParam(body, "userCode")))
		}
	})
	group.Any("/deleteBlogCat", func(c *gin.Context) {
		body, ok := requireBody(c)
		if ok {
			writeResult(c, h.service.DeleteBlogCategory(c, stringParam(body, "guid")))
		}
	})
	group.Any("/addComment", h.addBlogComment)
	group.Any("/getComment", func(c *gin.Context) {
		body, ok := requireBody(c)
		if ok {
			if size := intParam(body, "pageSize", 0); size > 0 {
				writeResult(c, h.service.CommentPage(c.Request.Context(), false, stringParam(body, "blogId"), intParam(body, "offset", 0), size, stringParam(body, "replyParent"), body["pageReplies"] == true))
				return
			}
			writeResult(c, h.service.GetBlogComments(c.Request.Context(), stringParam(body, "blogId")))
		}
	})
	group.Any("/deleteComment", func(c *gin.Context) {
		body, ok := requireBody(c)
		if ok {
			writeResult(c, h.service.DeleteBlogComment(c, stringParam(body, "blogGuid")))
		}
	})
	group.Any("/giveLikeBlog", func(c *gin.Context) { h.blogReaction(c, "like", false) })
	group.Any("/noGiveLikeBlog", func(c *gin.Context) { h.blogReaction(c, "like", true) })
	group.Any("/collectBlog", func(c *gin.Context) { h.blogReaction(c, "collect", false) })
	group.Any("/noCollectBlog", func(c *gin.Context) { h.blogReaction(c, "collect", true) })
	group.Any("/getGiveLikeByBlogId", func(c *gin.Context) { h.getBlogReactions(c, "like") })
	group.Any("/getLikeAndCollectByBlogId", func(c *gin.Context) { h.getBlogReactions(c, "") })
	group.Any("/getLikeAndCollectByUserCode", h.getUserReactions)
}

func (h *Controller) addBlog(c *gin.Context) {
	body, ok := requireBody(c)
	if !ok {
		return
	}
	blog := nestedMap(body, "blogContent")
	writeResult(c, h.service.AddBlog(c, blog))
}

func (h *Controller) updateBlog(c *gin.Context) {
	body, ok := requireBody(c)
	if !ok {
		return
	}
	// 请求里没有 tags 时（旧版前端）传 nil，保留原有标签
	var tags []string
	if raw, exists := body["tags"]; exists {
		tags = service.NormalizeTags(raw)
	}
	// 同理，没有 seriesId 时保留原来的系列；空字符串表示移出系列
	var seriesID *string
	if _, exists := body["seriesId"]; exists {
		value := stringParam(body, "seriesId")
		seriesID = &value
	}
	writeResult(c, h.service.UpdateBlog(c, stringParam(body, "guid"), stringParam(body, "title"), stringParam(body, "content"), stringParam(body, "blog_type"), tags, seriesID))
}

func (h *Controller) updateBlogCategory(c *gin.Context) {
	body, ok := requireBody(c)
	if !ok {
		return
	}
	writeResult(c, h.service.UpdateBlogCategory(c, stringParam(body, "blogId"), stringParam(body, "catId")))
}

func (h *Controller) getAllBlogs(c *gin.Context) {
	body, ok := requireBody(c)
	if !ok {
		return
	}
	writeResult(c, h.service.GetAllBlogs(c.Request.Context(), intParam(body, "page", 1), intParam(body, "pageSize", 10), stringParam(body, "keyword"), stringParam(body, "tag"), asBoolValue(body["cardsOnly"])))
}

func (h *Controller) addBlogComment(c *gin.Context) {
	body, ok := requireBody(c)
	if !ok {
		return
	}
	writeResult(c, h.service.AddBlogComment(c, nestedMap(body, "blogComment")))
}

func (h *Controller) blogReaction(c *gin.Context, reactionType string, remove bool) {
	body, ok := requireBody(c)
	if !ok {
		return
	}
	if remove {
		writeResult(c, h.service.RemoveBlogReaction(c, stringParam(body, "blogId"), reactionType))
	} else {
		writeResult(c, h.service.AddBlogReaction(c, stringParam(body, "blogId"), reactionType))
	}
}

func (h *Controller) getBlogReactions(c *gin.Context, reactionType string) {
	body, ok := requireBody(c)
	if !ok {
		return
	}
	if reactionType == "" && asBoolValue(body["summaryOnly"]) {
		writeResult(c, h.service.BlogReactionSummary(c, stringParam(body, "blogId")))
		return
	}
	writeResult(c, h.service.GetBlogReactions(c.Request.Context(), stringParam(body, "blogId"), reactionType))
}

func (h *Controller) getUserReactions(c *gin.Context) {
	body, ok := requireBody(c)
	if !ok {
		return
	}
	writeResult(c, h.service.GetUserReactions(c.Request.Context(), stringParam(body, "userCode"), asBoolValue(body["isCountOnly"]), stringParam(body, "type")))
}

func (h *Controller) registerCommunityRoutes(group *gin.RouterGroup) {
	group.Any("/addCommunity", func(c *gin.Context) {
		body, ok := requireBody(c)
		if ok {
			writeResult(c, h.service.AddCommunity(c, nestedMap(body, "community")))
		}
	})
	group.Any("/updateCommunity", func(c *gin.Context) {
		body, ok := requireBody(c)
		if ok {
			writeResult(c, h.service.UpdateCommunity(c, nestedMap(body, "community")))
		}
	})
	group.Any("/deleteCommunity", func(c *gin.Context) {
		body, ok := requireBody(c)
		if ok {
			writeResult(c, h.service.DeleteCommunity(c, stringParam(body, "communityGuid")))
		}
	})
	group.Any("/setTopCommunity", func(c *gin.Context) {
		body, ok := requireBody(c)
		if ok {
			writeResult(c, h.service.SetTopCommunity(c, stringParam(body, "communityGuid"), stringParam(body, "isTop")))
		}
	})
	group.Any("/getAllCommunity", h.getAllCommunities)
	group.Any("/addComment", func(c *gin.Context) {
		body, ok := requireBody(c)
		if ok {
			writeResult(c, h.service.AddCommunityComment(c, nestedMap(body, "comment")))
		}
	})
	group.Any("/getComment", func(c *gin.Context) {
		body, ok := requireBody(c)
		if ok {
			if size := intParam(body, "pageSize", 0); size > 0 {
				writeResult(c, h.service.CommentPage(c.Request.Context(), true, stringParam(body, "communityId"), intParam(body, "offset", 0), size, stringParam(body, "replyParent"), body["pageReplies"] == true))
				return
			}
			writeResult(c, h.service.GetCommunityComments(c.Request.Context(), stringParam(body, "communityId")))
		}
	})
	group.Any("/deleteComment", func(c *gin.Context) {
		body, ok := requireBody(c)
		if ok {
			writeResult(c, h.service.DeleteCommunityComment(c, stringParam(body, "commentGuid")))
		}
	})
	// 发布便签时实时预览链接卡片（需要登录）
	group.Any("/previewLink", func(c *gin.Context) {
		body, ok := requireBody(c)
		if ok {
			writeResult(c, h.service.PreviewLink(c, stringParam(body, "url")))
		}
	})
	// 便签墙的热门话题
	group.Any("/getTags", func(c *gin.Context) {
		body, ok := requireBody(c)
		if ok {
			writeResult(c, h.service.GetPopularTags(c.Request.Context(), service.TagTargetNote, intParam(body, "limit", 30)))
		}
	})
	// 单条随记及上一条、下一条
	group.Any("/getNote", func(c *gin.Context) {
		body, ok := requireBody(c)
		if ok {
			writeResult(c, h.service.GetNote(c.Request.Context(), stringParam(body, "noteId")))
		}
	})
}

// 便签墙的留言板
func (h *Controller) registerGuestbookRoutes(group *gin.RouterGroup) {
	group.Any("/getMessages", func(c *gin.Context) {
		body, ok := requireBody(c)
		if ok {
			writeResult(c, h.service.GetGuestbook(c.Request.Context(), intParam(body, "page", 1), intParam(body, "pageSize", 10)))
		}
	})
	group.Any("/addMessage", func(c *gin.Context) {
		body, ok := requireBody(c)
		if ok {
			writeResult(c, h.service.AddGuestbookMessage(c, nestedMap(body, "message")))
		}
	})
	group.Any("/deleteMessage", func(c *gin.Context) {
		body, ok := requireBody(c)
		if ok {
			writeResult(c, h.service.DeleteGuestbookMessage(c, stringParam(body, "guid")))
		}
	})
	group.Any("/setTopMessage", func(c *gin.Context) {
		body, ok := requireBody(c)
		if ok {
			writeResult(c, h.service.SetTopGuestbook(c, stringParam(body, "guid"), stringParam(body, "isTop")))
		}
	})
}

func (h *Controller) getAllCommunities(c *gin.Context) {
	body, ok := requireBody(c)
	if !ok {
		return
	}
	writeResult(c, h.service.GetAllCommunities(c, service.NoteQuery{
		Page:     intParam(body, "page", 1),
		PageSize: intParam(body, "pageSize", 10),
		Keyword:  stringParam(body, "keyword"),
		Type:     stringParam(body, "type"),
		Sort:     stringParam(body, "sort"),
		Mine:     asBoolValue(body["mine"]),
		Tag:      stringParam(body, "tag"),
	}))
}

func (h *Controller) registerFriendLinkRoutes(group *gin.RouterGroup) {
	group.Any("/addFriendLink", func(c *gin.Context) {
		body, ok := requireBody(c)
		if ok {
			writeResult(c, h.service.AddFriendLink(c, nestedMap(body, "friendLink")))
		}
	})
	group.Any("/updateFriendLink", func(c *gin.Context) {
		body, ok := requireBody(c)
		if ok {
			writeResult(c, h.service.UpdateFriendLink(c, nestedMap(body, "friendLink")))
		}
	})
	group.Any("/deleteFriendLink", func(c *gin.Context) {
		body, ok := requireBody(c)
		if ok {
			writeResult(c, h.service.DeleteFriendLink(c, stringParam(body, "friendLinkId")))
		}
	})
	group.Any("/getFriendLink", func(c *gin.Context) {
		body, ok := requireBody(c)
		if ok {
			writeResult(c, h.service.GetFriendLink(c.Request.Context(), stringParam(body, "friendLinkId")))
		}
	})
	group.Any("/getFriendLinks", func(c *gin.Context) { writeResult(c, h.service.GetFriendLinks(c)) })
	// 审核友链（管理员）：action = approve 通过 / reject 拒绝
	group.Any("/reviewFriendLink", func(c *gin.Context) {
		body, ok := requireBody(c)
		if ok {
			writeResult(c, h.service.ReviewFriendLink(c, stringParam(body, "friendLinkId"), stringParam(body, "action")))
		}
	})
}

func (h *Controller) registerResourceRoutes(group *gin.RouterGroup) {
	group.Any("/addFileInfo", func(c *gin.Context) {
		body, ok := requireBody(c)
		if ok {
			writeResult(c, h.service.AddFileInfo(c, nestedMap(body, "fileInfo")))
		}
	})
	group.Any("/delFileInfo", func(c *gin.Context) {
		body, ok := requireBody(c)
		if ok {
			writeResult(c, h.service.DeleteFileInfo(c, stringParam(body, "guid")))
		}
	})
	group.Any("/getAllFile", h.getAllFiles)
	group.Any("/getFileByUser", func(c *gin.Context) {
		body, ok := requireBody(c)
		if ok {
			writeResult(c, h.service.GetFilesByUser(c.Request.Context(), stringParam(body, "userCode")))
		}
	})
	group.Any("/getFileById", func(c *gin.Context) {
		body, ok := requireBody(c)
		if ok {
			writeResult(c, h.service.GetFileByID(c.Request.Context(), stringParam(body, "guid")))
		}
	})
	group.Any("/updateFileInfo", func(c *gin.Context) {
		body, ok := requireBody(c)
		if ok {
			writeResult(c, h.service.UpdateFileInfo(c, stringParam(body, "guid"), stringParam(body, "originalFileName"), stringParam(body, "remark")))
		}
	})
	group.Any("/setFileDownNum", func(c *gin.Context) {
		body, ok := requireBody(c)
		if ok {
			writeResult(c, h.service.IncrementFileDownloads(c, stringParam(body, "guid")))
		}
	})
}

func (h *Controller) getAllFiles(c *gin.Context) {
	body, ok := requireBody(c)
	if !ok {
		return
	}
	writeResult(c, h.service.GetAllFiles(c.Request.Context(), intParam(body, "page", 1), intParam(body, "pageSize", 10), stringParam(body, "keyword"), stringParam(body, "category")))
}

func (h *Controller) consistencyFileCheck(c *gin.Context) {
	body, _ := readBody(c)
	fileType := stringParam(body, "type")
	if fileType == "" {
		fileType = c.Query("type")
	}
	if failure := h.service.AuthorizeSuperAdmin(c); failure != nil {
		writeResult(c, *failure)
		return
	}
	// 默认只预览；明确传 mode=delete 才会删除
	mode := stringParam(body, "mode")
	result := h.service.CheckFileConsistency(c.Request.Context(), fileType, mode)
	if mode == "delete" && !result.IsError {
		h.service.RecordFileCleanup(c, fileType, result)
	}
	writeResult(c, result)
}

func asBoolValue(value any) bool { return strings.EqualFold(fmt.Sprint(value), "true") }
