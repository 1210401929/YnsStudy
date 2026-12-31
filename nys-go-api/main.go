package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"nys-go-api/internal/cache"
	"nys-go-api/internal/config"
	"nys-go-api/internal/controller"
	"nys-go-api/internal/database"
	"nys-go-api/internal/ownercli"
	"nys-go-api/internal/repository"
	"nys-go-api/internal/security"
	"nys-go-api/internal/service"
	"nys-go-api/internal/session"
)

func main() {
	resetOwner := len(os.Args) == 3 && os.Args[1] == "admin" && os.Args[2] == "reset-password"
	if len(os.Args) > 1 && os.Args[1] == "admin" && !resetOwner {
		log.Fatal("用法：nys-go-api admin reset-password")
	}
	configPath := os.Getenv("NYS_CONFIG")
	cfg, err := config.Load(configPath)
	if err != nil {
		log.Fatal(err)
	}
	// 打印实际连接的地址，确认 NYS_DATABASE_HOST / NYS_REDIS_HOST 是否生效（不输出密码）
	log.Printf("数据库地址 %s:%d，Redis 地址 %s:%d（启用：%v）", cfg.Database.Host, cfg.Database.Port, cfg.Redis.Host, cfg.Redis.Port, cfg.Redis.Enabled)
	appLocation, err := database.ResolveLocation(cfg.Database.Location)
	if err != nil {
		log.Fatal(err)
	}
	// Docker 容器的系统时区通常是 UTC。显式设置 Go 进程时区，保证接口、RSS、SEO
	// 以及所有使用 time.Now/ParseInLocation 的业务都按同一北京时间工作。
	time.Local = appLocation

	db, err := database.ConnectMySQL(cfg.Database)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	startupContext, cancel := context.WithTimeout(context.Background(), time.Duration(cfg.Database.ConnectTimeoutSeconds)*time.Second)
	defer cancel()
	store, err := cache.NewStore(startupContext, cfg.Redis)
	if err != nil {
		log.Fatal(err)
	}
	defer store.Close()

	// 登录 Token：空闲有效期内有访问就自动续期，但不超过从登录算起的绝对上限
	jwt := security.NewJWT(cfg.Security.JWTSecret, cfg.Security.LoginIdleTTL(), cfg.Security.LoginMaxTTL())
	aesCipher, err := security.NewAESCipher(cfg.Security.AESKey, cfg.Security.AESIV)
	if err != nil {
		log.Fatal(err)
	}
	repo := repository.NewSQLRepository(db)
	sessionManager := session.NewManager(store, cfg.Security)
	services := service.New(cfg, repo, store, sessionManager, jwt)
	if resetOwner {
		if err := ownercli.ResetPassword(services); err != nil {
			log.Fatal(err)
		}
		return
	}
	// 旧文章、旧帖子补齐搜索用的纯文本，在后台慢慢执行，不影响启动
	go services.BackfillSearchText(context.Background())
	summaryContext, stopSummaries := context.WithCancel(context.Background())
	defer stopSummaries()
	go services.BackfillBlogSummaries(summaryContext)
	// 便签墙：编号是一长串字符的旧随记改成数字编号（需要先执行迁移 010）
	go services.RenumberLegacyNotes(context.Background())
	// 以前手机号自动注册的账号默认密码是 123456，启动时换成随机密码
	go services.ResetDefaultPhonePasswords(context.Background())
	aiArticleContext, stopAIArticles := context.WithCancel(context.Background())
	defer stopAIArticles()
	aiArticlesDone := make(chan struct{})
	go func() {
		defer close(aiArticlesDone)
		services.RunAIArticleScheduler(aiArticleContext)
	}()
	router := controller.NewRouter(cfg, services, aesCipher)
	services.StartArticleViews()

	server := &http.Server{
		Addr:         cfg.Address(),
		Handler:      router,
		ReadTimeout:  time.Duration(cfg.Server.ReadTimeoutSeconds) * time.Second,
		WriteTimeout: time.Duration(cfg.Server.WriteTimeoutSeconds) * time.Second,
	}

	go func() {
		log.Printf("NYS Go API 已启动: http://%s", cfg.Address())
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("HTTP 服务异常退出: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	stopSummaries()
	stopAIArticles()

	shutdownContext, shutdownCancel := context.WithTimeout(context.Background(), time.Duration(cfg.Server.ShutdownTimeoutSec)*time.Second)
	defer shutdownCancel()
	if err := server.Shutdown(shutdownContext); err != nil {
		log.Printf("HTTP 服务未能平滑关闭: %v", err)
	}
	services.StopArticleViews(shutdownContext)
	select {
	case <-aiArticlesDone:
	case <-shutdownContext.Done():
	}
}
