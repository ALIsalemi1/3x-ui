package model

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"strings"
)

const MaxBotBannerBytes = 1 << 20

// DecodeBotBanner accepts embedded photos only; remote URLs are never fetched.
func DecodeBotBanner(value string) ([]byte, string, error) {
	if value == "" {
		return nil, "", nil
	}
	if len(value) > base64.StdEncoding.EncodedLen(MaxBotBannerBytes)+32 {
		return nil, "", errors.New("banner must be at most 1 MiB")
	}
	header, encoded, ok := strings.Cut(value, ",")
	format := ""
	switch header {
	case "data:image/png;base64":
		format = "png"
	case "data:image/jpeg;base64":
		format = "jpeg"
	}
	if !ok || format == "" {
		return nil, "", errors.New("banner must be a PNG or JPEG image")
	}
	data, err := base64.StdEncoding.Strict().DecodeString(encoded)
	if err != nil || len(data) > MaxBotBannerBytes {
		return nil, "", errors.New("invalid banner data or size")
	}
	cfg, actual, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || actual != format || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 4096 || cfg.Height > 4096 || cfg.Width > 20*cfg.Height || cfg.Height > 20*cfg.Width {
		return nil, "", errors.New("invalid banner dimensions or image format")
	}
	if _, _, err := image.Decode(bytes.NewReader(data)); err != nil {
		return nil, "", errors.New("banner image is corrupt")
	}
	return data, format, nil
}
