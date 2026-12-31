package controller

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/jpeg"
	"testing"
)

func avatarEXIF(order binary.ByteOrder, orientation uint16) []byte {
	header := []byte("\xff\xd8\xff\xe1\x00\x22Exif\x00\x00")
	tiff := make([]byte, 26)
	copy(tiff, "MM")
	if order == binary.LittleEndian {
		copy(tiff, "II")
	}
	order.PutUint16(tiff[2:], 42)
	order.PutUint32(tiff[4:], 8)
	order.PutUint16(tiff[8:], 1)
	order.PutUint16(tiff[10:], 0x0112)
	order.PutUint16(tiff[12:], 3)
	order.PutUint32(tiff[14:], 1)
	order.PutUint16(tiff[18:], orientation)
	return append(header, tiff...)
}

func TestAvatarOrientation(t *testing.T) {
	for _, order := range []binary.ByteOrder{binary.BigEndian, binary.LittleEndian} {
		for _, orientation := range []uint16{0, 1, 2, 3, 4, 5, 6, 7, 8, 9} {
			header := avatarEXIF(order, orientation)
			if normalJPEGOrientation(header) != (orientation == 1) {
				t.Fatal(order, orientation)
			}
			for end := 12; end < len(header); end++ {
				if normalJPEGOrientation(header[:end]) {
					t.Fatal("incomplete EXIF accepted", end)
				}
			}
		}
		bad := avatarEXIF(order, 1)
		order.PutUint32(bad[16:], 0xffffffff)
		if normalJPEGOrientation(bad) {
			t.Fatal("invalid IFD offset accepted")
		}
	}
}

func TestLargeAvatar(t *testing.T) {
	if testing.Short() {
		t.Skip("4096px JPEG")
	}
	var jpg bytes.Buffer
	if err := jpeg.Encode(&jpg, image.NewGray(image.Rect(0, 0, 4096, 4096)), nil); err != nil {
		t.Fatal(err)
	}
	data := append(avatarEXIF(binary.BigEndian, 1), jpg.Bytes()[2:]...)
	key := thumbKey{name: "userAvatar/large.jpg", size: int64(len(data))}
	for _, w := range []int{64, 160} {
		key.width = w
		v := makeThumbnail(bytes.NewReader(data), key)
		cfg, err := jpeg.DecodeConfig(bytes.NewReader(v.data))
		if err != nil || cfg.Width != w || cfg.Height != w || len(v.data) >= len(data) {
			t.Fatal(cfg, err)
		}
	}
	for _, test := range []thumbKey{{name: "editorImage/large.jpg", width: 160}, {name: key.name, width: 480}} {
		test.size = key.size
		if len(makeThumbnail(bytes.NewReader(data), test).data) != 0 {
			t.Fatal("unexpectedly relaxed non-avatar limit")
		}
	}
}
