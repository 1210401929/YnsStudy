package controller

import (
	"strings"
	"testing"

	"nys-go-api/internal/config"
	"nys-go-api/internal/service"
)

func TestArticleMarkupReuse(t *testing.T) {
	raw := `<p style="color: red">复用这一段中文</p><img src="/photo.jpg"><p>another paragraph</p>`
	parts := articleMarkup(raw)
	if len(parts) != 5 || parts[1] != 0 || parts[3] != 1 {
		t.Fatal(parts)
	}
	nodes := []string{"复用这一段中文", "another paragraph"}
	var out strings.Builder
	for _, part := range parts {
		switch v := part.(type) {
		case string:
			out.WriteString(v)
		case int:
			out.WriteString(nodes[v])
		}
	}
	if out.String() != raw {
		t.Fatal(out.String())
	}
	shell := `<html><head></head><body><div id="app"></div></body></html>`
	article := map[string]any{"GUID": "7", "BLOG_TYPE": "public", "MAINTEXT": raw + "<script>alert(1)</script>", "USEREMAIL": "secret@example.org"}
	page := renderSEOArticleHTML(shell, article, service.ArticleLinks{}, testOwner(), &config.Config{})
	_, payload, ok := strings.Cut(page, `id="yns-article-body">`)
	if !ok || strings.Contains(payload, "复用这一段中文") || strings.Contains(page, "<script>alert") || strings.Contains(page, "secret@example.org") {
		t.Fatal("正文片段包含重复文本、可执行脚本或私有数据")
	}
}
