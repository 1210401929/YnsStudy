package service

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"nys-go-api/internal/cache"
	"nys-go-api/internal/config"
	"nys-go-api/internal/model"
	"nys-go-api/internal/repository"
	"nys-go-api/internal/security"
	"nys-go-api/internal/session"
)

// 单连接测试库，仅模拟账号读取、密码条件更新与审计写入，不访问实际数据库。
type accountDB struct {
	driver.Connector
	driver.Conn
	users   []model.User
	actions []string
}

func (db *accountDB) Connect(context.Context) (driver.Conn, error) { return db, nil }
func (db *accountDB) Close() error                                 { return nil }
func (db *accountDB) Begin() (driver.Tx, error)                    { return db, nil }
func (db *accountDB) Rollback() error                              { return nil }
func (db *accountDB) Commit() error                                { return nil }

type userRows struct{ user *model.User }

func (*userRows) Columns() []string {
	return []string{"GUID", "CODE", "NAME", "PASSWORD", "PASSWORDSALT", "ISBAN"}
}
func (*userRows) Close() error { return nil }
func (r *userRows) Next(dest []driver.Value) error {
	u := r.user
	if u == nil {
		return io.EOF
	}
	copy(dest, []driver.Value{u.GUID, u.Code, u.Name, u.Password, u.PasswordSalt, u.IsBan})
	r.user = nil
	return nil
}

func (db *accountDB) QueryContext(_ context.Context, q string, args []driver.NamedValue) (driver.Rows, error) {
	for i, u := range db.users {
		if (strings.Contains(q, "WHERE CODE = ?") && u.Code == args[0].Value) || (strings.Contains(q, "WHERE GUID = ?") && u.GUID == args[0].Value) {
			return &userRows{&db.users[i]}, nil
		}
	}
	return &userRows{}, nil
}
func (db *accountDB) ExecContext(_ context.Context, q string, args []driver.NamedValue) (driver.Result, error) {
	if strings.HasPrefix(q, "INSERT INTO adminLog") {
		db.actions = append(db.actions, args[2].Value.(string))
		return driver.RowsAffected(1), nil
	}
	if !strings.HasPrefix(q, "UPDATE userInfo SET PASSWORD=") {
		return nil, errors.New("unexpected query")
	}
	for i, u := range db.users {
		if u.GUID == args[2].Value && u.Password == args[3].Value && u.PasswordSalt == args[4].Value {
			db.users[i].Password = args[0].Value.(string)
			db.users[i].PasswordSalt = args[1].Value.(string)
			return driver.RowsAffected(1), nil
		}
	}
	return driver.RowsAffected(0), nil
}

func accountFixture(t *testing.T) (*Service, *accountDB) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db := &accountDB{users: []model.User{{GUID: "id1", Code: "owner"}, {GUID: "id2", Code: "reader"}}}
	for i := range db.users {
		u := &db.users[i]
		u.PasswordSalt, _ = security.NewSalt()
		u.Password, _ = security.HashPassword(u.Code+"-password", u.PasswordSalt)
	}
	sqlDB := sql.OpenDB(db)
	t.Cleanup(func() { sqlDB.Close() })
	cfg := &config.Config{Security: config.SecurityConfig{SessionCookieName: "sid", SuperAdminCode: "owner", SessionExpirationSecond: 3600}, Mail: config.MailConfig{Enabled: true, AdminEmail: "owner@example.org"}}
	store := cache.NewMemoryStore()
	return New(cfg, repository.NewSQLRepository(sqlDB), store, session.NewManager(store, cfg.Security), security.NewJWT("test", time.Hour, time.Hour)), db
}

func signedRequest(t *testing.T, s *Service, u model.User) *gin.Context {
	t.Helper()
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("POST", "/", nil)
	if err := s.Sessions.Create(c, u); err != nil {
		t.Fatal(err)
	}
	c.Request.AddCookie(w.Result().Cookies()[0])
	token, err := s.JWT.IssueVersion(u.GUID, time.Now(), security.CredentialVersion(u.PasswordSalt))
	if err != nil {
		t.Fatal(err)
	}
	c.Request.Header.Set("Authorization", token)
	return c
}

func TestOwnerRecoveryAndRevocation(t *testing.T) {
	s, db := accountFixture(t)
	c := signedRequest(t, s, db.users[0])
	var code string
	s.sendMailFunc = func(j mailJob) error {
		if j.To != "owner@example.org" {
			t.Fatal("wrong destination")
		}
		_, tail, _ := strings.Cut(j.HTML, "<strong>")
		code, _, _ = strings.Cut(tail, "</strong>")
		return nil
	}
	if result := s.RequestOwnerRecovery(c); result.IsError || len(code) != 16 {
		t.Fatal(result.ErrMsg)
	}
	if !s.RequestOwnerRecovery(c).IsError {
		t.Fatal("missing cooldown")
	}
	if !s.RecoverOwner(c, strings.Repeat("0", 16), "new-password").IsError {
		t.Fatal("bad code accepted")
	}
	if result := s.RecoverOwner(c, code, "new-password"); result.IsError {
		t.Fatal(result.ErrMsg)
	}
	if !s.RecoverOwner(c, code, "other-password").IsError {
		t.Fatal("code replay")
	}
	if _, err := s.CurrentUser(c); err == nil {
		t.Fatal("old login still valid")
	}
	owner := db.users[0]
	if !security.VerifyPassword("new-password", owner.Password, owner.PasswordSalt) {
		t.Fatal("password not updated")
	}
	if err := s.ResetOwnerLocally(context.Background(), "local-password"); err != nil {
		t.Fatal(err)
	}
	if !security.VerifyPassword("local-password", db.users[0].Password, db.users[0].PasswordSalt) {
		t.Fatal("local reset failed")
	}
	if !security.VerifyPassword("reader-password", db.users[1].Password, db.users[1].PasswordSalt) {
		t.Fatal("wrong user changed")
	}
}

