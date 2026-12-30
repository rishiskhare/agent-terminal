package cmd

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"agent-terminal/internal/scrollback"
	"github.com/gorilla/websocket"
)

func TestWebSocketAcceptsOnlyExtensionOrigin(t *testing.T) {
	sessions := NewSessionManager(0, slog.New(slog.DiscardHandler))
	sessions.sessions["id"] = &Session{ID: "id", Buf: scrollback.New(16)}
	server := httptest.NewServer(NewWebSocketHandler(sessions))
	defer server.Close()
	url := "ws" + strings.TrimPrefix(server.URL, "http") + "/tty/id"

	tests := []struct {
		name, origin string
		wantStatus   int
	}{
		{"our extension", extensionOrigin, http.StatusSwitchingProtocols},
		{"website", "https://example.com", http.StatusForbidden},
		{"same host website", server.URL, http.StatusForbidden},
		{"other extension", "chrome-extension://" + strings.Repeat("a", 32), http.StatusForbidden},
		{"no origin", "", http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			header := http.Header{}
			if tt.origin != "" {
				header.Set("Origin", tt.origin)
			}
			conn, resp, err := websocket.DefaultDialer.Dial(url, header)
			if conn != nil {
				defer conn.Close()
			}
			if resp == nil {
				t.Fatalf("no response: %v", err)
			}
			if resp.StatusCode != tt.wantStatus {
				t.Fatalf("got status %d, want %d", resp.StatusCode, tt.wantStatus)
			}
		})
	}
}
