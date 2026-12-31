package service

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"nys-go-api/internal/middleware"
	"nys-go-api/internal/model"
	"nys-go-api/internal/security"
)

const adminViewTTL = 15 * time.Minute
const adminViewContext = "admin_view_user"

type adminView struct {
	Owner      string
	Target     string
	Started    int64
	Credential string
}

// 同时要求当前站长的 JWT、Cookie 会话以及本人密码。不能在代看模式中再次切换。
func (s *Service) authenticatedOwner(c *gin.Context) (*Actor, bool) {
	if _, viewing := c.Get(adminViewContext); viewing {
		return nil, false
	}
	tokenID, ok := s.userIDFromToken(c).(string)
	if !ok || tokenID == "" {
		return nil, false
	}
	sessionUser, err := s.Sessions.Get(c)
	if err != nil || sessionUser.GUID != tokenID {
		return nil, false
	}
	owner, err := s.ownerAccount(contextOf(c))
	if err != nil || owner.GUID != tokenID || owner.IsBan == "1" || sessionUser.PasswordSalt != owner.PasswordSalt ||
		c.GetString(middleware.CredentialKey) != security.CredentialVersion(owner.PasswordSalt) {
		return nil, false
	}
	return &Actor{User: &owner, IsSuper: true, IsAdmin: true, SuperCode: owner.Code}, true
}

func (s *Service) verifyOwner(c *gin.Context, password string) (*Actor, *model.Result) {
	actor, ok := s.authenticatedOwner(c)
	if !ok {
		f := model.Failure(msgForbidden)
		return nil, &f
	}
	ctx := contextOf(c)
	key := "reauth:" + actor.User.GUID
	if !s.allowAccountAttempt(ctx, key, 5, 10*time.Minute) {
		f := model.Failure("验证次数过多，请 10 分钟后重试")
		return nil, &f
	}
	if password == "" || !security.VerifyPassword(password, actor.User.Password, actor.User.PasswordSalt) {
		f := model.Failure("站长密码验证失败")
		return nil, &f
	}
	_ = s.Cache.Delete(ctx, "account:"+key)
	return actor, nil
}

func (s *Service) viewKey(c *gin.Context, id string) string {
	cookie, _ := c.Cookie(s.Config.Security.SessionCookieName)
	return fmt.Sprintf("admin:view:%x", sha256.Sum256([]byte(cookie+"\x00"+id)))
}

func (s *Service) StartAdminView(c *gin.Context, userID, password string) model.Result {
	actor, failure := s.verifyOwner(c, password)
	if failure != nil {
		return *failure
	}
	row, failure := s.adminTargetUser(c, userID)
	if failure != nil {
		return *failure
	}
	target := model.UserFromRow(row)
	if target.GUID == "" || target.GUID == actor.User.GUID || target.IsBan == "1" {
		return model.Failure("不能切换到本人或已封禁账号")
	}
	id, err := randomReadablePassword(32)
	if err != nil {
		return model.Failure("创建临时身份失败")
	}
	now := time.Now()
	data, _ := json.Marshal(adminView{Owner: actor.User.GUID, Target: target.GUID, Started: now.Unix(), Credential: security.CredentialVersion(target.PasswordSalt)})
	if err = s.Cache.Set(contextOf(c), s.viewKey(c, id), string(data), adminViewTTL); err != nil {
		return model.Failure("创建临时身份失败")
	}
	s.recordAdminAction(c, actor, "startView", userLabel(row), "开启 15 分钟只读身份")
	return model.Success(map[string]any{"id": id, "name": target.Name, "code": target.Code, "ttl": int(adminViewTTL.Seconds())})
}

