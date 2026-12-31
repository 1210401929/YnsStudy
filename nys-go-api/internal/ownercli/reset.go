package ownercli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"golang.org/x/term"

	"nys-go-api/internal/service"
)

// ResetPassword 在服务器终端交互式重置站长密码。
func ResetPassword(s *service.Service) error {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return errors.New("请在服务器交互式终端执行，不接受命令行密码和管道输入")
	}
	fmt.Fprint(os.Stderr, "输入站长新密码（至少 12 个字符，不回显）：")
	password, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return err
	}
	defer clear(password)
	fmt.Fprint(os.Stderr, "再次输入新密码：")
	confirm, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return err
	}
	defer clear(confirm)
	if !bytes.Equal(password, confirm) {
		return errors.New("两次输入不一致，未修改密码")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := s.ResetOwnerLocally(ctx, string(password)); err != nil {
		return err
	}
	return nil
}
