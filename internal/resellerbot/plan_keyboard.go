package resellerbot

import (
	"strconv"
	"strings"

	"github.com/mhsanaei/3x-ui/v3/internal/database/model"

	"github.com/mymmrac/telego"
	tu "github.com/mymmrac/telego/telegoutil"
)

func planPriceAmount(amount int64) string {
	digits := strconv.FormatInt(amount, 10)
	sign := ""
	if strings.HasPrefix(digits, "-") {
		sign, digits = "-", digits[1:]
	}
	var result strings.Builder
	result.WriteString(sign)
	for i, digit := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			result.WriteByte(',')
		}
		result.WriteRune(digit)
	}
	return result.String()
}

// Each cell in a plan row selects the same plan; headers only dismiss the
// callback spinner. Keep the physical column order volume, duration, price.
func planListKeyboard(plans []model.BotPlan, lang string, cfg *model.BotConfig) *telego.InlineKeyboardMarkup {
	return planTableKeyboard(plans, lang, cfg, func(id int) string { return "buy:" + strconv.Itoa(id) }, "plans:back")
}

func renewalPlanKeyboard(plans []model.BotPlan, subID int, lang string, cfg *model.BotConfig) *telego.InlineKeyboardMarkup {
	return planTableKeyboard(plans, lang, cfg, func(id int) string { return "renewplan:" + strconv.Itoa(subID) + ":" + strconv.Itoa(id) }, "sub:view:"+strconv.Itoa(subID))
}

func planTableKeyboard(plans []model.BotPlan, lang string, cfg *model.BotConfig, selectPlan func(int) string, back string) *telego.InlineKeyboardMarkup {
	var rows [][]telego.InlineKeyboardButton
	for _, plan := range plans {
		if !plan.Enabled || plan.IsTrial {
			continue
		}
		volume := strconv.FormatFloat(plan.TrafficGB, 'f', -1, 64) + "GB"
		if plan.TrafficGB == 0 {
			volume = t(lang, "unlimited")
		}
		callback := selectPlan(plan.Id)
		style := shopButtonStyle("plan:"+strconv.Itoa(plan.Id), cfg)
		rows = append(rows, tu.InlineKeyboardRow(
			tu.InlineKeyboardButton(volume).WithStyle(style).WithCallbackData(callback),
			tu.InlineKeyboardButton(t(lang, "planDays", plan.DurationDays)).WithStyle(style).WithCallbackData(callback),
			tu.InlineKeyboardButton(t(lang, "planPrice", planPriceAmount(plan.PriceToman))).WithStyle(style).WithCallbackData(callback),
		))
	}
	if len(rows) == 0 {
		return nil
	}
	headerStyle := shopButtonStyle("plans:header", cfg)
	header := tu.InlineKeyboardRow(
		tu.InlineKeyboardButton(t(lang, "planVolumeHeader")).WithStyle(headerStyle).WithCallbackData("plans:header"),
		tu.InlineKeyboardButton(t(lang, "planDurationHeader")).WithStyle(headerStyle).WithCallbackData("plans:header"),
		tu.InlineKeyboardButton(t(lang, "planPriceHeader")).WithStyle(headerStyle).WithCallbackData("plans:header"),
	)
	rows = append([][]telego.InlineKeyboardButton{header}, rows...)
	rows = append(rows, tu.InlineKeyboardRow(
		tu.InlineKeyboardButton(t(lang, "btnBack")).WithStyle(shopButtonStyle("plans:back", cfg)).WithCallbackData(back),
	))
	return tu.InlineKeyboard(rows...)
}
