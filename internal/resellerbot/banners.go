package resellerbot

import (
	"bytes"
	"context"
	_ "embed"
	"time"
	"unicode/utf8"

	"github.com/mymmrac/telego"
	tu "github.com/mymmrac/telego/telegoutil"
)

//go:embed assets/welcome.png
var welcomeBanner []byte

//go:embed assets/welcome.mp4
var welcomeAnimation []byte

func (inst *botInstance) sendWelcome(chatID int64, text string, markup telego.ReplyMarkup) {
	const filename = "welcome.mp4"
	params := &telego.SendAnimationParams{
		ChatID:    tu.ID(chatID),
		Animation: telego.InputFile{File: bannerReader{Reader: bytes.NewReader(welcomeAnimation), filename: filename}},
	}
	separateText := utf8.RuneCountInString(text) > 1024
	if !separateText {
		params.Caption, params.ParseMode, params.ReplyMarkup = text, "HTML", markup
	}
	upload := params.Animation
	if cached, ok := inst.bannerFiles.Load(filename); ok {
		params.Animation = telego.InputFile{FileID: cached.(string)}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	message, err := inst.bot.SendAnimation(ctx, params)
	if err != nil && params.Animation.FileID != "" {
		inst.bannerFiles.Delete(filename)
		params.Animation = upload
		message, err = inst.bot.SendAnimation(ctx, params)
	}
	if err != nil {
		inst.sendBanner(chatID, "welcome.png", welcomeBanner, text, markup)
		return
	}
	if message != nil && message.Animation != nil {
		inst.bannerFiles.Store(filename, message.Animation.FileID)
	}
	if separateText {
		inst.send(chatID, text, markup)
	}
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
		ChatID:    tu.ID(chatID),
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

func (inst *botInstance) sendBanner(chatID int64, filename string, data []byte, text string, markup telego.ReplyMarkup) {
	params, separateText := bannerPhotoParams(chatID, filename, data, text, markup)
	upload := params.Photo
	cached, hasCached := inst.bannerFiles.Load(filename)
	if hasCached {
		params.Photo = telego.InputFile{FileID: cached.(string)}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	message, err := inst.bot.SendPhoto(ctx, params)
	if err != nil && hasCached {
		inst.bannerFiles.Delete(filename)
		params.Photo = upload
		message, err = inst.bot.SendPhoto(ctx, params)
	}
	if err == nil && message != nil && len(message.Photo) > 0 {
		inst.bannerFiles.Store(filename, message.Photo[len(message.Photo)-1].FileID)
	}
	// A failed photo upload must not block choosing a language, using the
	// menu, or buying a plan. Text and buttons remain available.
	if err != nil || separateText {
		inst.send(chatID, text, markup)
	}
}