func TestProfileAndPasswordAreSeparate(t *testing.T) {
	s, db := accountFixture(t)
	c := signedRequest(t, s, db.users[1])
	if !s.ChangeUserInfo(c, map[string]any{"NEWPASSWORD": "profile-password"}).IsError {
		t.Fatal("profile update must not reset passwords")
	}
	if !s.ChangePassword(c, "owner-password", "next-password", "next-password").IsError {
		t.Fatal("owner password accepted for a different account")
	}
	if !s.ChangePassword(c, "", "next-password", "next-password").IsError {
		t.Fatal("empty old password accepted")
	}
	if result := s.ChangePassword(c, "reader-password", "next-password", "next-password"); result.IsError {
		t.Fatal(result.ErrMsg)
	}
	if !security.VerifyPassword("next-password", db.users[1].Password, db.users[1].PasswordSalt) {
		t.Fatal("password not changed")
	}
}

func TestAdminViewAndReset(t *testing.T) {
	s, db := accountFixture(t)
	reader := signedRequest(t, s, db.users[1])
	owner := signedRequest(t, s, db.users[0])
	if !s.StartAdminView(reader, "id1", "reader-password").IsError || !s.ResetUserPassword(reader, "id1", "reader-password").IsError {
		t.Fatal("reader received admin privileges")
	}
	if !s.StartAdminView(owner, "id2", "wrong").IsError || !s.ResetUserPassword(owner, "id2", "wrong").IsError {
		t.Fatal("missing reauthentication")
	}
	if !s.ResetUserPassword(owner, "id1", "owner-password").IsError {
		t.Fatal("self reset allowed")
	}
	db.users[1].IsBan = "1"
	if !s.StartAdminView(owner, "id2", "owner-password").IsError {
		t.Fatal("banned user allowed")
	}
	db.users[1].IsBan = ""
	view := s.StartAdminView(owner, "id2", "owner-password")
	if view.IsError {
		t.Fatal(view.ErrMsg)
	}
	router := gin.New()
	router.Use(s.AdminView)
	router.POST("/pub-api/login/checkUserLogin", func(c *gin.Context) { t.Fatal("returned real session") })
	router.POST("/pub-api/login/changeUserInfo", func(c *gin.Context) { t.Fatal("write allowed") })
	router.POST("/blog-api/admin/endView", func(c *gin.Context) { t.Fatal("end view not intercepted") })
	router.POST("/blog-api/blog/getUserBlog", func(c *gin.Context) {
		u, err := s.CurrentUser(c)
		if err != nil || u.Code != "reader" {
			t.Fatal("incorrect effective identity")
		}
		c.JSON(200, model.Success(u.Code))
	})
	request := func(path string, who *gin.Context) model.Result {
		req := httptest.NewRequest(http.MethodPost, path, nil)
		req.Header = who.Request.Header.Clone()
		req.Header.Set("X-Admin-View", view.Result.(map[string]any)["id"].(string))
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		var res model.Result
		if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
			t.Fatal(err)
		}
		return res
	}
	if !request("/blog-api/blog/getUserBlog", reader).IsError || request("/blog-api/blog/getUserBlog", owner).IsError {
		t.Fatal("wrong session scope")
	}
	login := request("/pub-api/login/checkUserLogin", owner).Result.(map[string]any)
	if login["viewOnly"] != true || login["userToken"] != nil {
		t.Fatal("unexpected token")
	}
	if !request("/pub-api/login/changeUserInfo", owner).IsError {
		t.Fatal("write accepted")
	}
	if request("/blog-api/admin/endView", owner).IsError || !request("/blog-api/blog/getUserBlog", owner).IsError {
		t.Fatal("view not revoked")
	}
	reset := s.ResetUserPassword(owner, "id2", "owner-password")
	if reset.IsError {
		t.Fatal(reset.ErrMsg)
	}
	password := reset.Result.(map[string]any)["password"].(string)
	if !security.VerifyPassword(password, db.users[1].Password, db.users[1].PasswordSalt) {
		t.Fatal("temporary password failed")
	}
	if _, err := s.CurrentUser(reader); err == nil {
		t.Fatal("old reader login still valid")
	}
	if strings.Join(db.actions, ",") != "startView,endView,resetPassword" {
		t.Fatal(db.actions)
	}
}
