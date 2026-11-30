package resellerbot

import (
	"context"
	"html"
	"strconv"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/logger"
	"github.com/mhsanaei/3x-ui/v3/internal/util/common"
	"github.com/mhsanaei/3x-ui/v3/internal/web/service/panel"

	"github.com/mymmrac/telego"
	tu "github.com/mymmrac/telego/telegoutil"
)

func SendSubscriptionReminders() {
	reminders, err := botSvc.SubscriptionReminders(time.Now())
	if err != nil {
		logger.Warning("bot reminders: ", err)
		return
	}
	for _, reminder := range reminders {
		inst, ok := GetManager().instanceFor(reminder.Subscription.OwnerId)
		if !ok {
			continue
		}
		claimed, err := botSvc.ClaimReminder(reminder)
		if err != nil || !claimed {
			continue
		}
		if err := inst.sendReminder(reminder); err != nil {
			logger.Warning("bot reminder delivery failed: ", err)
			if err := botSvc.ReleaseReminder(reminder); err != nil {
				logger.Warning("bot reminder retry release failed: ", err)
			}
		}
	}
}

func (inst *botInstance) sendReminder(r panel.BotReminder) error {
	text := t(r.Language, "subscriptionReminder", html.EscapeString(r.Subscription.ClientEmail))
	if r.Flags&panel.ReminderExpiry != 0 {
		text += "\n" + t(r.Language, "expiryReminder")
	}
	if r.Flags&panel.ReminderQuota != 0 {
		text += "\n" + t(r.Language, "quotaReminder", common.FormatTraffic(r.Remaining))
	}
	kb := tu.InlineKeyboard(tu.InlineKeyboardRow(tu.InlineKeyboardButton(t(r.Language, "btnRenew")).WithCallbackData("sub:renew:" + strconv.Itoa(r.Subscription.Id))))
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	_, err := inst.bot.SendMessage(ctx, &telego.SendMessageParams{ChatID: tu.ID(r.BuyerId), Text: text, ParseMode: "HTML", ReplyMarkup: kb})
	return err
}
