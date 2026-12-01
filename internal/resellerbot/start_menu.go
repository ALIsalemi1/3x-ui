package resellerbot

import (
	"context"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/logger"

	"github.com/mymmrac/telego"
)

// Register Telegram's native command menu separately from the reply keyboard.
// Replace default and Persian/English private-chat lists with /start only.
func (inst *botInstance) configureStartMenu() {
	parent := inst.ctx
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithTimeout(parent, 45*time.Second)
	defer cancel()
	for _, scope := range []telego.BotCommandScope{&telego.BotCommandScopeDefault{Type: "default"}, &telego.BotCommandScopeAllPrivateChats{Type: "all_private_chats"}} {
		for _, lang := range []string{"", langFA, langEN} {
			description := "Start"
			if lang != langEN {
				description = "شروع"
			}
			err := inst.bot.SetMyCommands(ctx, &telego.SetMyCommandsParams{Commands: []telego.BotCommand{{Command: "start", Description: description}}, Scope: scope, LanguageCode: lang})
			if err != nil {
				logger.Warning("resellerbot: start menu registration failed: ", err)
			}
			if ctx.Err() != nil {
				return
			}
		}
	}
	if err := inst.bot.SetChatMenuButton(ctx, &telego.SetChatMenuButtonParams{MenuButton: &telego.MenuButtonCommands{Type: "commands"}}); err != nil {
		logger.Warning("resellerbot: command menu button registration failed: ", err)
	}
}
