package resellerbot

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/mhsanaei/3x-ui/v3/internal/database/model"

	"github.com/mymmrac/telego"
	tu "github.com/mymmrac/telego/telegoutil"
)

//go:embed assets/welcome.png
var welcomeBanner []byte

func (inst *botInstance) sendWelcome(chatID int64, text string, markup telego.ReplyMarkup) {
	inst.sendShopBanner(chatID, "welcome.png", welcomeBanner, text, markup)
}

//go:embed assets/germany.png
var germanyBanner []byte

type bannerReader struct {
	*bytes.Reader
	filename string
}

func (r bannerReader) Name() string { return r.filename }

func bannerPhotoParams(chatID int64, filename string, data []byte, text string, markup telego.ReplyMarkup) (*telego.SendPhotoParams, bool) {
	params := &telego.SendPhotoParams{
		ChatID: tu.ID(chatID),
		Photo:  telego.InputFile{File: bannerReader{Reader: bytes.NewReader(data), filename: filename}},
	}
	// Keep long welcome messages intact rather than truncating text or HTML
	// to fit Telegram's smaller photo-caption limit.
	separateText := utf8.RuneCountInString(text) > 1024
	if !separateText {
		params.Caption, params.ParseMode, params.ReplyMarkup = text, "HTML", markup
	}
	return params, separateText
}

func (inst *botInstance) sendShopBanner(chatID int64, filename string, data []byte, text string, markup telego.ReplyMarkup) {
	if cfg, err := configFor(inst.ownerId); err == nil && cfg != nil {
		value := ""
		switch filename {
		case "welcome.png":
			value = cfg.Presentation.WelcomeImage
		case "germany.png":
			value = cfg.Presentation.PlansImage
		}
		if value != "" {
			if custom, format, err := model.DecodeBotBanner(value); err == nil {
				data = custom
				filename = "banner." + format
			}
		}
	}
	inst.sendBanner(chatID, filename, data, text, markup)
}

func (inst *botInstance) sendBanner(chatID int64, filename string, data []byte, text string, markup telego.ReplyMarkup) {
	cacheKey := fmt.Sprintf("%s:%x", filename, sha256.Sum256(data))
	params, separateText := bannerPhotoParams(chatID, filename, data, text, markup)
	upload := params.Photo
	cached, hasCached := inst.bannerFiles.Load(cacheKey)
	if hasCached {
		params.Photo = telego.InputFile{FileID: cached.(string)}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	message, err := inst.bot.SendPhoto(ctx, params)
	if err != nil && hasCached {
		inst.bannerFiles.Delete(cacheKey)
		params.Photo = upload
		message, err = inst.bot.SendPhoto(ctx, params)
	}
	if err == nil && message != nil && len(message.Photo) > 0 {
		inst.bannerFiles.Store(cacheKey, message.Photo[len(message.Photo)-1].FileID)
	}
	// A failed photo upload must not block choosing a language, using the
	// menu, or buying a plan. Text and buttons remain available.
	if err != nil || separateText {
		inst.send(chatID, text, markup)
	}
}
