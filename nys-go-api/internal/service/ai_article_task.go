package service

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"log"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/go-sql-driver/mysql"
	"nys-go-api/internal/model"
)

const (
	aiArticlePollInterval = 10 * time.Second
	aiArticleRunLease     = 2 * time.Minute
	aiArticleOwnerQuery   = "SELECT COALESCE(CODE, ''), COALESCE(NAME, ''), COALESCE(ROLE, ''), COALESCE(ISBAN, '0') FROM userInfo WHERE GUID = ?"
)

var errAIArticlePermission = errors.New("任务作者已没有自动发文权限，任务已暂停")

type AIArticleOptions struct {
	Topic           string `json:"topic"`
	TargetWords     int    `json:"targetWords"`
	Tone            string `json:"tone"`
	IntervalMinutes int    `json:"intervalMinutes"`
	Enabled         bool   `json:"enabled"`
}

type aiArticleTask struct {
	AIArticleOptions
	NextRunAt     *time.Time `json:"nextRunAt"`
	LastRunAt     *time.Time `json:"lastRunAt"`
	LastArticleID string     `json:"lastArticleId"`
	LastError     string     `json:"lastError"`
	Running       bool       `json:"running"`
	ModelReady    bool       `json:"modelReady"`
}

func aiArticleMigrationMissing(err error) bool {
	var mysqlErr *mysql.MySQLError
	return errors.As(err, &mysqlErr) && mysqlErr.Number == 1146
}

func aiArticleStorageFailure(action string, err error) model.Result {
	if aiArticleMigrationMissing(err) {
		return model.Failure("AI 自动发文尚未安装数据库迁移 022")
	}
	log.Printf("AI 自动发文：%s失败: %v", action, err)
	return model.Failure(action + "失败，请稍后重试")
}

func (s *Service) GetAIArticleTask(c *gin.Context) model.Result {
	actor, failure := s.requireAdmin(c)
	if failure != nil {
		return *failure
	}
	return s.aiArticleTaskResult(contextOf(c), actor.User.GUID)
}

func (s *Service) aiArticleTaskResult(ctx context.Context, userID string) model.Result {
	task, err := s.loadAIArticleTask(ctx, userID, "")
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return aiArticleStorageFailure("读取自动发文任务", err)
	}
	if errors.Is(err, sql.ErrNoRows) {
		task.AIArticleOptions = AIArticleOptions{TargetWords: 1000, Tone: "清晰自然", IntervalMinutes: 1440}
	}
	settings, err := s.loadAIArticleModel(ctx)
	if err != nil {
		return aiArticleStorageFailure("读取模型配置", err)
	}
	_, keyErr := s.openAIArticleKey(settings)
	task.ModelReady = keyErr == nil
	return model.Success(task)
}

func (s *Service) SetAIArticleTask(c *gin.Context, options AIArticleOptions) model.Result {
	actor, failure := s.requireAdmin(c)
	if failure != nil {
		return *failure
	}
	ctx := contextOf(c)
	options.Topic = strings.TrimSpace(options.Topic)
	options.Tone = strings.TrimSpace(options.Tone)
	if options.Topic == "" || utf8.RuneCountInString(options.Topic) > 500 {
		return model.Failure("题材或写作要求须为 1 至 500 字")
	}
	if options.Tone == "" || utf8.RuneCountInString(options.Tone) > 120 {
		return model.Failure("口吻语气须为 1 至 120 字")
	}
	if options.TargetWords < 200 || options.TargetWords > 5000 {
		return model.Failure("目标字数须在 200 至 5000 字之间")
	}
	if options.IntervalMinutes < 1 || options.IntervalMinutes > 30*24*60 {
		return model.Failure("发文间隔须在 1 分钟至 30 天之间")
	}
	var nextRun *time.Time
	if options.Enabled {
		settings, err := s.loadAIArticleModel(ctx)
		if err != nil {
			return aiArticleStorageFailure("读取模型配置", err)
		}
		if _, err := s.openAIArticleKey(settings); err != nil {
			return model.Failure(err.Error())
		}
		next := time.Now().Add(articleInterval(options.IntervalMinutes))
		nextRun = &next
	}
	// 配置变化会取消尚未发布的生成。单独修改题材、字数或口吻时保留原定时间。
	_, err := s.Repo.Exec(ctx, `INSERT INTO aiArticleTask
(USER_ID, TOPIC, TARGET_WORDS, TONE, INTERVAL_MINUTES, ENABLED, NEXT_RUN_AT) VALUES (?, ?, ?, ?, ?, ?, ?)
ON DUPLICATE KEY UPDATE
NEXT_RUN_AT = CASE WHEN NOT VALUES(ENABLED) OR NOT ENABLED OR INTERVAL_MINUTES <> VALUES(INTERVAL_MINUTES)
                   THEN VALUES(NEXT_RUN_AT) ELSE NEXT_RUN_AT END,
RUN_TOKEN = CASE WHEN ENABLED = VALUES(ENABLED) AND INTERVAL_MINUTES = VALUES(INTERVAL_MINUTES)
                 AND BINARY TOPIC = BINARY VALUES(TOPIC) AND BINARY TONE = BINARY VALUES(TONE)
                 AND TARGET_WORDS = VALUES(TARGET_WORDS) THEN RUN_TOKEN ELSE NULL END,
LEASE_UNTIL = IF(RUN_TOKEN IS NULL, NULL, LEASE_UNTIL), TOPIC = VALUES(TOPIC), TARGET_WORDS = VALUES(TARGET_WORDS),
TONE = VALUES(TONE), INTERVAL_MINUTES = VALUES(INTERVAL_MINUTES), ENABLED = VALUES(ENABLED)`,
		actor.User.GUID, options.Topic, options.TargetWords, options.Tone, options.IntervalMinutes, options.Enabled, nextRun)
	if err != nil {
		return aiArticleStorageFailure("保存自动发文任务", err)
	}
	return s.aiArticleTaskResult(ctx, actor.User.GUID)
}

