package service

import (
	"testing"

	"nys-go-api/internal/cache"
	"nys-go-api/internal/config"
	"nys-go-api/internal/model"
)

func TestOwnerRecoveryHint(t *testing.T) {
	s := &Service{Config: &config.Config{}, Cache: cache.NewMemoryStore()}
	s.Config.Security.SuperAdminCode = "owner"
	for _, user := range []model.User{{}, {GUID: "1", Code: "member"}, {Code: "owner"}} {
		if r := s.invalidLogin(user); !r.IsError || r.Result != nil {
			t.Fatal("普通账号或无效账号不应显示找回入口")
		}
	}
	r := s.invalidLogin(model.User{GUID: "2", Code: "owner"})
	hints, _ := r.Result.(map[string]bool)
	if !r.IsError || !hints["showOwnerRecovery"] {
		t.Fatal("站长密码错误应提示找回")
	}
	if r := s.Login(testContext("127.0.0.1"), "owner", ""); !r.IsError || r.Result != nil {
		t.Fatal("空密码不应提示找回")
	}
}
