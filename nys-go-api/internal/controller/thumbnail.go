package controller

import (
	"bytes"
	"container/list"
	"encoding/binary"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const (
	maxSourceBytes    = 12 << 20
	maxThumbnailBytes = 32 << 20
	maxSourcePixels   = 16_000_000
	maxAvatarPixels   = 4096 * 4096
)

type thumbKey struct {
	name     string
	width    int
	size     int64
	modified time.Time
}

type thumbnail struct {
	key  thumbKey
	mime string
	data []byte
}

// 只缓存压缩后的数据。每次先检查源文件，删除上传文件后不能再通过缩略图访问。
type thumbnails struct {
	root   string
	slots  chan struct{}
	mu     sync.Mutex
	items  map[thumbKey]*list.Element
	recent list.List
	used   int
}

func newThumbnails(root string) *thumbnails {
	return &thumbnails{root: root, slots: make(chan struct{}, 2), items: make(map[thumbKey]*list.Element)}
}

func (t *thumbnails) lookup(key thumbKey) *thumbnail {
	t.mu.Lock()
	defer t.mu.Unlock()
	if e := t.items[key]; e != nil {
		t.recent.MoveToFront(e)
		return e.Value.(*thumbnail)
	}
	return nil
}

func (t *thumbnails) remember(v *thumbnail) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.items[v.key] != nil {
		return
	}
	t.items[v.key] = t.recent.PushFront(v)
	t.used += len(v.data)
	for t.used > maxThumbnailBytes || len(t.items) > 1024 {
		old := t.recent.Remove(t.recent.Back()).(*thumbnail)
		delete(t.items, old.key)
		t.used -= len(old.data)
	}
}

// 未命中尺寸白名单、格式不支持或缩放无收益时，交回原 StaticFS。
func (t *thumbnails) serve(c *gin.Context) bool {
	width := map[string]int{"64": 64, "160": 160, "480": 480, "640": 640}[c.Query("thumb")]
	if width == 0 {
		return false
	}
	name := strings.TrimPrefix(c.Param("filepath"), "/")
	if !fs.ValidPath(name) || strings.ContainsAny(name, "\\:") {
		return false
	}
	switch strings.ToLower(path.Ext(name)) {
	case ".jpg", ".jpeg", ".png", ".webp":
	default:
		return false
	}
	f, err := os.OpenInRoot(t.root, name)
	if err != nil {
		return false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxSourceBytes {
		return false
	}
	key := thumbKey{name, width, info.Size(), info.ModTime()}
	v := t.lookup(key)
	if v == nil {
		select {
		case t.slots <- struct{}{}:
		case <-time.After(250 * time.Millisecond):
			c.Header("Cache-Control", "no-store")
			return false
		case <-c.Request.Context().Done():
			return true
		}
		v = t.generate(f, key)
	}
	if len(v.data) == 0 {
		return false
	}
	c.Header("Content-Type", v.mime)
	http.ServeContent(c.Writer, c.Request, name, key.modified, bytes.NewReader(v.data))
	return true
}

func (t *thumbnails) generate(f io.Reader, key thumbKey) *thumbnail {
	defer func() { <-t.slots }()
	if cached := t.lookup(key); cached != nil {
		return cached
	}
	v := makeThumbnail(f, key)
	t.remember(v)
	return v
}

// 只在能确认 JPEG 主图方向正常时放行 EXIF。方向不明、需要旋转
// 或镜像的图片仍交给浏览器处理，避免缩略图转码丢失方向。
func normalJPEGOrientation(data []byte) bool {
	i := bytes.Index(data, []byte("Exif\x00\x00"))
	if i < 0 {
		return true
	}
	if i < 4 || data[i-4] != 0xff || data[i-3] != 0xe1 {
		return false
	}
	end := i - 2 + int(binary.BigEndian.Uint16(data[i-2:i]))
	if end > len(data) || end < i+14 {
		return false
	}
	tiff := data[i+6 : end]
	var order binary.ByteOrder
	switch string(tiff[:4]) {
	case "MM\x00*":
		order = binary.BigEndian
	case "II*\x00":
		order = binary.LittleEndian
	default:
		return false
	}
	offset := int(order.Uint32(tiff[4:8]))
	if offset < 8 || offset > len(tiff)-2 {
		return false
	}
	count := int(order.Uint16(tiff[offset:]))
	entries := tiff[offset+2:]
	if count > len(entries)/12 {
		return false
	}
	for n := 0; n < count; n++ {
		entry := entries[n*12:]
		if order.Uint16(entry) == 0x0112 {
			return order.Uint16(entry[2:]) == 3 && order.Uint32(entry[4:]) == 1 && order.Uint16(entry[8:]) == 1
		}
	}
	return true
}

func makeThumbnail(f io.Reader, key thumbKey) *thumbnail {
	// 空结果也缓存，避免每次解码小图、动图或压缩后更大的图片。
	v := &thumbnail{key: key}
	data, err := io.ReadAll(io.LimitReader(f, maxSourceBytes+1))
	if err != nil || int64(len(data)) != key.size {
		return v
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= key.width || cfg.Height <= 0 || cfg.Width > 8192 || cfg.Height > 8192 {
		return v
	}
	limit := maxSourcePixels
	avatar := strings.HasPrefix(key.name, "userAvatar/") && (key.width == 64 || key.width == 160)
	if avatar {
		limit = maxAvatarPixels
	}
	if cfg.Width*cfg.Height > limit {
		return v
	}
	// 保留动画及可能依赖 EXIF 方向的照片，避免转码后旋转或丢帧。
	switch format {
	case "jpeg":
		if bytes.Contains(data, []byte("Exif\x00\x00")) && (!avatar || !normalJPEGOrientation(data)) {
			return v
		}
	case "png":
		if bytes.Contains(data, []byte("acTL")) || bytes.Contains(data, []byte("eXIf")) {
			return v
		}
	case "webp":
		if len(data) < 21 || (string(data[12:16]) == "VP8X" && data[20]&0x0a != 0) {
			return v
		}
	default:
		return v
	}
	height := max(1, (cfg.Height*key.width+cfg.Width/2)/cfg.Width)
	if height > 2048 {
		return v
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return v
	}
	dst := image.NewRGBA(image.Rect(0, 0, key.width, height))
	// CatmullRom 的中间缓冲区每像素占 32 字节，长图改用固定内存的双线性缩放。
	var scaler draw.Scaler = draw.CatmullRom
	if key.width*cfg.Height > 1<<20 {
		scaler = draw.ApproxBiLinear
	}
	scaler.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
	var out bytes.Buffer
	if dst.Opaque() {
		v.mime = "image/jpeg"
		err = jpeg.Encode(&out, dst, &jpeg.Options{Quality: 86})
	} else {
		v.mime = "image/png"
		err = png.Encode(&out, dst)
	}
	if err == nil && out.Len() < len(data) {
		v.data = out.Bytes()
	}
	return v
}
