package resellerbot

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/database/model"

	"github.com/mymmrac/telego"
	"github.com/mymmrac/telego/telegoapi"
	tu "github.com/mymmrac/telego/telegoutil"
)

type adminMessageDraft struct {
	token      string
	chatID     int64
	messageID  int
	recipients []int64
	skipped    int
	expires    time.Time
}

func adminMessageButtons(token string, confirm bool) *telego.InlineKeyboardMarkup {
	row := []telego.InlineKeyboardButton{}
	if confirm {
		row = append(row, tu.InlineKeyboardButton("✅ تأیید و ارسال").WithStyle("success").WithCallbackData("mail:send:"+token))
	}
	row = append(row, tu.InlineKeyboardButton("⛔ لغو / توقف").WithStyle("danger").WithCallbackData("mail:cancel:"+token))
	return tu.InlineKeyboard(row)
}

// Resolve only customers of this shop. Broadcast respects notification opt-outs;
// a deliberate direct support message may still reach an opted-out customer.
func adminMessageRecipients(customers []model.BotCustomer, target string, ownerChat int64) ([]int64, int) {
	ids := []int64{}
	if strings.TrimPrefix(target, "@") == "" {
		return ids, 0
	}
	seen := map[int64]bool{}
	skipped := 0
	for _, customer := range customers {
		id := customer.BuyerTgId
		if id <= 0 || id == ownerChat || seen[id] {
			continue
		}
		seen[id] = true
		if target != "all" && target != strconv.FormatInt(id, 10) && !strings.EqualFold(strings.TrimPrefix(target, "@"), customer.BuyerUsername) {
			continue
		}
		if target == "all" && !customer.NotificationsEnabled {
			skipped++
			continue
		}
		ids = append(ids, id)
	}
	return ids, skipped
}

func (inst *botInstance) handleAdminMessaging(message telego.Message) bool {
	chatID := message.Chat.ID
	if message.From == nil || message.From.ID != chatID || !isOwnerChat(inst.ownerId, chatID) {
		return false
	}
	text := strings.TrimSpace(message.Text)
	inst.mailMu.Lock()
	running := inst.mailCancel != nil
	inst.mailMu.Unlock()
	if text == "📢 پیام همگانی" || text == "✉️ پیام به کاربر" {
		if running {
			inst.send(chatID, "ارسال قبلی هنوز در حال انجام است؛ از دکمهٔ توقف همان ارسال استفاده کنید.")
			return true
		}
		inst.mailMu.Lock()
		inst.mailDraft = nil
		inst.mailMu.Unlock()
		if text == "✉️ پیام به کاربر" {
			inst.states.set(chatID, "admin:recipient")
			inst.send(chatID, "✉️ شناسهٔ عددی تلگرام یا @نام\u200cکاربری مشتری همین فروشگاه را بفرستید.", adminMessageButtons("compose", false))
		} else {
			inst.states.set(chatID, "admin:compose:all")
			inst.send(chatID, "📢 پیام همگانی\n\nمتن، عکس، ویدیو یا فایل را در یک پیام بفرستید. ابتدا پیش\u200cنمایش می\u200cبینید؛ ارسال فقط پس از تأیید شما انجام می\u200cشود. مشتریانی که اعلان\u200cها را خاموش کرده\u200cاند کنار گذاشته می\u200cشوند.", adminMessageButtons("compose", false))
		}
		return true
	}
	state, _ := inst.states.get(chatID)
	if !strings.HasPrefix(state, "admin:") {
		return false
	}
	if text == "/cancel" || adminMenuAction(text) != "" {
		inst.states.clear(chatID)
		inst.mailMu.Lock()
		inst.mailDraft = nil
		inst.mailMu.Unlock()
		inst.send(chatID, "نوشتن پیام لغو شد.")
		return text == "/cancel"
	}
	if state == "admin:preview" {
		inst.send(chatID, "برای ارسال، دکمهٔ تأیید پیش\u200cنمایش را بزنید؛ برای تغییر پیام، ابتدا لغو کنید.")
		return true
	}
	customers, err := botSvc.ListCustomers(inst.ownerId)
	if err != nil {
		inst.send(chatID, t(langFA, "error"))
		return true
	}
	if state == "admin:recipient" {
		ids, _ := adminMessageRecipients(customers, text, chatID)
		if text == "" || text == "all" || len(ids) != 1 {
			inst.send(chatID, "این مشتری پیدا نشد. شناسهٔ عددی یا @نام\u200cکاربری مشتری همین فروشگاه را بفرستید.")
			return true
		}
		inst.states.set(chatID, "admin:compose:"+strconv.FormatInt(ids[0], 10))
		inst.send(chatID, "پیام موردنظر را در یک پیام بفرستید؛ قبل از ارسال، پیش\u200cنمایش و تأیید خواهید داشت.", adminMessageButtons("compose", false))
		return true
	}
	if !strings.HasPrefix(state, "admin:compose:") {
		return false
	}
	if message.MediaGroupID != "" || (message.Text == "" && len(message.Photo) == 0 && message.Video == nil && message.Document == nil && message.Animation == nil && message.Voice == nil && message.Audio == nil && message.Sticker == nil) {
		inst.send(chatID, "متن، عکس، ویدیو یا فایل را به\u200cصورت یک پیام بفرستید؛ آلبوم چندتایی پشتیبانی نمی\u200cشود.")
		return true
	}
	target := strings.TrimPrefix(state, "admin:compose:")
	ids, skipped := adminMessageRecipients(customers, target, chatID)
	if len(ids) == 0 {
		inst.send(chatID, "مخاطب واجد شرایطی برای این ارسال پیدا نشد.")
		return true
	}
	draft := &adminMessageDraft{token: rand.Text(), chatID: chatID, messageID: message.MessageID, recipients: ids, skipped: skipped, expires: time.Now().Add(15 * time.Minute)}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	// Telegram copies the original entities/caption/media; no HTML reconstruction.
	if _, err := inst.bot.CopyMessage(ctx, &telego.CopyMessageParams{ChatID: tu.ID(chatID), FromChatID: tu.ID(chatID), MessageID: message.MessageID}); err != nil {
		inst.send(chatID, "پیش\u200cنمایش این پیام ساخته نشد. پیام دیگری بفرستید؛ چیزی برای مشتریان ارسال نشده است.")
		return true
	}
	inst.mailMu.Lock()
	inst.mailDraft = draft
	inst.mailMu.Unlock()
	inst.states.set(chatID, "admin:preview")
	inst.send(chatID, fmt.Sprintf("👁 پیش\u200cنمایش پیام بالا\n\nمخاطبان: %d نفر\nکنارگذاشته\u200cشده به\u200cدلیل خاموش\u200cبودن اعلان\u200cها: %d نفر\n\nتا تأیید نکنید، پیامی ارسال نمی\u200cشود. اعتبار پیش\u200cنمایش: ۱۵ دقیقه.", len(ids), skipped), adminMessageButtons(draft.token, true))
	return true
}