func (s *Service) loadAIArticleTask(ctx context.Context, userID, token string) (aiArticleTask, error) {
	var task aiArticleTask
	var leaseUntil *time.Time
	err := s.Repo.DB().QueryRowContext(ctx, `SELECT TOPIC, TARGET_WORDS, TONE, INTERVAL_MINUTES, ENABLED, NEXT_RUN_AT,
LAST_RUN_AT, COALESCE(LAST_ARTICLE_ID, ''), LAST_ERROR, LEASE_UNTIL
FROM aiArticleTask WHERE USER_ID = ? AND (? = '' OR RUN_TOKEN = ?)`, userID, token, token).
		Scan(&task.Topic, &task.TargetWords, &task.Tone, &task.IntervalMinutes, &task.Enabled, &task.NextRunAt,
			&task.LastRunAt, &task.LastArticleID, &task.LastError, &leaseUntil)
	task.Running = leaseUntil != nil && leaseUntil.After(time.Now())
	return task, err
}

func articleInterval(minutes int) time.Duration {
	return time.Duration(minutes) * time.Minute
}

// 发布耗时和短暂停机不改变发文节奏。错过多轮时只执行一次，随后回到原定时间。
func nextAIArticleRun(scheduled, now time.Time, interval time.Duration) time.Time {
	if scheduled.After(now) {
		return scheduled
	}
	return scheduled.Add((now.Sub(scheduled)/interval + 1) * interval)
}

