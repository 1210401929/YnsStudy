package controller

import (
	"strings"
	"testing"
	"time"

	"nys-go-api/internal/cache"
	"nys-go-api/internal/config"
	"nys-go-api/internal/security"
	"nys-go-api/internal/service"
	"nys-go-api/internal/session"
)

func TestAllCompatibilityRoutesAreRegistered(t *testing.T) {
	cfg, err := config.Load("../../config/config.yaml")
	if err != nil {
		t.Fatal(err)
	}
	cfg.Server.Mode = "test"
	store := cache.NewMemoryStore()
	jwt := security.NewJWT(cfg.Security.JWTSecret, time.Hour, time.Hour)
	sessions := session.NewManager(store, cfg.Security)
	services := service.New(cfg, nil, store, sessions, jwt)
	cipher, err := security.NewAESCipher(cfg.Security.AESKey, cfg.Security.AESIV)
	if err != nil {
		t.Fatal(err)
	}
	router := NewRouter(cfg, services, cipher)

	registered := make(map[string]bool)
	for _, route := range router.Routes() {
		registered[route.Path] = true
	}
	expected := []string{
		"/blog-api/admin/startView", "/blog-api/admin/endView", "/blog-api/admin/resetPassword",
		"/pub-api/login/requestOwnerRecovery", "/pub-api/login/recoverOwner",
		"/health",
		"/", "/oneBlog/:id", "/sitemap.xml", "/robots.txt", "/rss.xml",
		"/pub-api/api/getCurrentCity", "/pub-api/api/getClientIpAddress",
		"/pub-api/login/sendPhoneCode", "/pub-api/login/loginByPhoneCode", "/pub-api/login/qq/authorize", "/pub-api/login/qq/callback", "/pub-api/login/logout", "/pub-api/login/loginUser", "/pub-api/login/checkUserLogin", "/pub-api/login/changePassWord", "/pub-api/login/register", "/pub-api/login/changeUserInfo", "/pub-api/login/deleteUserAvatarFile", "/pub-api/login/getUserInfoByCode", "/pub-api/login/getUserInfoByNum", "/pub-api/login/getUserInfoByName", "/pub-api/login/getAllUserInfo", "/pub-api/login/operationUser",
		"/pub-api/notice/addNotice", "/pub-api/notice/getNotice", "/pub-api/notice/readNotice", "/pub-api/notice/allReadNotice",
		"/pub-api/upload/uploadFile",
		"/blog-api/sso/addAnnouncement", "/blog-api/sso/editAnnouncement", "/blog-api/sso/getAllAnnouncement", "/blog-api/sso/getAnnouncementByType", "/blog-api/sso/deleteAnnouncement",
		"/blog-api/community/addCommunity", "/blog-api/community/deleteCommunity", "/blog-api/community/setTopCommunity", "/blog-api/community/getAllCommunity", "/blog-api/community/addComment", "/blog-api/community/getComment",
		"/blog-api/friendLink/addFriendLink", "/blog-api/friendLink/updateFriendLink", "/blog-api/friendLink/deleteFriendLink", "/blog-api/friendLink/getFriendLink", "/blog-api/friendLink/getFriendLinks",
		"/blog-api/resource/addFileInfo", "/blog-api/resource/delFileInfo", "/blog-api/resource/getAllFile", "/blog-api/resource/getFileByUser", "/blog-api/resource/getFileById", "/blog-api/resource/updateFileInfo", "/blog-api/resource/setFileDownNum",
		"/blog-api/userInformation/followUser", "/blog-api/userInformation/noFollowUser", "/blog-api/userInformation/getFollowUser", "/blog-api/userInformation/getBlogAndResourceByUserCode", "/blog-api/userInformation/getBlogAndCommunityByUserCode", "/blog-api/userInformation/getResourceByUserCode", "/blog-api/userInformation/getBlogByUserCode", "/blog-api/userInformation/setPersonInfo", "/blog-api/userInformation/getPersonInfo",
		"/blog-api/home/getHomeData", "/blog-api/home/getWebsiteStatistics", "/blog-api/home/getHigAuthor", "/blog-api/home/sitemap_blog.xml", "/blog-api/home/sitemap_user.xml", "/blog-api/home/rss.xml",
		"/blog-api/lulu/status", "/blog-api/lulu/feed", "/blog-api/lulu/play", "/blog-api/lulu/care", "/blog-api/lulu/visit", "/blog-api/lulu/sleep", "/blog-api/lulu/messages", "/blog-api/lulu/message/add", "/blog-api/lulu/message/delete", "/blog-api/lulu/logs", "/blog-api/lulu/companionship/monthly", "/blog-api/lulu/fun-state", "/blog-api/lulu/mission/advance", "/blog-api/lulu/clothes/change", "/blog-api/lulu/world",
		"/blog-api/lulu/scene", "/blog-api/lulu/scene/change",
		"/blog-api/lulu/outfits", "/blog-api/lulu/outfits/change",
		"/blog-api/lulu/wedding", "/blog-api/lulu/wedding/blessing",
		"/blog-api/blog/addBlog", "/blog-api/blog/deleteBlog", "/blog-api/blog/updateBlog", "/blog-api/blog/getUserBlog", "/blog-api/blog/getUserBlogByUserCode", "/blog-api/blog/updateBlogCatId", "/blog-api/blog/getBlog", "/blog-api/blog/getAllBlog", "/blog-api/blog/addBlogCat", "/blog-api/blog/updateBlogCat", "/blog-api/blog/getUserBlogCat", "/blog-api/blog/deleteBlogCat", "/blog-api/blog/addComment", "/blog-api/blog/getComment", "/blog-api/blog/deleteComment", "/blog-api/blog/giveLikeBlog", "/blog-api/blog/noGiveLikeBlog", "/blog-api/blog/getGiveLikeByBlogId", "/blog-api/blog/getLikeAndCollectByBlogId", "/blog-api/blog/getLikeAndCollectByUserCode", "/blog-api/blog/collectBlog", "/blog-api/blog/noCollectBlog",
		"/blog-api/file/consistencyFileCheck",
		"/blog-api/admin/getDashboard", "/blog-api/admin/getComments", "/blog-api/admin/deleteComment", "/blog-api/admin/getUserDetail", "/blog-api/admin/forceLogout", "/blog-api/admin/resetPassword",
		"/blog-api/admin/getArticles", "/blog-api/admin/setArticleType", "/blog-api/admin/deleteArticle", "/blog-api/admin/getPosts", "/blog-api/admin/setPostTop", "/blog-api/admin/deletePost",
		"/blog-api/admin/getBannedWords", "/blog-api/admin/addBannedWord", "/blog-api/admin/deleteBannedWord", "/blog-api/admin/getSeoStatus", "/blog-api/admin/submitIndexNow", "/blog-api/admin/getLogs",
		"/blog-api/admin/getCommentBans", "/blog-api/admin/addCommentBan", "/blog-api/admin/deleteCommentBan", "/ai-api/ai/qWen", "/ai-api/ai/qWenStream",
	}
	for _, path := range expected {
		if !registered[path] {
			t.Errorf("缺少兼容路由 %s", path)
		}
	}
	// 这些旧接口允许执行任意 SQL 或删除任意文件，已移除，不能再被注册回来
	for path := range registered {
		if strings.HasPrefix(path, "/pub-api/sql/") || strings.HasPrefix(path, "/pub-api/upload/deleteFileByUrl") {
			t.Errorf("不安全的旧接口仍然存在: %s", path)
		}
	}
}
