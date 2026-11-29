package model

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
	"strings"
	"testing"
)

func TestDecodeBotBanner(t *testing.T) {
	var photo bytes.Buffer
	if err := png.Encode(&photo, image.NewRGBA(image.Rect(0, 0, 16, 9))); err != nil {
		t.Fatal(err)
	}
	valid := "data:image/png;base64," + base64.StdEncoding.EncodeToString(photo.Bytes())
	data, format, err := DecodeBotBanner(valid)
	if err != nil || format != "png" || !bytes.Equal(data, photo.Bytes()) {
		t.Fatalf("valid photo rejected: %s %v", format, err)
	}
	if data, _, err := DecodeBotBanner(""); err != nil || len(data) != 0 {
		t.Fatal("empty image must preserve default banner")
	}
	for _, invalid := range []string{
		"https://example.com/image.png",
		"data:image/svg+xml;base64,PHN2Zz4=",
		"data:image/png;base64,broken",
		strings.Replace(valid, "image/png", "image/jpeg", 1),
		"data:image/png;base64," + base64.StdEncoding.EncodeToString(photo.Bytes()[:30]),
		"data:image/png;base64," + strings.Repeat("A", base64.StdEncoding.EncodedLen(MaxBotBannerBytes)+4),
	} {
		if _, _, err := DecodeBotBanner(invalid); err == nil {
			t.Fatal("invalid image accepted")
		}
	}
	photo.Reset()
	if err := png.Encode(&photo, image.NewRGBA(image.Rect(0, 0, 21, 1))); err != nil {
		t.Fatal(err)
	}
	if _, _, err := DecodeBotBanner("data:image/png;base64," + base64.StdEncoding.EncodeToString(photo.Bytes())); err == nil {
		t.Fatal("invalid aspect ratio accepted")
	}
}