func (inst *botInstance) handleAdminMessageCallback(chatID int64, data string) {
	if !isOwnerChat(inst.ownerId, chatID) {
		return
	}
	parts := strings.SplitN(data, ":", 3)
	if len(parts) != 3 {
		return
	}
	inst.mailMu.Lock()
	if parts[1] == "cancel" {
		if inst.mailCancel != nil && inst.mailToken == parts[2] {
			inst.mailCancel()
			inst.mailMu.Unlock()
			inst.send(chatID, "توقف درخواست شد؛ پیام\u200cهای ارسال\u200cشده قابل بازپس\u200cگیری نیستند. گزارش نهایی ارسال می\u200cشود.")
			return
		}
		if inst.mailCancel == nil && ((inst.mailDraft != nil && inst.mailDraft.token == parts[2]) || (inst.mailDraft == nil && parts[2] == "compose")) {
			inst.mailDraft = nil
			inst.mailMu.Unlock()
			inst.states.clear(chatID)
			inst.send(chatID, "ارسال پیام لغو شد.", adminMenuKeyboard())
			return
		}
		inst.mailMu.Unlock()
		return
	}
	draft := inst.mailDraft
	if parts[1] != "send" || draft == nil || draft.chatID != chatID || draft.token != parts[2] || inst.mailCancel != nil || time.Now().After(draft.expires) {
		inst.mailMu.Unlock()
		inst.send(chatID, "این پیش\u200cنمایش منقضی شده یا قبلاً استفاده شده است. از منوی ادمین پیام جدید بسازید.")
		return
	}
	parent := inst.ctx
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithCancel(parent)
	inst.mailDraft, inst.mailCancel, inst.mailToken = nil, cancel, draft.token
	inst.wg.Add(1)
	inst.mailMu.Unlock()
	inst.states.clear(chatID)
	inst.send(chatID, "ارسال شروع شد؛ در پایان گزارش نتیجه می\u200cگیرید.", adminMessageButtons(draft.token, false))
	go func() {
		defer inst.wg.Done()
		defer cancel()
		inst.runAdminMessage(ctx, draft)
		inst.mailMu.Lock()
		inst.mailCancel, inst.mailToken = nil, ""
		inst.mailMu.Unlock()
	}()
}

func waitAdminMessage(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func (inst *botInstance) copyAdminMessage(ctx context.Context, draft *adminMessageDraft, recipient int64) error {
	for attempt := 0; ; attempt++ {
		callCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		_, err := inst.bot.CopyMessage(callCtx, &telego.CopyMessageParams{ChatID: tu.ID(recipient), FromChatID: tu.ID(draft.chatID), MessageID: draft.messageID})
		cancel()
		var apiErr *telegoapi.Error
		if attempt >= 3 || !errors.As(err, &apiErr) || apiErr.ErrorCode != 429 {
			return err
		}
		delay := time.Second
		if apiErr.Parameters != nil && apiErr.Parameters.RetryAfter > 0 {
			delay = time.Duration(apiErr.Parameters.RetryAfter) * time.Second
		}
		if !waitAdminMessage(ctx, delay) {
			return ctx.Err()
		}
	}
}

func (inst *botInstance) runAdminMessage(ctx context.Context, draft *adminMessageDraft) {
	delivered, failed, processed := 0, 0, 0
	for _, id := range draft.recipients {
		if ctx.Err() != nil || !isOwnerChat(inst.ownerId, draft.chatID) {
			break
		}
		err := inst.copyAdminMessage(ctx, draft, id)
		if err != nil && ctx.Err() != nil {
			break
		}
		processed++
		if err != nil {
			failed++
		} else {
			delivered++
		}
		if !waitAdminMessage(ctx, 100*time.Millisecond) {
			break
		}
	}
	inst.send(draft.chatID, fmt.Sprintf("📊 گزارش ارسال\n\n✅ موفق: %d\n❌ ناموفق: %d\n⏳ ارسال\u200cنشده: %d\n🔕 اعلان خاموش: %d", delivered, failed, len(draft.recipients)-processed, draft.skipped), adminMenuKeyboard())
}
