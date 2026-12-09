package service

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"nys-go-api/internal/config"
)

func TestNextAIArticleRunSkipsMissedIntervals(t *testing.T) {
	due := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	interval := 24 * time.Hour
	for _, tc := range []struct {
		name string
		now  time.Time
		want time.Time
	}{
		{"on schedule", due.Add(40 * time.Second), due.Add(interval)},
		{"after downtime", due.Add(3*interval + time.Hour), due.Add(4 * interval)},
		{"exactly on next slot", due.Add(interval), due.Add(2 * interval)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := nextAIArticleRun(due, tc.now, interval); !got.Equal(tc.want) {
				t.Fatalf("next run = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestAIArticleKeyIsEncryptedWithRandomNonce(t *testing.T) {
	svc := Service{Config: &config.Config{Security: config.SecurityConfig{JWTSecret: "test-only-secret"}}}
	keyCipher, err := svc.aiArticleKeyCipher()
	if err != nil {
		t.Fatal(err)
	}
	key := []byte("test-only-provider-key")
	sealed := keyCipher.Seal(nil, nil, key, nil)
	if bytes.Equal(sealed, keyCipher.Seal(nil, nil, key, nil)) || bytes.Contains(sealed, key) {
		t.Fatal("key ciphertext contains the original key or reused the nonce")
	}
	settings := aiArticleModelSettings{name: defaultAIArticleModel, ciphertext: sealed}
	if got, err := svc.openAIArticleKey(settings); err != nil || got != string(key) {
		t.Fatalf("opening saved key failed: %v", err)
	}
	svc.Config.Security.JWTSecret = "rotated-test-secret"
	if _, err := svc.openAIArticleKey(settings); err == nil {
		t.Fatal("rotated secret opened the original key")
	}
}

type aiArticleTestTransport func(*http.Request) (*http.Response, error)

func (transport aiArticleTestTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return transport(req)
}

func TestGenerateAIArticleRejectsIncompleteOutputAndFiltersHTML(t *testing.T) {
	for _, tc := range []struct {
		name, finishReason, content, wantHTML string
		wantError                             bool
	}{
		{"valid", "stop", `{"title":"Go 入门","content":"<p onclick='test()'>正文</p><script>bad()</script>"}`, "<p>正文</p>", false},
		{"incomplete", "length", `{"title":"Go 入门","content":"<p>正文</p>"}`, "", true},
		{"unsafe-only article", "stop", `{"title":"Go 入门","content":"<script>bad()</script>"}`, "", true},
		{"empty JSON output", "stop", `  `, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := &http.Client{Transport: aiArticleTestTransport(func(req *http.Request) (*http.Response, error) {
				defer req.Body.Close()
				if req.Method != http.MethodPost || req.URL.String() != deepSeekArticleURL || req.Header.Get("Authorization") != "Bearer test-key" {
					t.Fatal("unexpected DeepSeek request")
				}
				body, err := io.ReadAll(req.Body)
				if err != nil || !bytes.Contains(body, []byte("Go 教程")) || !bytes.Contains(body, []byte("800")) ||
					!bytes.Contains(body, []byte("口语化")) || !bytes.Contains(body, []byte("json_object")) {
					t.Fatalf("DeepSeek request did not include the job options or JSON mode: %s", body)
				}
				content, _ := json.Marshal(tc.content)
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"choices":[{"finish_reason":"` +
					tc.finishReason + `","message":{"content":` + string(content) + `}}]}`))}, nil
			})}
			article, err := generateAIArticle(context.Background(), client, defaultAIArticleModel, "test-key", AIArticleOptions{
				Topic: "Go 教程", TargetWords: 800, Tone: "口语化",
			})
			if (err != nil) != tc.wantError {
				t.Fatalf("generate error = %v, want error = %v", err, tc.wantError)
			}
			if !tc.wantError && (article.Content != tc.wantHTML || article.Title != "Go 入门") {
				t.Fatalf("unexpected article: %+v", article)
			}
		})
	}
}
