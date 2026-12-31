package cmd

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestRelay(t *testing.T) {
	sessions := NewSessionManager(0, slog.New(slog.DiscardHandler))
	sessions.sessions["tty"] = &Session{browserSecret: "secret"}

	type notification struct {
		method  string
		message relayMessage
	}
	sent := make(chan notification, 10)
	relay := newRelay(sessions, func(method string, params any) error {
		sent <- notification{method, params.(relayMessage)}
		return nil
	})
	receive := func() notification {
		t.Helper()
		select {
		case got := <-sent:
			return got
		case <-time.After(5 * time.Second):
			t.Fatal("timed out waiting for a message to the extension")
			return notification{}
		}
	}

	server := httptest.NewServer(relay)
	defer server.Close()
	url := "ws" + strings.TrimPrefix(server.URL, "http") + "/browser/"

	for name, refused := range map[string]struct {
		secret string
		header http.Header
	}{
		"no secret":    {secret: ""},
		"wrong secret": {secret: "other"},
		"website":      {secret: "secret", header: http.Header{"Origin": {"https://example.com"}}},
	} {
		conn, _, err := websocket.DefaultDialer.Dial(url+refused.secret, refused.header)
		if err == nil {
			conn.Close()
			t.Errorf("%s: connected", name)
		}
	}

	conn, _, err := websocket.DefaultDialer.Dial(url+"secret", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))

	command := `{"id":1,"method":"Browser.getVersion"}`
	if err := conn.WriteMessage(websocket.TextMessage, []byte(command)); err != nil {
		t.Fatal(err)
	}
	got := receive()
	if got.method != "browser.message" || got.message.Terminal != "tty" || string(got.message.Message) != command {
		t.Errorf("to the extension: got %+v", got)
	}
	client := got.message.Client

	reply := `{"id":1,"result":{}}`
	params, err := json.Marshal(relayMessage{Client: client, Message: json.RawMessage(reply)})
	if err != nil {
		t.Fatal(err)
	}
	if err := relay.fromExtension(params); err != nil {
		t.Fatal(err)
	}
	if _, message, err := conn.ReadMessage(); err != nil || string(message) != reply {
		t.Errorf("from the extension: got %q, %v", message, err)
	}

	// Chrome would stop the whole program if this reached it.
	large := `{"id":2,"method":"` + strings.Repeat("x", maxExtensionMessage) + `"}`
	if err := conn.WriteMessage(websocket.TextMessage, []byte(large)); err != nil {
		t.Fatal(err)
	}
	if _, message, err := conn.ReadMessage(); err != nil || !strings.Contains(string(message), `"id":2,"error":`) {
		t.Errorf("large command: got %q, %v", message, err)
	}

	conn.Close()
	if got := receive(); got.method != "browser.close" || got.message.Client != client {
		t.Errorf("after closing: got %+v", got)
	}
	if err := relay.fromExtension(params); err != nil {
		t.Errorf("message for a closed client: %v", err)
	}
}
