package controller

import (
	"bytes"
	"image"
	"image/png"
	"math/rand"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"nys-go-api/internal/cache"
	"nys-go-api/internal/config"
	"nys-go-api/internal/security"
	"nys-go-api/internal/service"
	"nys-go-api/internal/session"
)

func TestTransparentThumbnail(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 512, 256))
	for i := 0; i < len(src.Pix); i += 4 {
		src.Pix[i], src.Pix[i+1], src.Pix[i+2], src.Pix[i+3] = byte(i/4), byte(i/17), byte(i/257), 128
	}
	var original bytes.Buffer
	if err := png.Encode(&original, src); err != nil {
		t.Fatal(err)
	}
	key := thumbKey{width: 64, size: int64(original.Len())}
	v := makeThumbnail(bytes.NewReader(original.Bytes()), key)
	out, err := png.Decode(bytes.NewReader(v.data))
	if err != nil || v.mime != "image/png" {
		t.Fatalf("expected PNG thumbnail: %v", err)
	}
	if _, _, _, a := out.At(32, 16).RGBA(); a != 128*257 {
		t.Fatal("alpha channel changed")
	}
	key.width = 640
	if len(makeThumbnail(bytes.NewReader(original.Bytes()), key).data) != 0 {
		t.Fatal("small image should not be upscaled")
	}
}

func TestUploadedFilesAreCachedAndNotListed(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "editorImage"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "editorImage", "a.webp"), []byte("img"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{}
	cfg.Server.Mode = "test"
	cfg.Upload.PublicPrefix = "/uploadFile/"
	cfg.Upload.Directory = dir
	cfg.Security.Whitelist = []string{"/uploadFile/**"}
	cfg.Security.InnerCallHeader = "X-Inner-Test"
	cfg.Security.InnerCallSecret = "secret"
	store := cache.NewMemoryStore()
	jwt := security.NewJWT("test", time.Hour, time.Hour)
	services := service.New(cfg, nil, store, session.NewManager(store, cfg.Security), jwt)
	cipher, err := security.NewAESCipher("7546455674406856", "7513956994549178")
	if err != nil {
		t.Fatal(err)
	}
	router := NewRouter(cfg, services, cipher)

	t.Run("thumbnail", func(t *testing.T) {
		src := image.NewNRGBA(image.Rect(0, 0, 960, 480))
		// 固定种子的纹理避免规则条纹被 PNG 压得比 640px 的 JPEG 还小。
		rng := rand.New(rand.NewSource(42))
		for i := 0; i < len(src.Pix); i += 4 {
			src.Pix[i], src.Pix[i+1], src.Pix[i+2], src.Pix[i+3] = byte(i/4), byte(i/17), byte(rng.Intn(256)), 255
		}
		var original bytes.Buffer
		if err := png.Encode(&original, src); err != nil {
			t.Fatal(err)
		}
		filename := filepath.Join(dir, "editorImage", "sample.png")
		if err := os.WriteFile(filename, original.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
		get := func(query string) *httptest.ResponseRecorder {
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest("GET", "/uploadFile/editorImage/sample.png"+query, nil))
			return w
		}
		for _, q := range []string{"", "?thumb=123", "?thumb=0"} {
			if w := get(q); w.Code != 200 || !bytes.Equal(w.Body.Bytes(), original.Bytes()) {
				t.Fatalf("expected original for %q", q)
			}
		}
		for _, want := range []int{64, 64, 160, 480, 640} {
			q := "?thumb=" + strconv.Itoa(want)
			w := get(q)
			size := w.Body.Len()
			config, _, err := image.DecodeConfig(w.Body)
			if size >= original.Len() {
				t.Fatalf("expected smaller response for %s", q)
			}
			t.Logf("%s: %d -> %d bytes", q, original.Len(), size)
			if err != nil || config.Width != want || config.Height != want/2 || w.Header().Get("Content-Type") != "image/jpeg" || w.Header().Get("X-Content-Type-Options") != "nosniff" {
				t.Fatalf("unexpected thumbnail %s: %v %v %v", q, config, err, w.Header())
			}
		}
		if err := os.Remove(filename); err != nil {
			t.Fatal(err)
		}
		if w := get("?thumb=64"); w.Code != 404 {
			t.Fatalf("deleted image returned %d", w.Code)
		}
	})

	file := httptest.NewRecorder()
	router.ServeHTTP(file, httptest.NewRequest("GET", "/uploadFile/editorImage/a.webp", nil))
	if file.Code != 200 || file.Body.String() != "img" {
		t.Fatalf("上传文件应可访问, 状态 %d", file.Code)
	}
	if !strings.Contains(file.Header().Get("Cache-Control"), "max-age=31536000") {
		t.Fatalf("上传文件应长期缓存, 实际 %q", file.Header().Get("Cache-Control"))
	}

	if file.Header().Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(file.Header().Get("Content-Security-Policy"), "sandbox") {
		t.Fatalf("上传文件应带 nosniff 和沙箱 CSP, 实际 %v", file.Header())
	}
	if err := os.WriteFile(filepath.Join(dir, "editorImage", "doc.pdf"), []byte("pdf"), 0o644); err != nil {
		t.Fatal(err)
	}
	pdf := httptest.NewRecorder()
	router.ServeHTTP(pdf, httptest.NewRequest("GET", "/uploadFile/editorImage/doc.pdf", nil))
	if pdf.Header().Get("Content-Security-Policy") != "" || pdf.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("PDF 不加沙箱（否则浏览器无法预览），但要有 nosniff, 实际 %v", pdf.Header())
	}

	listing := httptest.NewRecorder()
	router.ServeHTTP(listing, httptest.NewRequest("GET", "/uploadFile/editorImage/", nil))
	if strings.Contains(listing.Body.String(), "a.webp") {
		t.Fatalf("不应列出目录内容, 状态 %d: %s", listing.Code, listing.Body.String())
	}
}
