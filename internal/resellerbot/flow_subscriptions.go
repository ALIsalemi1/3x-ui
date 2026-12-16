package resellerbot

import (
	"context"
	"html"
	"strconv"
	"strings"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/util/common"
	"github.com/mhsanaei/3x-ui/v3/internal/web/service/panel"

	"github.com/mymmrac/telego"
	tu "github.com/mymmrac/telego/telegoutil"
	"github.com/skip2/go-qrcode"
)

// timeLeftLabel renders remaining time as "Xd Xh" ("∞" unlimited, "0" past
// expiry) - a short local variant of internal/sub's richer formatter, not
// worth sharing across packages for this much logic.
func timeLeftLabel(expiryMs int64, lang string) string {
	if expiryMs == 0 {
		return "∞"
	}
	exp := expiryMs / 1000
	var secs int64
	if exp > 0 {
		secs = exp - time.Now().Unix()
	} else {
		secs = -exp
	}
	if secs <= 0 {
		return "0"
	}
	days := secs / 86400
	hours := (secs % 86400) / 3600
	if days > 0 {
		return t(lang, "daysHours", days, hours)
	}
	return t(lang, "hours", hours)
}

func subscriptionButtonLabel(sub model.BotSubscription, stats *panel.SubscriptionStats, lang string) string {
	name := strings.TrimSpace(sub.ClientEmail)
	if name == "" || strings.IndexFunc(name, func(r rune) bool { return r < ' ' || r > '~' }) >= 0 {
		name = "Sub-" + strconv.Itoa(sub.Id)
	}
	if stats == nil {
		return name
	}
	remaining := t(lang, "unlimited")
	if stats.Total > 0 {
		remaining = common.FormatTraffic(max(0, stats.Total-stats.Up-stats.Down))
	}
	return name + " | " + remaining + " / " + timeLeftLabel(stats.ExpiryTime, lang)
}

func (inst *botInstance) sendSubscriptionList(chatID, buyerTgID int64, buyerUsername, lang string) {
	customer, err := botSvc.GetOrCreateCustomer(inst.ownerId, buyerTgID, buyerUsername)
	if err != nil {
		inst.send(chatID, t(lang, "error"))
		return
	}
	subs, err := botSvc.ListSubscriptions(inst.ownerId, customer.Id)
	if err != nil || len(subs) == 0 {
		inst.send(chatID, t(lang, "subListEmpty"))
		return
	}
	var rows [][]telego.InlineKeyboardButton
	for _, sub := range subs {
		plan, _ := botSvc.SubscriptionPlan(sub)
		stats, err := botSvc.GetSubscriptionStats(sub.ClientEmail)
		trial := plan != nil && plan.IsTrial
		if trial && (err != nil || (stats.ExpiryTime > 0 && stats.ExpiryTime <= time.Now().UnixMilli())) {
			continue
		}
		label := subscriptionButtonLabel(sub, stats, lang)
		if trial {
			label = "🆓 " + label
		}
		rows = append(rows, tu.InlineKeyboardRow(tu.InlineKeyboardButton(label).WithStyle("primary").WithCallbackData("sub:view:"+strconv.Itoa(sub.Id))))
	}
	if len(rows) == 0 {
		inst.send(chatID, t(lang, "subListEmpty"))
		return
	}
	inst.send(chatID, t(lang, "menuSubs"), tu.InlineKeyboard(rows...))
}

// clientStatusLabel collapses enable/expiry into the same three states the
// subscription-page/subscription bot card shows.
func clientStatusLabel(lang string, stats *panel.SubscriptionStats) string {
	switch {
	case stats == nil || !stats.Enable:
		return t(lang, "clientStatusDisabled")
	case stats.ExpiryTime > 0 && stats.ExpiryTime/1000 < time.Now().Unix():
		return t(lang, "clientStatusExpired")
	default:
		return t(lang, "clientStatusActive")
	}
}

// subscriptionCard renders the full subscription-detail message (status,
// username, usage, remaining time) and its action buttons -
// shared by "my subscriptions" and the post-purchase/renewal delivery card.
func subscriptionCard(sub *model.BotSubscription, lang string) (string, *telego.InlineKeyboardMarkup) {
	stats, _ := botSvc.GetSubscriptionStats(sub.ClientEmail)

	text := t(lang, "subStatus", clientStatusLabel(lang, stats)) + "\n" + t(lang, "subUsername", html.EscapeString(sub.ClientEmail))
	if stats != nil {
		used := common.FormatTraffic(stats.Up + stats.Down)
		remaining := t(lang, "unlimited")
		if stats.Total > 0 {
			remaining = common.FormatTraffic(stats.Total - stats.Up - stats.Down)
		}
		text += "\n" + t(lang, "subUsed", used) + "\n" + t(lang, "subRemainingQuota", remaining) +
			"\n" + t(lang, "subRemaining", timeLeftLabel(stats.ExpiryTime, lang))
	}

	autoLabel := "autoRenewOff"
	if sub.AutoRenewEnabled {
		autoLabel = "autoRenewOn"
	}
	idStr := strconv.Itoa(sub.Id)
	rows := [][]telego.InlineKeyboardButton{
		tu.InlineKeyboardRow(tu.InlineKeyboardButton(t(lang, "btnGetConfigs")).WithStyle("primary").WithCallbackData("sub:configs:" + idStr)),
		tu.InlineKeyboardRow(tu.InlineKeyboardButton(t(lang, "btnRevoke")).WithStyle("danger").WithCallbackData("sub:revoke:" + idStr)),
		tu.InlineKeyboardRow(tu.InlineKeyboardButton(t(lang, "btnRenew")).WithStyle("success").WithCallbackData("sub:renew:" + idStr)),
		tu.InlineKeyboardRow(tu.InlineKeyboardButton(t(lang, autoLabel)).WithStyle("primary").WithCallbackData("sub:autorenew:" + idStr)),
	}
	return text, tu.InlineKeyboard(rows...)
}

