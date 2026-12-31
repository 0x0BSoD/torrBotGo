// Package app provides the core application logic for torrBotGo.
// It handles Telegram message routing, command processing, and user interactions.
package app

import (
	"context"
	"fmt"
	"time"

	tgbotapi "github.com/0x0BSoD/telegram-bot-api"
	"go.uber.org/zap"

	"github.com/0x0BSoD/torrBotGo/config"
	"github.com/0x0BSoD/torrBotGo/internal/telegram"
	"github.com/0x0BSoD/torrBotGo/internal/transmission"
)

type handler struct {
	tClient      *telegram.Client
	trClient     *transmission.Client
	autoCategory bool
}

// StartUpdateParser - loop for read updates from Telegram
func StartUpdateParser(ctx context.Context, cfg *config.Config, timeout time.Duration) error {
	// TODO: Implement persistent offset storage to avoid missing updates after restart.
	// Currently using offset 0 which retrieves all updates from the last 24 hours.
	// Should store the last processed update ID and resume from that point.
	u := tgbotapi.NewUpdate(0)
	u.Timeout = int(timeout.Seconds())

	h := handler{
		tClient:      cfg.Telegram.Client,
		trClient:     cfg.Transmission.Client,
		autoCategory: cfg.App.AutoCategories,
	}

	updates, err := cfg.Telegram.Client.BotAPI.GetUpdatesChan(u)
	if err != nil {
		return fmt.Errorf("getting tg updates failed: %w", err)
	}

	if cfg.Telegram.ChatID == 0 {
		cfg.Logger.Warn("telegram.chat_id is not set, anyone can control this bot")
	}

	for {
		select {
		case <-ctx.Done():
			return nil
		case upd := <-updates:
			chatID, ok := updateChatID(upd)
			if !ok {
				continue
			}
			if !chatAllowed(cfg.Telegram.ChatID, chatID) {
				cfg.Logger.Warn("ignoring update from a foreign chat", zap.Int64("chat_id", chatID))
				continue
			}

			switch {
			case upd.Message == nil:
				cfg.Logger.Sugar().Debugf("got inline message: %s", upd.CallbackQuery.Data)
				h.handleInline(upd)
			case upd.Message.IsCommand():
				cfg.Logger.Sugar().Debugf("got command message: %s", upd.Message.Command())
				h.handleCommand(upd)
			default:
				cfg.Logger.Sugar().Debugf("got plain message: %s", upd.Message.Text)
				h.handleMessage(upd)
			}
		}
	}
}

// updateChatID returns the chat an update came from, or false for update kinds
// we do not handle: edited messages, channel posts, callbacks without a message.
func updateChatID(upd tgbotapi.Update) (int64, bool) {
	msg := upd.Message
	if msg == nil && upd.CallbackQuery != nil {
		msg = upd.CallbackQuery.Message
	}
	if msg == nil || msg.Chat == nil {
		return 0, false
	}
	return msg.Chat.ID, true
}

// chatAllowed reports whether a chat may control the bot. Zero means no restriction.
func chatAllowed(configured, chatID int64) bool {
	return configured == 0 || configured == chatID
}
