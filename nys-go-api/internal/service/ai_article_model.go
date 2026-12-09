package service

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/microcosm-cc/bluemonday"

	"nys-go-api/internal/model"
)

const (
	defaultAIArticleModel = "deepseek-flash"
	deepSeekArticleURL    = "https://api.deepseek.com/chat/completions"
	aiArticleTimeout      = 90 * time.Second
)

var (
	aiArticleModelName = regexp.MustCompile(`^deepseek-[a-z0-9][a-z0-9.-]{0,62}$`)
	aiArticleKeyValue  = regexp.MustCompile(`^[\x21-\x7e]{1,512}$`)
	articleAIHTTP      = &http.Client{
		Timeout: aiArticleTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	generatedArticleHTML = bluemonday.NewPolicy().AllowElements(
		"p", "br", "strong", "em", "ul", "ol", "li", "h2", "h3", "h4", "pre", "code", "blockquote",
	)
)

type aiArticleModelSettings struct {
	name       string
	ciphertext []byte
}

func (s *Service) loadAIArticleModel(ctx context.Context) (aiArticleModelSettings, error) {
	settings := aiArticleModelSettings{name: defaultAIArticleModel}
	err := s.Repo.DB().QueryRowContext(ctx, "SELECT MODEL_NAME, KEY_CIPHERTEXT FROM aiArticleModel WHERE ID = 1").Scan(&settings.name, &settings.ciphertext)
	if errors.Is(err, sql.ErrNoRows) {
		return settings, nil
	}
	return settings, err
}

func (s *Service) aiArticleKeyCipher() (cipher.AEAD, error) {
	// JWT 密钥仅在服务端使用。用独立的派生值加密 API Key。
	key := sha256.Sum256([]byte("NYS AI article API key\x00" + s.Config.Security.JWTSecret))
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

func (s *Service) openAIArticleKey(settings aiArticleModelSettings) (string, error) {
	if len(settings.ciphertext) == 0 {
		return "", errors.New("站长尚未配置自动发文的 DeepSeek API Key")
	}
	keyCipher, err := s.aiArticleKeyCipher()
	if err == nil {
		plain, openErr := keyCipher.Open(nil, nil, settings.ciphertext, nil)
		if openErr == nil {
			return string(plain), nil
		}
	}
	return "", errors.New("DeepSeek API Key 无法读取，请在后台重新保存")
}

func (s *Service) GetAIArticleModel(c *gin.Context) model.Result {
	if _, failure := s.requireSuperAdmin(c); failure != nil {
		return *failure
	}
	return s.aiArticleModelResult(contextOf(c))
}

func (s *Service) SetAIArticleModel(c *gin.Context, name, apiKey string) model.Result {
	if _, failure := s.requireSuperAdmin(c); failure != nil {
		return *failure
	}
	name = strings.TrimSpace(name)
	apiKey = strings.TrimSpace(apiKey)
	if !aiArticleModelName.MatchString(name) {
		return model.Failure("请输入有效的 DeepSeek 模型名称")
	}
	var ciphertext []byte
	if apiKey != "" {
		if !aiArticleKeyValue.MatchString(apiKey) {
			return model.Failure("DeepSeek API Key 格式无效")
		}
		keyCipher, err := s.aiArticleKeyCipher()
		if err != nil {
			return model.Failure("加密 DeepSeek API Key 失败")
		}
		ciphertext = keyCipher.Seal(nil, nil, []byte(apiKey), nil)
	}
	ctx := contextOf(c)
	_, err := s.Repo.Exec(ctx, `INSERT INTO aiArticleModel (ID, MODEL_NAME, KEY_CIPHERTEXT) VALUES (1, ?, ?)
ON DUPLICATE KEY UPDATE MODEL_NAME = VALUES(MODEL_NAME), KEY_CIPHERTEXT = COALESCE(VALUES(KEY_CIPHERTEXT), KEY_CIPHERTEXT)`, name, ciphertext)
	if err != nil {
		return aiArticleStorageFailure("保存模型配置", err)
	}
	return s.aiArticleModelResult(ctx)
}

func (s *Service) aiArticleModelResult(ctx context.Context) model.Result {
	settings, err := s.loadAIArticleModel(ctx)
	if err != nil {
		return aiArticleStorageFailure("读取模型配置", err)
	}
	_, keyErr := s.openAIArticleKey(settings)
	return model.Success(map[string]any{"model": settings.name, "keyConfigured": keyErr == nil})
}

type aiGeneratedArticle struct {
	Title   string `json:"title"`
	Content string `json:"content"`
}

func generateAIArticle(ctx context.Context, client *http.Client, modelName, apiKey string, options AIArticleOptions) (aiGeneratedArticle, error) {
	var article aiGeneratedArticle
	prompt := fmt.Sprintf("题材或写作要求：%s\n目标正文字数：%d\n口吻语气：%s", options.Topic, options.TargetWords, options.Tone)
	payload, err := json.Marshal(map[string]any{
		"model": modelName,
		"messages": []aiMessage{
			{Role: "system", Content: `根据写作要求生成一篇可直接发布的完整文章，不虚构作者经历或信息来源。只返回 JSON 对象，例如 {"title":"文章标题","content":"<p>文章正文。</p>"}。标题只用纯文本，正文使用 p、h2、h3、列表、代码块等基础 HTML。`},
			{Role: "user", Content: prompt},
		},
		"response_format": map[string]string{"type": "json_object"},
		"thinking":        map[string]string{"type": "disabled"},
		"max_tokens":      8192,
	})
	if err != nil {
		return article, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, deepSeekArticleURL, bytes.NewReader(payload))
	if err != nil {
		return article, err
	}
	request.Header.Set("Authorization", "Bearer "+apiKey)
	request.Header.Set("Content-Type", "application/json")
	response, err := client.Do(request)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return article, errors.New("DeepSeek 生成文章超时")
		}
		return article, errors.New("无法连接 DeepSeek")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return article, fmt.Errorf("DeepSeek 请求失败（HTTP %d）", response.StatusCode)
	}
	var result struct {
		Choices []struct {
			FinishReason string    `json:"finish_reason"`
			Message      aiMessage `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 1024*1024)).Decode(&result); err != nil || len(result.Choices) == 0 {
		return article, errors.New("DeepSeek 返回了无效的文章响应")
	}
	choice := result.Choices[0]
	if choice.FinishReason != "stop" {
		return article, errors.New("DeepSeek 未能生成完整文章")
	}
	if err := json.Unmarshal([]byte(choice.Message.Content), &article); err != nil {
		return article, errors.New("DeepSeek 返回的文章格式无效")
	}
	article.Title = strings.TrimSpace(htmlToSearchText(article.Title))
	article.Content = generatedArticleHTML.Sanitize(strings.TrimSpace(article.Content))
	if article.Title == "" || utf8.RuneCountInString(article.Title) > 200 || htmlToSearchText(article.Content) == "" {
		return article, errors.New("DeepSeek 返回的文章标题或正文无效")
	}
	return article, nil
}
