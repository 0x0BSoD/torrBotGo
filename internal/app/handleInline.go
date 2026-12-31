// Package app provides the core application logic for torrBotGo.
// It handles Telegram message routing, command processing, and user interactions.
package app

import (
	"fmt"
	"strings"

	tgbotapi "github.com/0x0BSoD/telegram-bot-api"

	"github.com/0x0BSoD/torrBotGo/internal/telegram"
	"github.com/0x0BSoD/torrBotGo/internal/transmission"
)

func (h *handler) handleInline(update tgbotapi.Update) {
	if update.CallbackQuery == nil || update.CallbackQuery.Data == "" {
		return
	}

	query := update.CallbackQuery
	// Telegram omits Message for inline-mode and very old messages.
	if query.Message == nil {
		return
	}
	messageID := query.Message.MessageID
	h.tClient.SetChatID(query.Message.Chat.ID)

	// Prefix match: a torrent hash may itself contain "add".
	if strings.HasPrefix(query.Data, "add-") || strings.HasPrefix(query.Data, "file+add-") {
		addTorrent(query.Data, messageID, h.tClient, h.trClient)
		return
	}

	action, hash, ok := strings.Cut(query.Data, "_")
	if !ok {
		return
	}

	switch action {
	case "update":
		torrent, text, ok := h.details(hash)
		// Telegram rejects an edit that changes nothing.
		if !ok || sameText(query.Message.Text, text) {
			return
		}
		h.edit(messageID, text, telegram.TorrentDetailKbd(hash, torrent.StatusCode))
	case "open", "delete-no", "prior-no":
		h.showDetails(messageID, hash)
	case "delete":
		if _, text, ok := h.details(hash); ok {
			h.edit(messageID, text, telegram.TorrentDeleteKbd(hash))
		}
	case "delete-yes", "delete-yes+data":
		if err := h.trClient.Delete(hash, strings.HasSuffix(action, "data")); err != nil {
			h.tClient.SendError(fmt.Sprintf("remove torrent failed, %v", err))
			return
		}

		if err := h.tClient.SendEditedMessage(messageID, "Removed", nil); err != nil {
			h.tClient.SendError(fmt.Sprintf("send torrent deleted failed, %v", err))
		}
	case "files":
		files, err := h.trClient.GetFiles(hash)
		if err != nil {
			h.tClient.SendError(fmt.Sprintf("get torrent files failed, %v", err))
			return
		}
		sendMessageWrapper(h.tClient, telegram.TmplTorrentFilesListItem(), nil,
			struct {
				Files []transmission.TorrentFilesItem
			}{files})
	case "start", "stop":
		_, text, ok := h.details(hash)
		if !ok || !h.edit(messageID, text, telegram.TorrentDetailKbd(hash, -1)) {
			return
		}

		if err := h.trClient.StartStop(hash, action); err != nil {
			h.tClient.SendError(fmt.Sprintf("torrent start/stop failed, %v", err))
			return
		}
		h.showDetails(messageID, hash)
	case "priority":
		if _, text, ok := h.details(hash); ok {
			h.edit(messageID, text, telegram.TorrentQueueKbd(hash))
		}
	case "prior-top", "prior-up", "prior-down", "prior-bottom":
		if err := h.trClient.Priority(hash, action); err != nil {
			h.tClient.SendError(fmt.Sprintf("change torrent priority failed, %v", err))
			return
		}
		h.showDetails(messageID, hash)
	case "json":
		config, err := h.trClient.SessionJSONConfig()
		if err != nil {
			h.tClient.SendError(fmt.Sprintf("get config failed, %v", err))
			return
		}
		sendMessageWrapper(h.tClient, nil, nil, config)
	default:
		h.tClient.SendError("I don't know that command. handleInline")
	}
}

// details loads and renders a torrent. On failure it reports to the chat and returns false.
func (h *handler) details(hash string) (transmission.Torrent, string, bool) {
	torrent, err := h.trClient.Details(hash)
	if err != nil {
		h.tClient.SendError(fmt.Sprintf("get torrent failed, %v", err))
		return torrent, "", false
	}

	text, err := renderDetails(torrent)
	if err != nil {
		h.tClient.SendError(fmt.Sprintf("tmpl torrent failed, %v", err))
		return torrent, "", false
	}
	return torrent, text, true
}

func (h *handler) edit(messageID int, text string, kbd tgbotapi.InlineKeyboardMarkup) bool {
	if err := h.tClient.SendEditedMessage(messageID, text, &kbd); err != nil {
		h.tClient.SendError(fmt.Sprintf("send torrent details failed, %v", err))
		return false
	}
	return true
}

func (h *handler) showDetails(messageID int, hash string) {
	if torrent, text, ok := h.details(hash); ok {
		h.edit(messageID, text, telegram.TorrentDetailKbd(hash, torrent.StatusCode))
	}
}