func (inst *botInstance) sendSubscriptionDetail(chatID int64, subID int, lang string) {
	sub, err := botSvc.GetSubscription(inst.ownerId, subID)
	if err != nil {
		inst.send(chatID, t(lang, "error"))
		return
	}
	text, kb := subscriptionCard(sub, lang)
	inst.sendSubscriptionCard(chatID, sub.ClientEmail, text, kb)
}

func (inst *botInstance) handleGetConfigs(chatID int64, subIDStr, lang string) {
	subID, err := strconv.Atoi(subIDStr)
	if err != nil {
		return
	}
	sub, err := botSvc.GetSubscription(inst.ownerId, subID)
	if err != nil {
		inst.send(chatID, t(lang, "error"))
		return
	}
	inst.sendClientConfigs(chatID, sub.ClientEmail, lang)
}

func (inst *botInstance) sendClientConfigs(chatID int64, email, lang string) {
	link, err := botSvc.GetSubscriptionConfigs(email)
	if err != nil || link == "" {
		inst.send(chatID, t(lang, "error"))
		return
	}
	inst.sendSubscriptionCard(chatID, email, t(lang, "subLink", html.EscapeString(link)), nil)
}

// Generate each customer's QR locally; never cache private QR images under a
// shared Telegram file ID or send the subscription URL to a QR service.
func (inst *botInstance) sendSubscriptionCard(chatID int64, email, text string, markup telego.ReplyMarkup) {
	link, err := botSvc.GetSubscriptionConfigs(email)
	if err != nil || link == "" {
		inst.send(chatID, text, markup)
		return
	}
	png, err := qrcode.Encode(link, qrcode.Medium, 512)
	if err != nil {
		inst.send(chatID, text, markup)
		return
	}
	params, separate := bannerPhotoParams(chatID, "subscription-qr.png", png, text, markup)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := inst.bot.SendPhoto(ctx, params); err != nil || separate {
		inst.send(chatID, text, markup)
	}
}

func (inst *botInstance) sendTrialDelivery(chatID int64, email, lang string) {
	if subscription, err := botSvc.GetSubscriptionByEmail(inst.ownerId, email); err == nil {
		text, keyboard := subscriptionCard(subscription, lang)
		inst.sendSubscriptionCard(chatID, email, t(lang, "trialActivated")+"\n\n"+text, keyboard)
	} else {
		text := t(lang, "trialActivated") + "\n" + t(lang, "subUsername", html.EscapeString(email))
		if link, err := botSvc.GetSubscriptionConfigs(email); err == nil && link != "" {
			text += "\n\n" + t(lang, "subLink", html.EscapeString(link))
		}
		inst.sendSubscriptionCard(chatID, email, text, nil)
	}
}

// Recover delivery for customers whose one-time trial was created before
// automatic link delivery existed. Resend only their own usable trial.
func (inst *botInstance) resendTrial(chatID, buyerTgID int64, buyerUsername, lang string) {
	customer, err := botSvc.GetOrCreateCustomer(inst.ownerId, buyerTgID, buyerUsername)
	if err == nil {
		if subscriptions, err := botSvc.ListSubscriptions(inst.ownerId, customer.Id); err == nil {
			for _, subscription := range subscriptions {
				if plan, err := botSvc.SubscriptionPlan(subscription); err == nil && plan.IsTrial {
					stats, err := botSvc.GetSubscriptionStats(subscription.ClientEmail)
					if err != nil || !stats.Enable || (stats.ExpiryTime > 0 && stats.ExpiryTime <= time.Now().UnixMilli()) || (stats.Total > 0 && stats.Up+stats.Down >= stats.Total) {
						continue
					}
					inst.sendSubscriptionDetail(chatID, subscription.Id, lang)
					return
				}
			}
		}
	}
}

func (inst *botInstance) handleRevokePrompt(chatID int64, subIDStr, lang string) {
	inst.send(chatID, t(lang, "revokeConfirm"), tu.InlineKeyboard(tu.InlineKeyboardRow(
		tu.InlineKeyboardButton(t(lang, "btnRevoke")).WithStyle("danger").WithCallbackData("sub:revokeconfirm:"+subIDStr),
	)))
}

func (inst *botInstance) handleRevokeConfirm(chatID int64, subIDStr, lang string) {
	subID, err := strconv.Atoi(subIDStr)
	if err != nil {
		return
	}
	if _, err := botSvc.RevokeLink(inst.ownerId, subID); err != nil {
		inst.send(chatID, t(lang, "error"))
		return
	}
	inst.send(chatID, t(lang, "revokeDone"))
}

func (inst *botInstance) handleToggleAutoRenew(chatID int64, subIDStr, lang string) {
	subID, err := strconv.Atoi(subIDStr)
	if err != nil {
		return
	}
	sub, err := botSvc.GetSubscription(inst.ownerId, subID)
	if err != nil {
		inst.send(chatID, t(lang, "error"))
		return
	}
	if err := botSvc.SetAutoRenew(inst.ownerId, subID, !sub.AutoRenewEnabled); err != nil {
		inst.send(chatID, t(lang, "error"))
		return
	}
	inst.send(chatID, t(lang, "autoRenewToggled"))
	inst.sendSubscriptionDetail(chatID, subID, lang)
}