// 新接口默认禁止。只允许已审核的查询，避免以用户身份写入、改密、发消息或进入管理后台。
func viewReadAllowed(path string) bool {
	group, action, _ := strings.Cut(strings.TrimPrefix(path, "/"), "/")
	section, method, _ := strings.Cut(action, "/")
	var methods string
	switch group + "/" + section {
	case "pub-api/login":
		methods = "checkUserLogin getUserInfoByCode getUserInfoByNum getUserInfoByName getPublicUsers"
	case "pub-api/notice":
		methods = "getNotice"
	case "blog-api/home":
		methods = "getHomeData getWebsiteStatistics getAboutPage getHigAuthor getLatestArticles"
	case "blog-api/sso":
		methods = "getAnnouncementByType"
	case "blog-api/blog":
		methods = "getUserBlog getUserBlogByUserCode getBlog getAllBlog getBlogTags getTagArticles getArticleLinks getUserBlogCat getComment getGiveLikeByBlogId getLikeAndCollectByBlogId getLikeAndCollectByUserCode"
	case "blog-api/series":
		methods = "getSeriesList getSeries getMySeries"
	case "blog-api/community":
		methods = "getAllCommunity getComment getTags getNote"
	case "blog-api/guestbook":
		methods = "getMessages"
	case "blog-api/friendLink":
		methods = "getFriendLink getFriendLinks"
	case "blog-api/resource":
		methods = "getAllFile getFileByUser getFileById"
	case "blog-api/userInformation":
		methods = "getFollowUser getBlogAndResourceByUserCode getBlogAndCommunityByUserCode getAuthorOverview getResourceByUserCode getBlogByUserCode getPersonInfo"
	default:
		return false
	}
	for _, name := range strings.Fields(methods) {
		if name == method {
			return true
		}
	}
	return false
}

// AdminView 只改变本次请求的业务身份，不签发用户 JWT，也不覆盖管理员原有的 Cookie。
func (s *Service) AdminView(c *gin.Context) {
	id := c.GetHeader("X-Admin-View")
	if id == "" {
		c.Next()
		return
	}
	c.Header("Cache-Control", "no-store")
	expired := func() {
		c.AbortWithStatusJSON(http.StatusOK, model.Failure("临时身份已失效，请返回管理员身份"))
	}
	if len(id) != 32 {
		expired()
		return
	}
	actor, ok := s.authenticatedOwner(c)
	if !ok {
		expired()
		return
	}
	ctx := contextOf(c)
	key := s.viewKey(c, id)
	raw, err := s.Cache.Get(ctx, key)
	var view adminView
	if err != nil || json.Unmarshal([]byte(raw), &view) != nil || view.Owner != actor.User.GUID || view.Target == view.Owner || time.Since(time.Unix(view.Started, 0)) >= adminViewTTL {
		expired()
		return
	}
	if c.FullPath() == "/blog-api/admin/endView" && c.Request.Method == "POST" {
		if s.Cache.Delete(ctx, key) != nil {
			expired()
			return
		}
		s.recordAdminAction(c, actor, "endView", view.Target, "结束只读身份")
		c.AbortWithStatusJSON(http.StatusOK, model.Success("已退出"))
		return
	}
	if !viewReadAllowed(c.FullPath()) {
		c.AbortWithStatusJSON(http.StatusOK, model.Failure("当前为只读身份，不能执行该操作"))
		return
	}
	rows, err := s.Repo.Query(ctx, "SELECT * FROM userInfo WHERE GUID = ? LIMIT 1", view.Target)
	if err != nil || len(rows) != 1 || s.Sessions.IsRevoked(ctx, view.Target, view.Started) {
		expired()
		return
	}
	target := model.UserFromRow(rows[0])
	if target.IsBan == "1" || target.Code == s.superAdminCode() || view.Credential != security.CredentialVersion(target.PasswordSalt) {
		expired()
		return
	}
	c.Set(adminViewContext, target)
	c.Set(middleware.UserIDContextKey, target.GUID)
	c.Request.Header.Set("X-User-Id", target.GUID)
	if c.FullPath() == "/pub-api/login/checkUserLogin" {
		c.AbortWithStatusJSON(http.StatusOK, model.Success(map[string]any{"user": target.Public(), "viewOnly": true}))
		return
	}
	c.Next()
}
