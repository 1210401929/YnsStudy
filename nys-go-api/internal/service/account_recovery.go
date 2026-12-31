package service

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"nys-go-api/internal/model"
	"nys-go-api/internal/security"
)

func validateNewPassword(password string) error {
	if utf8.RuneCountInString(strings.TrimSpace(password)) < 12 || len(password) > 256 {
		return errors.New("新密码至少 12 个字符，最长 256 字节")
	}
	return nil
}

// 密码及盐作为更新条件，防止并发重置覆盖已经更新的密码。
func (s *Service) replacePassword(ctx context.Context, user model.User, password string) error {
	if err := validateNewPassword(password); err != nil {
		return err
	}
	salt, err := security.NewSalt()
	if err != nil {
		return errors.New("生成密码盐失败")
	}
	hash, err := security.HashPassword(password, salt)
	if err != nil {
		return errors.New("设置密码失败")
	}
	tx, err := s.Repo.DB().BeginTx(ctx, nil)
	if err != nil {
		return errors.New("数据库不可用")
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `UPDATE userInfo SET PASSWORD=?, PASSWORDSALT=?
WHERE GUID=? AND BINARY COALESCE(PASSWORD,'') = ? AND BINARY COALESCE(PASSWORDSALT,'') = ?`, hash, salt, user.GUID, user.Password, user.PasswordSalt)
	if err != nil {
		return errors.New("更新密码失败")
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return errors.New("账号凭据已变化，请重新操作")
	}
	if err = s.Sessions.RevokeUser(ctx, user.GUID); err != nil {
		return errors.New("无法撤销旧会话，密码未更新")
	}
	if err = tx.Commit(); err != nil {
		return errors.New("提交密码修改失败，请核实结果")
	}
	_ = s.Cache.Delete(ctx, "login:fail:user:"+strings.ToLower(strings.TrimSpace(user.Code)))
	return nil
}

func (s *Service) ownerAccount(ctx context.Context) (model.User, error) {
	rows, err := s.Repo.Query(ctx, "SELECT * FROM userInfo WHERE CODE = ? LIMIT 1", s.superAdminCode())
	if err != nil || len(rows) != 1 {
		return model.User{}, errors.New("无法读取超级管理员账号")
	}
	user := model.UserFromRow(rows[0])
	if user.Code != s.superAdminCode() || user.GUID == "" {
		return model.User{}, errors.New("超级管理员配置与账号不一致")
	}
	return user, nil
}

// ResetOwnerLocally 仅由本机交互式命令调用，目标固定为配置中的唯一站长。
func (s *Service) ResetOwnerLocally(ctx context.Context, password string) error {
	user, err := s.ownerAccount(ctx)
	if err != nil {
		return err
	}
	if err = s.replacePassword(ctx, user, password); err != nil {
		return err
	}
	log.Printf("站长密码已通过服务器本地命令重置，用户 ID=%s", user.GUID)
	return nil
}

const recoveryTTL = 10 * time.Minute

func (s *Service) allowAccountAttempt(ctx context.Context, key string, max int64, ttl time.Duration) bool {
	count, err := s.Cache.Increment(ctx, "account:"+key, ttl)
	return err == nil && count <= max
}

// 恢复凭据绑定当前密码版本和服务端指定邮箱，重置后所有旧邮件自动失效。
func recoveryKey(user model.User, address, code string) string {
	return fmt.Sprintf("owner:recovery:%x", sha256.Sum256([]byte(strings.Join([]string{user.GUID, user.PasswordSalt, address, code}, "\x00"))))
}

func (s *Service) RequestOwnerRecovery(c *gin.Context) model.Result {
	ctx := contextOf(c)
	address := normalizeMailAddress(s.Config.Mail.AdminEmail)
	if !s.Config.Mail.Enabled || address == "" {
		return model.Failure("未启用站长邮箱找回，请使用服务器本地命令")
	}
	if !s.allowAccountAttempt(ctx, "send:"+ClientIP(c), 3, time.Hour) || !s.allowAccountAttempt(ctx, "send:global", 1, time.Minute) || !s.allowAccountAttempt(ctx, "send:hour", 6, time.Hour) {
		return model.Failure("请求过于频繁，请稍后再试")
	}
	user, err := s.ownerAccount(ctx)
	if err != nil {
		return model.Failure("无法发送，请使用服务器本地命令")
	}
	code, err := randomReadablePassword(16)
	if err != nil {
		return model.Failure("生成验证码失败")
	}
	key := recoveryKey(user, address, code)
	if s.Cache.Set(ctx, key, "valid", recoveryTTL) != nil {
		return model.Failure("找回服务暂不可用")
	}
	job := mailJob{To: address, Subject: "站长密码重置验证码", HTML: "<p>有人申请重置站长密码。验证码为 <strong>" + code + "</strong>，10 分钟内有效，仅可使用一次。请勿转发。如非本人操作，请忽略此邮件。</p>"}
	send := s.sendMailFunc
	if send == nil {
		send = s.sendSMTP
	}
	if err = send(job); err != nil {
		_ = s.Cache.Delete(ctx, key)
		return model.Failure("邮件发送失败，请检查服务器邮件配置")
	}
	return model.Success("验证码已发送到预先绑定的站长邮箱，10 分钟内有效")
}

func (s *Service) RecoverOwner(c *gin.Context, code, password string) model.Result {
	ctx := contextOf(c)
	address := normalizeMailAddress(s.Config.Mail.AdminEmail)
	code = strings.TrimSpace(code)
	if !s.Config.Mail.Enabled || address == "" || len(code) != 16 {
		return model.Failure("验证码无效或已过期")
	}
	if err := validateNewPassword(password); err != nil {
		return model.Failure(err.Error())
	}
	if !s.allowAccountAttempt(ctx, "verify:"+ClientIP(c), 8, recoveryTTL) {
		return model.Failure("尝试过多，请稍后再试")
	}
	user, err := s.ownerAccount(ctx)
	if err != nil {
		return model.Failure("找回服务暂不可用")
	}
	key := recoveryKey(user, address, code)
	if value, err := s.Cache.Get(ctx, key); err != nil || value != "valid" {
		return model.Failure("验证码无效或已过期")
	}
	if err = s.replacePassword(ctx, user, password); err != nil {
		return model.Failure(err.Error())
	}
	_ = s.Cache.Delete(ctx, key)
	s.recordAdminAction(c, &Actor{User: &user, IsSuper: true}, "ownerRecovery", user.Code, "通过预设站长邮箱重置密码")
	log.Printf("站长密码已通过绑定邮箱重置，用户 ID=%s", user.GUID)
	return model.Success("重置成功，请重新登录")
}
