package app

import (
	"testing"

	tgbotapi "github.com/0x0BSoD/telegram-bot-api"
)

func TestUpdateAccess(t *testing.T) {
	msg := &tgbotapi.Message{Chat: &tgbotapi.Chat{ID: 42}}
	for name, tc := range map[string]struct {
		upd        tgbotapi.Update
		configured int64
		want       bool
	}{
		"own message":              {tgbotapi.Update{Message: msg}, 42, true},
		"foreign message":          {tgbotapi.Update{Message: msg}, 7, false},
		"own callback":             {tgbotapi.Update{CallbackQuery: &tgbotapi.CallbackQuery{Message: msg}}, 42, true},
		"foreign callback":         {tgbotapi.Update{CallbackQuery: &tgbotapi.CallbackQuery{Message: msg}}, 7, false},
		"no restriction":           {tgbotapi.Update{Message: msg}, 0, true},
		"callback without message": {tgbotapi.Update{CallbackQuery: &tgbotapi.CallbackQuery{}}, 0, false},
		"edited message":           {tgbotapi.Update{EditedMessage: msg}, 42, false},
	} {
		id, ok := updateChatID(tc.upd)
		if got := ok && chatAllowed(tc.configured, id); got != tc.want {
			t.Errorf("%s: got %v, want %v", name, got, tc.want)
		}
	}
}