func (s *Service) RunAIArticleScheduler(ctx context.Context) {
	ticker := time.NewTicker(aiArticlePollInterval)
	defer ticker.Stop()
	for ctx.Err() == nil {
		s.runDueAIArticles(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *Service) runDueAIArticles(ctx context.Context) {
	now := time.Now()
	rows, err := s.Repo.Query(ctx, `SELECT USER_ID FROM aiArticleTask
WHERE ENABLED = 1 AND NEXT_RUN_AT <= ? AND (LEASE_UNTIL IS NULL OR LEASE_UNTIL <= ?) ORDER BY NEXT_RUN_AT LIMIT 20`, now, now)
	if err != nil {
		if ctx.Err() == nil && !aiArticleMigrationMissing(err) {
			log.Printf("AI 自动发文：查询到期任务失败: %v", err)
		}
		return
	}
	for _, row := range rows {
		if ctx.Err() != nil {
			return
		}
		s.runAIArticle(ctx, model.StringValue(row, "USER_ID"))
	}
}

func (s *Service) runAIArticle(ctx context.Context, userID string) {
	now := time.Now()
	token := rand.Text()
	claimed, err := s.Repo.Exec(ctx, `UPDATE aiArticleTask SET RUN_TOKEN = ?, LEASE_UNTIL = ?
WHERE USER_ID = ? AND ENABLED = 1 AND NEXT_RUN_AT <= ? AND (LEASE_UNTIL IS NULL OR LEASE_UNTIL <= ?)`,
		token, now.Add(aiArticleRunLease), userID, now, now)
	if err != nil {
		log.Printf("AI 自动发文：领取任务失败: %v", err)
		return
	}
	if claimed == 0 {
		return
	}
	task, err := s.loadAIArticleTask(ctx, userID, token)
	if err == nil {
		err = s.publishAIArticle(ctx, userID, token, task)
	}
	if err == nil || errors.Is(err, sql.ErrNoRows) {
		return
	}
	if ctx.Err() != nil || task.NextRunAt == nil {
		// 平滑关闭或领取后读取失败时立即释放，崩溃则由租约到期接管。
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		_, _ = s.Repo.Exec(cleanup, "UPDATE aiArticleTask SET RUN_TOKEN = NULL, LEASE_UNTIL = NULL WHERE USER_ID = ? AND RUN_TOKEN = ?", userID, token)
		return
	}
	finished := time.Now()
	allowed := !errors.Is(err, errAIArticlePermission)
	var nextRun *time.Time
	if allowed {
		next := nextAIArticleRun(*task.NextRunAt, finished, articleInterval(task.IntervalMinutes))
		nextRun = &next
	}
	_, err = s.Repo.Exec(ctx, `UPDATE aiArticleTask SET ENABLED = ?, NEXT_RUN_AT = ?, LAST_RUN_AT = ?, LAST_ERROR = ?,
RUN_TOKEN = NULL, LEASE_UNTIL = NULL WHERE USER_ID = ? AND RUN_TOKEN = ?`,
		allowed, nextRun, finished, truncateText(err.Error(), 255), userID, token)
	if err != nil {
		log.Printf("AI 自动发文：记录失败结果失败: %v", err)
	}
}

func (s *Service) aiArticleAuthor(row *sql.Row) (model.User, error) {
	var user model.User
	err := row.Scan(&user.Code, &user.Name, &user.Role, &user.IsBan)
	if errors.Is(err, sql.ErrNoRows) {
		return user, errAIArticlePermission
	}
	if err != nil {
		return user, err
	}
	if user.Code == "" || user.IsBan == "1" || (user.Code != s.superAdminCode() && user.Role != "admin") {
		return user, errAIArticlePermission
	}
	return user, nil
}

func (s *Service) publishAIArticle(ctx context.Context, userID, token string, task aiArticleTask) error {
	if _, err := s.aiArticleAuthor(s.Repo.DB().QueryRowContext(ctx, aiArticleOwnerQuery, userID)); err != nil {
		return aiArticlePublishError(err)
	}
	settings, err := s.loadAIArticleModel(ctx)
	if err != nil {
		return aiArticlePublishError(err)
	}
	key, err := s.openAIArticleKey(settings)
	if err != nil {
		return err
	}
	article, err := generateAIArticle(ctx, articleAIHTTP, settings.name, key, task.AIArticleOptions)
	if err != nil {
		return err
	}
	blog := s.prepareNewBlog(ctx, map[string]any{"BLOG_TITLE": article.Title, "MAINTEXT": article.Content, "BLOG_TYPE": "public"})
	saved, err := s.commitAIArticle(ctx, userID, token, task, blog)
	if err != nil {
		return aiArticlePublishError(err)
	}
	s.notifyNewPublicBlog(ctx, saved)
	return nil
}

func aiArticlePublishError(err error) error {
	if errors.Is(err, errAIArticlePermission) || errors.Is(err, sql.ErrNoRows) {
		return err
	}
	log.Printf("AI 自动发文：发布文章失败: %v", err)
	return errors.New("保存文章失败，请查看服务端日志")
}

func (s *Service) commitAIArticle(ctx context.Context, userID, token string, task aiArticleTask, blog map[string]any) (map[string]any, error) {
	tx, err := s.Repo.DB().BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	// 原子校验任务、作者权限并发布，任务被暂停或由其他进程接管后，旧结果不能再发布。
	var currentToken string
	err = tx.QueryRowContext(ctx, `SELECT RUN_TOKEN FROM aiArticleTask
WHERE USER_ID = ? AND RUN_TOKEN = ? AND ENABLED = 1 AND LEASE_UNTIL > ? FOR UPDATE`, userID, token, time.Now()).Scan(&currentToken)
	if err != nil {
		return nil, err
	}
	user, err := s.aiArticleAuthor(tx.QueryRowContext(ctx, aiArticleOwnerQuery+" FOR UPDATE", userID))
	if err != nil {
		return nil, err
	}
	saved, err := s.insertNewBlog(ctx, tx, &user, blog)
	if err != nil {
		return nil, err
	}
	guid := model.StringValue(saved, "GUID")
	if guid == "" {
		return nil, errors.New("自动发布未取得文章编号")
	}
	finished := time.Now()
	next := nextAIArticleRun(*task.NextRunAt, finished, articleInterval(task.IntervalMinutes))
	_, err = tx.ExecContext(ctx, `UPDATE aiArticleTask SET NEXT_RUN_AT = ?, LAST_RUN_AT = ?, LAST_ARTICLE_ID = ?, LAST_ERROR = '',
RUN_TOKEN = NULL, LEASE_UNTIL = NULL WHERE USER_ID = ?`, next, finished, guid, userID)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return saved, nil
}
