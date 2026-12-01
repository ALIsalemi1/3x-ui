package resellerbot

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/mymmrac/telego"
)

func TestShopStartMenuContainsOnlyStart(test *testing.T) {
	var mu sync.Mutex
	var commands []telego.SetMyCommandsParams
	button := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case strings.HasSuffix(r.URL.Path, "/setMyCommands"):
			var request struct {
				Commands     []telego.BotCommand `json:"commands"`
				LanguageCode string              `json:"language_code"`
			}
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				test.Error(err)
			}
			commands = append(commands, telego.SetMyCommandsParams{Commands: request.Commands, LanguageCode: request.LanguageCode})
		case strings.HasSuffix(r.URL.Path, "/setChatMenuButton"):
			var request struct {
				MenuButton struct {
					Type string `json:"type"`
				} `json:"menu_button"`
			}
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				test.Error(err)
			}
			button = request.MenuButton.Type == "commands"
		default:
			test.Errorf("unexpected Telegram method %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"result":true}`))
	}))
	defer server.Close()
	bot, err := telego.NewBot("123456:"+strings.Repeat("a", 35), telego.WithAPIServer(server.URL))
	if err != nil {
		test.Fatal(err)
	}
	inst := botInstance{bot: bot}
	inst.configureStartMenu()
	mu.Lock()
	defer mu.Unlock()
	if len(commands) != 6 || !button {
		test.Fatalf("incomplete start menu: commands=%d button=%v", len(commands), button)
	}
	for _, request := range commands {
		if len(request.Commands) != 1 || request.Commands[0].Command != "start" {
			test.Fatalf("unexpected commands: %+v", request)
		}
	}
}
